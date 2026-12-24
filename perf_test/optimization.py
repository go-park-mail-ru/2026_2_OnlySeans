#!/usr/bin/env python3
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import urllib.request

import run
import baseline

ROOT = Path(__file__).resolve().parent
REPO = ROOT.parent
OUT = ROOT / "results" / "films-baseline-01"
REL = Path("services/catalog/internal/repository/postgres/film_repo.go")
OLD = (
    "\tlistFilmsQuery = `\n"
    "\t\tSELECT ` + filmColumns +\n"
    "\t\t` FROM film AS f \n"
    "\t\tORDER BY f.id\n"
    "\t\tLIMIT $1 OFFSET $2`"
)
NEW = (
    "\tlistFilmsQuery = `\n"
    "\t\tWITH page AS MATERIALIZED (\n"
    "\t\t\tSELECT id FROM film ORDER BY id LIMIT $1 OFFSET $2\n"
    "\t\t)\n"
    "\t\tSELECT ` + filmColumns + `\n"
    "\t\tFROM page JOIN film AS f ON f.id = page.id\n"
    "\t\tORDER BY f.id`"
)
OFFSETS = (0, 90000, 99999, 100000)

def git(*args):
    return subprocess.check_output(["git", "-C", str(REPO), *args], text=True)

def require(condition, message):
    if not condition:
        raise RuntimeError(message)

def patched(source):
    require(source.count(OLD) == 1, "Original listFilmsQuery not found exactly once; stop.")
    return source.replace(OLD, NEW, 1)

def expected_source():
    require(git("rev-parse","HEAD").strip() == (ROOT/"baseline/source-commit.txt").read_text().strip(),
            "Repository HEAD differs from baseline.")
    return git("show", "HEAD:"+str(REL))

def check_data(env):
    require(run.total(env) == 100000 and run.counts(env, "films-baseline-01") == "100000|100000",
            "Dataset differs from original 100000 films.")

def dump_pages(env, name, reference=None):
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self,*args,**kwargs):
            return None
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    pages = {}
    for offset in OFFSETS:
        url = env["API_BASE_URL"] + f"/films?limit=20&offset={offset}"
        for attempt in range(20):
            try:
                with opener.open(url, timeout=15) as response:
                    require(response.status == 200, "Unexpected HTTP status")
                    page = json.load(response)
                break
            except (OSError, ValueError):
                if attempt == 19:
                    raise
                time.sleep(3)
        require(page.get("total") == 100000 and page.get("offset") == offset and
                page.get("limit") == 20 and isinstance(page.get("films"), list) and
                len(page["films"]) == max(0, min(20, 100000 - offset)),
                f"Invalid page: offset {offset}")
        ids = [f["id"] for f in page["films"]]
        expected = run.scalar(env, "SELECT id FROM film ORDER BY id LIMIT 20 OFFSET :off;", off=offset)
        require(ids == [int(x) for x in expected.splitlines()], f"Wrong IDs: offset {offset}")
        pages[str(offset)] = page
    path = OUT / f"contract-{name}.txt"
    equality = reference is None or pages == json.loads((OUT/"contract-before.txt").read_text())
    run.new_file(path, json.dumps(pages,ensure_ascii=False,indent=2)+"\n")
    require(equality, "Film cards changed after optimization; stop.")
    print("API CONTRACT OK:", name, "first, deep, partial and empty pages", flush=True)

def main():
    env = run.configuration(os.environ)
    require(env["PGPORT"] == "25432" and env["API_BASE_URL"] == "http://127.0.0.1:28080" and
            env.get("PGUSER") == "perf_user", "Unexpected isolated DB/API configuration")
    require(run.scalar(env, "SELECT current_database();") == "onlyseans_perf", "Wrong database")
    check_data(env)
    command = sys.argv[1]
    source = REPO / REL
    original = expected_source()
    if command == "preflight":
        require(not git("status","--porcelain","--untracked-files=no").strip(),
                "Tracked files already changed; stop.")
        require(source.read_text() == original, "Source differs from recorded HEAD")
        patched(original)
        verify = json.loads((OUT/"create-verification.json").read_text())
        require(verify == {"run_rows_and_distinct_titles":"100000|100000","end_total":100000,"exit_code":0},
                "Creation verification failed")
        for stem in ("baseline-offset-0","baseline-offset-90000"):
            data = run.verify_summary(OUT/(stem+".json"), "read")
            require(data["metrics"]["http_req_failed{operation:read}"]["values"]["rate"] == 0 and
                    data["metrics"]["checks{operation:read}"]["values"]["rate"] == 1,
                    "Baseline read checks failed")
            require((OUT/(stem+"-plan.txt")).is_file(), "Baseline plan missing")
        require(not (ROOT/"baseline/indexes-after-restore.json").exists(), "Already restored; stop.")
        require(not baseline.indices(env), "Unexpected secondary indexes")
        dump_pages(env, "before")
    elif command == "patch":
        require(source.read_text() == original, "Original query changed unexpectedly")
        updated = patched(original)
        require(baseline.indices(env) == json.loads((ROOT/"baseline/selected-indexes.json").read_text()),
                "Indexes differ from saved snapshot")
        patchfile = ROOT/"optimization.patch"
        require(not patchfile.exists(), "Patch already exists")
        source.write_text(updated, encoding="utf-8")
        run.new_file(patchfile, git("diff","--no-ext-diff","--",str(REL)))
        subprocess.run(["git","-C",str(REPO),"diff","--check","--",str(REL)],check=True)
        print("Patched local listFilmsQuery only; no commits.", flush=True)
    elif command == "verify-indexes":
        require(source.read_text() == original, "Source changed during index-only phase")
        require(baseline.indices(env) == json.loads((ROOT/"baseline/selected-indexes.json").read_text()), "Indexes differ.")
        dump_pages(env, "indexes-restored", reference=True)
    elif command == "verify-optimized":
        require(source.read_text() == patched(original), "Optimized source differs")
        require(baseline.indices(env) == json.loads((ROOT/"baseline/selected-indexes.json").read_text()), "Indexes differ.")
        dump_pages(env, "optimized", reference=True)
    else:
        raise ValueError("Unexpected command")

if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, ValueError, OSError, subprocess.SubprocessError) as exc:
        print("ERROR:", exc, file=sys.stderr)
        sys.exit(1)
