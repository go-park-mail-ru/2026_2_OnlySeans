#!/usr/bin/env python3
import argparse
import datetime as dt
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parent
RUN_RE = re.compile(r"[a-z0-9][a-z0-9-]{0,39}")
PHASE_RE = re.compile(r"[a-z0-9-]{1,32}")
EMAIL_RE = re.compile(r"[a-z0-9._-]+@example\.test")
URL_RE = re.compile(r"http://(?:127\.0\.0\.1|localhost)(?::[0-9]{1,5})?")


def bounded(env, name, default, low, high):
    value = env.get(name, str(default))
    if not re.fullmatch(r"[0-9]+", value) or not low <= int(value) <= high:
        raise ValueError(f"{name}: expected integer {low}..{high}")
    return int(value)


def configuration(environ):
    env = dict(environ)
    if env.get("PERF_CONFIRM") != "isolated-onlyseans":
        raise ValueError("Set PERF_CONFIRM=isolated-onlyseans only on a dedicated test instance.")
    env["API_BASE_URL"] = env.get("API_BASE_URL", "http://127.0.0.1:8080").rstrip("/")
    if not URL_RE.fullmatch(env["API_BASE_URL"]):
        raise ValueError("API_BASE_URL must be loopback HTTP. Never target production.")
    env["PGHOST"] = env.get("PGHOST", "127.0.0.1")
    env["PGPORT"] = str(bounded(env, "PGPORT", 5433, 1, 65535))
    env["PGDATABASE"] = env.get("PGDATABASE", "onlyseans_perf")
    if (env["PGHOST"] not in ("127.0.0.1", "localhost") or
            env["PGDATABASE"] != "onlyseans_perf" or env.get("PGHOSTADDR") or env.get("PGSERVICE")):
        raise ValueError("Use a separate local PostgreSQL database named onlyseans_perf.")
    env["FILM_COUNT"] = str(bounded(env, "FILM_COUNT", 100000, 1, 100000))
    env["READ_LIMIT"] = str(bounded(env, "READ_LIMIT", 20, 1, 100))
    env["CREATE_VUS"] = str(bounded(env, "CREATE_VUS", 20, 1, 200))
    env["READ_VUS"] = str(bounded(env, "READ_VUS", 20, 1, 200))
    env.setdefault("CREATE_MAX_DURATION", "2h")
    env.setdefault("READ_DURATION", "60s")
    env["K6_NEW_MACHINE_READABLE_SUMMARY"] = "false"
    env["PGCLIENTENCODING"] = "UTF8"
    env["NO_PROXY"] = env["no_proxy"] = "127.0.0.1,localhost"
    return env


def find_tool(name):
    path = shutil.which(name)
    if not path:
        raise RuntimeError(f"Required command not in PATH: {name}")
    return path


