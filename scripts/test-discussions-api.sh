#!/bin/sh
# Из корня backend: sh scripts/test-discussions-api.sh
# Полный тест: DISCUSSIONS_CREDENTIALS=/путь/к/user.json sh scripts/test-discussions-api.sh
# user.json содержит {"email":"...","password":"..."}. Используйте тестовую БД.
# DISCUSSIONS_API=http://localhost:8000/api проверяет также прокси фронтенда.
# Зависимости: curl, python3, websocket-client (в Ubuntu python3-websocket).
set -eu
umask 077
exec python3 -u - <<'PY'
import json
import os
import secrets
import signal
import subprocess
import sys
import tempfile
import time
from contextlib import closing, ExitStack
from http.cookiejar import MozillaCookieJar
from pathlib import Path
from urllib.parse import urlsplit

try:
    from websocket import create_connection
except ImportError:
    sys.exit("Установите websocket-client (в Ubuntu пакет python3-websocket).")

api = os.getenv("DISCUSSIONS_API", "http://127.0.0.1:8080").rstrip("/")
url = urlsplit(api)
if url.scheme not in ("http", "https") or not url.hostname or url.username or url.query or url.fragment:
    sys.exit("Проверьте DISCUSSIONS_API, ожидается базовый URL API.")
origin = f"{url.scheme}://{url.netloc}"
endpoint = ("wss" if url.scheme == "https" else "ws") + api[api.index(":"):] + "/discussions/ws"
credentials = os.getenv("DISCUSSIONS_CREDENTIALS")
photo = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def http(path, status=200, method="GET", body=None, auth=False):
    args = ["curl", "-q", "-sS", "--max-time", "15", "-X", method,
            "-H", "Origin: " + origin, "-w", "\n%{http_code}", api + path]
    if auth:
        args += ["-b", jar, "-c", jar]
    if body is not None:
        args += ["-H", "Content-Type: application/json", "--data-binary", "@-"]
    raw = subprocess.check_output(args, input=json.dumps(body).encode()).decode()
    data, actual = raw.rsplit("\n", 1)
    print(f"{method} {path} → HTTP {actual}")
    check(actual == str(status), f"{path} — ожидался HTTP {status}, получен {actual}")
    return json.loads(data) if data else None


def connect(auth=False):
    cookie = None
    if auth:
        cookies = MozillaCookieJar(jar)
        cookies.load(ignore_discard=True, ignore_expires=True)
        cookie = "; ".join(f"{c.name}={c.value}" for c in cookies if c.name.startswith("session_id") and (not c.secure or url.scheme == "https"))
        check(cookie, "После входа не найдена сессионная cookie")
    ws = create_connection(endpoint, origin=origin, cookie=cookie, timeout=8)
    print(f"WS {endpoint} → {ws.getstatus()} ({'автор' if auth else 'гость'})")
    return closing(ws)


def receive(ws, **expected):
    deadline = time.monotonic() + 8
    while time.monotonic() < deadline:
        ws.settimeout(max(0.1, deadline - time.monotonic()))
        raw = ws.recv()
        check(raw, "Сервер закрыл WebSocket")
        event = json.loads(raw)
        if all(event.get(k) == v for k, v in expected.items()):
            ws.settimeout(8)
            return event
    raise RuntimeError(f"Не получено событие {expected}")


def command(ws, action, status, **fields):
    key = secrets.token_hex(8)
    ws.send(json.dumps(dict(type=action, requestId=key, **fields), ensure_ascii=False))
    result = receive(ws, type="result", requestId=key)
    print(f"WS {action} → {result.get('status')}")
    check(result.get("status") == status, f"{action} — ожидался статус {status}")
    return result


def event(action, mid, **fields):
    receive(guest, type=action, messageId=mid, **fields)
    print(f"  Второе подключение получило {action}, сообщение {mid}")


def pages(path):
    after = 0
    while True:
        batch = http(path + (("&" if "?" in path else "?") + f"after={after}" if after else ""))
        check(isinstance(batch, list) and len(batch) <= 100, "Неверный формат страницы")
        for item in batch:
            check(int(item["id"]) > after, "Нарушена пагинация по ID")
            after = int(item["id"])
            yield item
        if len(batch) < 100:
            return


