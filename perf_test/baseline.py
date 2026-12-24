#!/usr/bin/env python3
import json
import os
import sys
import urllib.request
from pathlib import Path
import run

ROOT = Path(__file__).resolve().parent
DIR = ROOT / "baseline"
QUERY = """
SELECT coalesce(json_agg(row_to_json(q) ORDER BY q.table_name,q.index_name),'[]'::json)
FROM (
 SELECT t.relname AS table_name, n.nspname AS schema_name, i.relname AS index_name,
        pg_get_indexdef(i.oid) AS definition,
        format('DROP INDEX %I.%I;',n.nspname,i.relname) AS drop_sql
 FROM pg_index x JOIN pg_class i ON i.oid=x.indexrelid
 JOIN pg_class t ON t.oid=x.indrelid JOIN pg_namespace n ON n.oid=i.relnamespace
 WHERE n.nspname='public' AND t.relname IN ('film','film_file','file','film_genre','genre')
 AND NOT (x.indisprimary OR x.indisunique OR x.indisexclusion OR x.indisreplident)
 AND NOT EXISTS (SELECT 1 FROM pg_constraint k WHERE k.conindid=i.oid)
 ORDER BY t.relname,i.relname
) q;
"""
ALL_INDEXES = """
SELECT coalesce(json_agg(row_to_json(q) ORDER BY q.tablename,q.indexname),'[]'::json)
FROM (SELECT tablename,indexname,indexdef FROM pg_indexes WHERE schemaname='public'
AND tablename IN ('film','film_file','file','film_genre','genre')) q;
"""

def checked_env(empty=True):
    env = run.configuration(os.environ)
    if env["PGPORT"] != "25432" or env["API_BASE_URL"] != "http://127.0.0.1:28080":
        raise RuntimeError("Unexpected isolated instance ports.")

    if run.scalar(env, "SELECT current_database();") != "onlyseans_perf":
        raise RuntimeError("Unexpected database name.")
    if empty and run.total(env) != 0:
        raise RuntimeError("Expected a fresh database with zero films.")
    opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with opener.open(env["API_BASE_URL"]+"/films?limit=1&offset=0", timeout=15) as response:
        if response.status != 200 or json.load(response)["total"] != run.total(env):
            raise RuntimeError("API does not match test database.")
    return env

def indices(env, query=QUERY):
    return json.loads(run.scalar(env, query))

def write_json(path, data):
    run.new_file(path,json.dumps(data,ensure_ascii=False,indent=2)+"\n")

def transact(env, statements):
    run.execute(run.psql_args(env),env,sql="BEGIN;\nSET LOCAL lock_timeout='10s';\n"+statements+"\nCOMMIT;\n")

def main():
    if len(sys.argv)!=2 or sys.argv[1] not in ("snapshot","drop","restore"):
        raise ValueError("Usage: baseline.py snapshot|drop|restore")
    command=sys.argv[1]
    env=checked_env(empty=command!="restore")
    if command=="snapshot":
        if DIR.exists() or (ROOT/"init.sql").exists():
            raise RuntimeError("Snapshot already exists; preserve evidence.")
        candidates=indices(env)
        dump=run.execute([run.find_tool("pg_dump"),"-w","--schema-only","--no-owner","--no-privileges",
               "-h",env["PGHOST"],"-p",env["PGPORT"],"-d","onlyseans_perf"],env).stdout
        if not dump.strip():
            raise RuntimeError("Empty DDL dump.")
        DIR.mkdir()
        run.new_file(ROOT/"init.sql",dump)
        write_json(DIR/"indexes-before.json",indices(env,ALL_INDEXES))
        write_json(DIR/"selected-indexes.json",candidates)
        run.new_file(DIR/"drop-indexes.sql","\n".join(i["drop_sql"] for i in candidates)+"\n")
        run.new_file(DIR/"restore-indexes.sql","\n".join(i["definition"].rstrip(";")+";" for i in candidates)+"\n")
        commit=run.execute(["git","rev-parse","HEAD"],env).stdout.strip()
        run.new_file(DIR/"source-commit.txt",commit+"\n")
        print("Saved init.sql; eligible indexes:",len(candidates))
        for i in candidates: print(i["table_name"],i["index_name"])
    elif command=="drop":
        if (DIR/"indexes-after-drop.json").exists():
            raise RuntimeError("Baseline already recorded. Do not repeat.")
        candidates=json.loads((DIR/"selected-indexes.json").read_text())
        if candidates!=indices(env):
            raise RuntimeError("Indexes changed since snapshot. Stop and review.")
        if candidates:
            transact(env,(DIR/"drop-indexes.sql").read_text())
        remaining=indices(env)
        write_json(DIR/"indexes-after-drop.json",indices(env,ALL_INDEXES))
        if remaining:
            raise RuntimeError("Some eligible indexes remain.")
        print("Baseline ready; removed",len(candidates),"secondary indexes. Constraints retained.")
    else:
        if not (DIR/"indexes-after-drop.json").is_file() or (DIR/"indexes-after-restore.json").exists():
            raise RuntimeError("Unexpected baseline state.")
        candidates=json.loads((DIR/"selected-indexes.json").read_text())
        if indices(env):
            raise RuntimeError("Unexpected catalog secondary indexes; review before restore.")
        if candidates:
            transact(env,(DIR/"restore-indexes.sql").read_text())
        if indices(env)!=candidates:
            raise RuntimeError("Restored index definitions differ.")
        write_json(DIR/"indexes-after-restore.json",indices(env,ALL_INDEXES))
        print("Restored",len(candidates),"secondary indexes.")

if __name__=="__main__":
    try: main()
    except (ValueError,RuntimeError,OSError) as exc:
        print("ERROR:",exc,file=sys.stderr)
        sys.exit(1)