def execute(args, env, *, sql=None, check=True):
    result = subprocess.run(args, cwd=ROOT, env=env, input=sql,
                            text=True, encoding="utf-8", errors="replace",
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
    if check and result.returncode:
        raise RuntimeError(f"{Path(args[0]).name} failed ({result.returncode}): {result.stderr.strip()}")
    return result


def psql_args(env):
    return [find_tool("psql"), "-X", "-w", "-v", "ON_ERROR_STOP=1",
            "-h", env["PGHOST"], "-p", env["PGPORT"], "-d", "onlyseans_perf"]


def scalar(env, sql, **variables):
    args = psql_args(env) + ["-Atq"]
    for key, value in variables.items():
        args += ["-v", f"{key}={value}"]
    return execute(args, env, sql=sql).stdout.strip()


def counts(env, run_id):
    return scalar(env, """
SELECT count(*), count(DISTINCT title) FROM public.film
WHERE left(title,length(:'prefix'))=:'prefix';
""", prefix=f"perf-{run_id}-")


def total(env):
    return int(scalar(env, "SELECT count(*) FROM public.film;"))


def bootstrap_admin(env):
    email = env.get("PERF_ADMIN_EMAIL", "")
    password = env.get("PERF_ADMIN_PASSWORD", "")
    if not EMAIL_RE.fullmatch(email) or not password:
        raise ValueError("Set a unique @example.test email and throwaway password.")
    if scalar(env, "SELECT count(*) FROM public.account WHERE email=:'email';", email=email) != "0":
        raise ValueError("Account exists; choose a fresh email or use already configured test credentials.")
    payload = json.dumps({"email": email, "password": password, "username": "perf-" + uuid.uuid4().hex[:16]})
    request = urllib.request.Request(env["API_BASE_URL"] + "/register", data=payload.encode(),
                                     headers={"Content-Type": "application/json"}, method="POST")
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *args, **kwargs):
            return None
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    with opener.open(request, timeout=30) as response:
        if response.status != 201:
            raise RuntimeError(f"Registration returned HTTP {response.status}")
        data = json.load(response)
    uid = data.get("user_id") or data.get("user", {}).get("id")
    if type(uid) is not int or uid <= 0:
        raise RuntimeError("Registration returned no positive user ID.")
    promoted = scalar(env, """
UPDATE public.account AS a SET role_id=(SELECT id FROM public.role WHERE code='admin')
WHERE a.id=:'uid'::bigint AND a.email=:'email'
AND a.role_id=(SELECT id FROM public.role WHERE code='reader')
RETURNING a.id;
""", email=email, uid=uid)
    if promoted != str(uid):
        raise RuntimeError("The new registration was not found as a reader in the isolated DB. No promotion.")
    print("Isolated test admin ready. Creation script will log in again.")


def new_file(path, content):
    with path.open("x", encoding="utf-8", newline="\n") as f:
        f.write(content)


def parameters(path, data):
    new_file(path, json.dumps(data, ensure_ascii=False, indent=2) + "\n")


def capture_environment(env, out, k6):
    git = shutil.which("git")
    pg_info = scalar(env, "SELECT version(); SHOW max_connections; SHOW shared_buffers;")
    info = {
        "utc": dt.datetime.now(dt.timezone.utc).isoformat(),
        "os": platform.platform(),
        "cpu": platform.processor(),
        "logical_cpu_count": os.cpu_count(),
        "git_head": execute([git, "rev-parse", "HEAD"], env, check=False).stdout.strip() if git else "",
        "k6": execute([k6, "version"], env).stdout.strip(),
        "pg_version_max_connections_shared_buffers": pg_info,
    }
    if shutil.which("free"):
        info["memory"] = execute(["free", "-h"], env).stdout
    parameters(out / "environment.json", info)


def run_k6(env, script, stem, k6):
    if stem.with_suffix(".json").exists() or stem.with_suffix(".log").exists():
        raise RuntimeError(f"Result exists: {stem}. Use a new phase/run label.")
    child_env = dict(env, SUMMARY_PATH=str(stem.with_suffix(".json")))
    with stem.with_suffix(".log").open("x", encoding="utf-8") as log:
        proc = subprocess.Popen([k6, "run", script], cwd=ROOT, env=child_env,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                text=True, encoding="utf-8", errors="replace")
        try:
            for line in proc.stdout:
                print(line, end="", flush=True)
                log.write(line)
                log.flush()
            return proc.wait()
        except BaseException:
            proc.terminate()
            proc.wait()
            raise


def verify_summary(path, operation):
    if not path.is_file():
        raise RuntimeError("k6 did not produce the expected summary JSON.")
    data = json.loads(path.read_text(encoding="utf-8"))
    metrics = data.get("metrics", {})
    for metric in ("http_reqs", "http_req_failed", "http_req_duration", "checks"):
        if f"{metric}{{operation:{operation}}}" not in metrics:
            raise RuntimeError(f"Expected tagged summary metric absent: {metric}")
    return data


