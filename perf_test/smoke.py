#!/usr/bin/env python3
import http.cookiejar
import json
import os
import uuid
import urllib.request
import run

env=run.configuration(os.environ)
if run.scalar(env,"SELECT current_database();")!="onlyseans_perf" or run.total(env)!=0:
    raise RuntimeError("Smoke requires a fresh isolated database")
base=env["API_BASE_URL"]
jar=http.cookiejar.CookieJar()
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs): return None
client=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect(),urllib.request.HTTPCookieProcessor(jar))
def api(method,path,body=None,expected=200):
    req=urllib.request.Request(base+path,data=None if body is None else json.dumps(body).encode(),
        headers={"Content-Type":"application/json"},method=method)
    with client.open(req,timeout=30) as resp:
        if resp.status!=expected: raise RuntimeError(f"{method} {path}: HTTP {resp.status}")
        raw=resp.read()
        return json.loads(raw) if raw else None

api("POST","/login",{"email":env["PERF_ADMIN_EMAIL"],"password":env["PERF_ADMIN_PASSWORD"]})
assert any(c.name=="session_id" for c in jar),"Login has no session cookie"
assert api("GET","/films?limit=1&offset=0")["total"]==0
title="perf-smoke-"+uuid.uuid4().hex
payload={"title":title,"original_title":"Smoke test","film_type":"movie",
         "release_year":2020,"duration_min":95,"age_limit":12,"description":"Temporary load test record"}
film_id=api("POST","/films",payload,201)["id"]
if type(film_id) is not int or film_id<=0: raise RuntimeError("Invalid created id")
found=run.scalar(env,"SELECT id FROM public.film WHERE title=:'title';",title=title)
if found!=str(film_id): raise RuntimeError("New film not found in isolated DB")
page=api("GET","/films?limit=1&offset=0")
if page["total"]!=1 or page["films"][0]["id"]!=film_id:
    raise RuntimeError("Read verification failed; preserve temporary evidence.")
api("DELETE",f"/films/{film_id}",expected=204)
if run.total(env)!=0 or api("GET","/films?limit=1&offset=0")["total"]!=0:
    raise RuntimeError("Smoke cleanup verification failed.")
print("SMOKE OK: login, create, read, delete temporary film; database empty.")