def scenario(author, uid, emoji):
    film = http("/films?limit=1")["films"][0]["id"]
    marker = "Проверка WS " + secrets.token_hex(8)
    first, answer = marker + " начало", marker + " ответ"
    tid = http("/discussions", 201, "POST", {"filmId": film, "topic": marker, "text": first}, True)["id"]
    check(isinstance(tid, str) and tid.isdigit(), "Нет ID созданного треда")
    path = f"/discussions/{tid}/messages"
    listing = f"/discussions?filmId={film}"

    def thread():
        return next((t for t in pages(listing) if t["id"] == tid), None)

    def message(mid):
        return next((m for m in pages(path) if m["id"] == mid), None)

    def mine(row):
        return row["userId"] == uid and row["text"] in (first, answer, answer + " исправлен")

    print(f"Тестовый тред {tid} — {marker}")
    try:
        root = next(m for m in pages(path) if mine(m) and m["text"] == first)["id"]
        check(thread()["topic"] == marker, "Тема отсутствует в списке фильма")
        for liked in (True, False):
            http(f"/discussions/{tid}/like", 204, "POST", auth=True)
            check(thread()["rating"] == int(liked), "Не изменился рейтинг темы")
        command(author, "reply", 400, threadId=tid, text="   ")
        mid = command(author, "reply", 201, threadId=tid, text=answer,
                      quoteId=root, images=[photo])["messageId"]
        event("reply", mid, threadId=tid)
        row = command(guest, "message", 200, threadId=tid, messageId=mid)["message"]
        check(mine(row) and row["text"] == answer and row["quoteId"] == root, "Неверный ответ или цитата")
        check(http(path + "?limit=1")[0]["id"] == mid, "Неверное последнее сообщение")
        check(http(path + "?limit=1&before=" + mid)[0]["id"] == root, "Ошибка курсора before")
        photos = f"/discussion-messages/{mid}/photos"
        check(http(photos) == [photo], "Фото не совпадает с отправленным")
        check(http(path + "?after=" + root)[0]["id"] == mid, "Ошибка курсора after")
        command(author, "reaction", 400, messageId=mid, emoji="invalid")
        for active in (True, False):
            command(author, "reaction", 204, messageId=mid, emoji=emoji)
            event("reaction", mid)
            votes = command(guest, "message", 200, threadId=tid, messageId=mid)["message"].get("votes") or []
            check(any(v["emoji"] == emoji and v["userId"] == uid for v in votes) == active,
                  "Состояние реакции не совпало")
        command(author, "edit", 204, messageId=mid, text=answer + " исправлен")
        event("edit", mid)
        row = command(guest, "message", 200, threadId=tid, messageId=mid)["message"]
        check(row["edited"], "Сервер не выставил edited после правки")
        check(row["text"] == answer + " исправлен" and row["quoteId"] == root,
              "Правка не сохранилась или потеряна цитата")
        check(http(photos) == [photo], "При правке потеряно фото")
        for target in (mid, root):
            command(author, "delete", 204, messageId=target)
            event("delete", target)
            check(message(target) is None, "Удалённое сообщение осталось в истории")
        http(photos, 404)
        command(author, "edit", 404, messageId=mid, text=answer)
        check(thread() is None, "Пустая тема осталась в списке")
    finally:
        # При сбое находим только сообщения этого запуска, даже если потерялся ответ WS.
        for row in reversed(list(pages(path))):
            if mine(row):
                print("Очистка тестового сообщения", row["id"])
                http("/discussion-messages/" + row["id"], 204, "DELETE", auth=True)


def interrupt(*_):
    raise KeyboardInterrupt


signal.signal(signal.SIGTERM, interrupt)
try:
    with tempfile.TemporaryDirectory() as folder, ExitStack() as stack:
        jar = str(Path(folder) / "cookies")
        Path(jar).touch()
        print("Публичные запросы и проверка прав гостя")
        options = http("/discussions/reactions")
        check(options["limit"] > 0 and options["emojis"], "Пустые настройки реакций")
        sample = next(pages("/discussions"), None)
        if sample:
            next(pages("/discussions/" + sample["id"] + "/messages"), None)
        http("/discussions?after=-1", 400)
        http("/discussions/0/messages", 400)
        http("/discussions", 401, "POST", {})
        guest = stack.enter_context(connect())
        guest.send('{"type":"ping"}')
        receive(guest, type="pong")
        print("WS ping → pong")
        for action in ("reply", "edit", "reaction", "delete"):
            command(guest, action, 401, threadId="0", messageId="0")
        if credentials:
            print("Проверка записи и доставки событий")
            login = json.loads(Path(credentials).read_text())
            user = http("/login", 200, "POST", login, True)["user"]
            stack.callback(http, "/logout", 204, "POST", auth=True)
            author = stack.enter_context(connect(True))
            scenario(author, str(user["id"]), options["emojis"][0])
        else:
            print("Запись пропущена. Для полного теста задайте DISCUSSIONS_CREDENTIALS.")
    print("Все проверки выбранного режима прошли.")
except KeyboardInterrupt:
    sys.exit(130)
except Exception as exc:
    sys.exit(f"Проверка не прошла ({type(exc).__name__}): {exc}")
PY