def main(argv=None):
    parser = argparse.ArgumentParser(description='Reproducible OnlySeans load-test runner (Python standard library only).')
    parser.add_argument("command", choices=["bootstrap-admin", "create", "read", "diagnose"])
    parser.add_argument("--phase", default="baseline", help="Label for read/diagnose results")
    parser.add_argument("--offset", type=int, default=0, help="Offset for read/diagnose")
    args = parser.parse_args(argv)
    env = configuration(os.environ)
    if scalar(env, "SELECT current_database();") != "onlyseans_perf":
        raise RuntimeError("Unexpected database name.")
    if args.command == "bootstrap-admin":
        bootstrap_admin(env)
        return
    run_id = env.get("RUN_ID", "")
    if not RUN_RE.fullmatch(run_id):
        raise ValueError("Set RUN_ID (1–40 lowercase ASCII letters, digits or hyphens).")
    if not PHASE_RE.fullmatch(args.phase) or not 0 <= args.offset <= 100000000:
        raise ValueError("Invalid phase or offset.")
    count = int(env["FILM_COUNT"])
    out = ROOT / "results" / run_id
    out.mkdir(parents=True, exist_ok=True)
    if args.command == "create":
        k6 = find_tool("k6")
        dump = find_tool("pg_dump")
        if counts(env, run_id) != "0|0":
            raise RuntimeError("This RUN_ID already has rows. Do not retry blindly.")
        if any(out.iterdir()):
            raise RuntimeError("Results already exist for this ID. Do not overwrite evidence.")
        initial = total(env)
        env["START_TOTAL"] = str(initial)
        schema = execute([dump, "-w", "--schema-only", "--no-owner", "--no-privileges",
                          "-h", env["PGHOST"], "-p", env["PGPORT"], "-d", "onlyseans_perf"], env).stdout
        new_file(out / "schema-before.sql", schema)
        capture_environment(env, out, k6)
        parameters(out / "create-parameters.json", {
            "start_total": initial, "expected_created": count,
            "vus": int(env["CREATE_VUS"]), "max_duration": env["CREATE_MAX_DURATION"]})
        rc = run_k6(env, "create.js", out / "create", k6)
        actual = counts(env, run_id)
        end = total(env)
        parameters(out / "create-verification.json", {
            "run_rows_and_distinct_titles": actual, "end_total": end, "exit_code": rc})
        if rc != 0 or actual != f"{count}|{count}" or end != initial + count:
            raise RuntimeError("API/DB count check failed. Evidence saved; no automatic retry.")
        verify_summary(out / "create.json", "create")
        print(f"Verified: {count} unique films created through API.")
        return
    if counts(env, run_id) != f"{count}|{count}":
        raise RuntimeError(f"Expected {count} generated films for RUN_ID.")
    expected_total = total(env)
    if args.offset + int(env["READ_LIMIT"]) > expected_total:
        raise RuntimeError("Requested page is not full; choose another offset.")
    env.update(EXPECTED_TOTAL=str(expected_total), READ_OFFSET=str(args.offset))
    stem = out / f"{args.phase}-offset-{args.offset}"
    if args.command == "read":
        k6 = find_tool("k6")
        parameters(Path(str(stem) + "-parameters.json"), {
            "offset": args.offset, "limit": int(env["READ_LIMIT"]), "expected_total": expected_total,
            "vus": int(env["READ_VUS"]), "duration": env["READ_DURATION"]})
        if run_k6(env, "read.js", stem, k6) != 0:
            raise RuntimeError("Read run failed. See log and JSON.")
        verify_summary(stem.with_suffix(".json"), "read")
    else:
        plan = execute(psql_args(env) + ["-v", f"page_offset={args.offset}",
                                       "-v", f"page_limit={env['READ_LIMIT']}", "-f", "diagnose.sql"], env)
        new_file(Path(str(stem) + "-plan.txt"), plan.stdout + plan.stderr)
        print(f"Saved plan: {stem}-plan.txt")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, RuntimeError, OSError, subprocess.SubprocessError) as error:
        print(f"ERROR: {error}", file=sys.stderr)
        sys.exit(1)
