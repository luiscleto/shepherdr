#!/usr/bin/env python3
"""Asks a running program for the page's files in every form and compares them with a folder.

    pages.py PORT PAGE_FOLDER      the folder that the program was built with; a few seconds
"""
import gzip, http.client, os, re, sys

PORT, FOLDER = int(sys.argv[1]), sys.argv[2]
failed = count = 0


def check(what, good, more=""):
    global failed, count
    count += 1
    if not good: failed += 1; print("FAIL", what, more)


def ask(path, method="GET", **headers):
    c = http.client.HTTPConnection("127.0.0.1", PORT, timeout=5)
    c.putrequest(method, path, skip_accept_encoding=True)
    c.putheader("Origin", f"http://127.0.0.1:{PORT}")
    for name, value in headers.items(): c.putheader(name.replace("_", "-"), value)
    c.endheaders()
    r = c.getresponse(); body = r.read(); c.close()
    return r.status, {k.lower(): v for k, v in r.getheaders()}, body


KINDS = {"js": "text/javascript; charset=utf-8", "css": "text/css; charset=utf-8", "wasm": "application/wasm", "html": "text/html; charset=utf-8"}
tags, sizes = {}, []
files = {"/" + n.replace("bloodterm-", "bloodterm/", 1): open(os.path.join(FOLDER, n), "rb").read() for n in sorted(os.listdir(FOLDER))}
for path, data in {**files, "/": files["/index.html"], "/no/such/file": files["/index.html"]}.items():
    status, plain, body = ask(path)
    check(f"{path} plain", status == 200 and body == data and "content-encoding" not in plain, status)
    check(f"{path} no-cache and a tag", plain["cache-control"] == "no-cache" and re.fullmatch('"[0-9a-f]{32}"', plain["etag"]), plain)
    kind = KINDS.get((path if path in files else "/index.html").rsplit(".", 1)[-1])
    check(f"{path} type", not kind or plain["content-type"] == kind, plain.get("content-type"))
    status, small, body = ask(path, Accept_Encoding="gzip, deflate, br")
    two = "content-encoding" in small
    if two:
        check(f"{path} gzip", status == 200 and small["content-encoding"] == "gzip" and gzip.decompress(body) == data and len(body) < len(data))
        check(f"{path} two tags", small["etag"] != plain["etag"])
        check(f"{path} Vary on both", plain.get("vary") == small.get("vary") == "Accept-Encoding")
    else: check(f"{path} one form", body == data and small["etag"] == plain["etag"] and "vary" not in plain and len(gzip.compress(data)) > len(data) * 0.93)
    if path in files: sizes.append((path, len(data), len(body))); tags.setdefault(plain["etag"], set()).add(data); tags.setdefault(small["etag"], set()).add(data)
    for encoding, form in (("", plain), ("gzip", small)):
        extra = {"Accept_Encoding": encoding} if encoding else {}
        tag, other = form["etag"], (small if form is plain else plain)["etag"]
        what = f"{path} {encoding or 'plain'}"
        for method in "GET", "HEAD":
            status, h, body = ask(path, method, If_None_Match=f'"a", W/{tag}', **extra)
            check(f"{what} {method} 304", status == 304 and body == b"" and h["etag"] == tag and h.get("vary") == form.get("vary") and h["cache-control"] == "no-cache"
                  and not {"content-type", "content-encoding", "content-length"} & set(h) and h["content-security-policy"] == form["content-security-policy"], h)
        check(f"{what} HEAD", (lambda r: (r[0], r[2], r[1]["etag"], r[1].get("content-encoding")) == (200, b"", tag, form.get("content-encoding")))(ask(path, "HEAD", **extra)))
        if two: check(f"{what} the other form's tag", ask(path, If_None_Match=other, **extra)[0] == 200)
        check(f"{what} If-Match", ask(path, If_Match=tag, **extra)[0] == 200 and ask(path, If_Match="*", **extra)[0] == 200)
        check(f"{what} If-Match another", [ask(path, If_Match=t, **extra)[0::2] for t in ('"a"', "W/" + tag)] == [(412, b"")] * 2)
        # No ranges, as before: the whole of the chosen form, and nothing that offers them.
        status, h, body = ask(path, Range="bytes=1-3", If_Range=tag, **extra)
        check(f"{what} Range", status == 200 and (gzip.decompress(body) if h.get("content-encoding") else body) == data and "accept-ranges" not in h and "content-range" not in h, status)
    status, h, body = ask(path, "POST", Accept_Encoding="gzip", If_None_Match=plain["etag"])
    check(f"{path} POST as before", status == 405 and not {"etag", "vary", "content-encoding"} & set(h), status)
    check(f"{path} q=0", "content-encoding" not in ask(path, Accept_Encoding="br, gzip;q=0")[1])
check("a second address for the terminal's files", all(ask(p.replace("/bloodterm/", "/bloodterm/again/"))[2] == d for p, d in files.items() if p.startswith("/bloodterm/")))
check("each content has its own tags", all(len(d) == 1 for d in tags.values()))
for path in "/healthz", "/api/none":
    h = ask(path, Accept_Encoding="gzip")[1]
    check(f"{path} is untouched", not {"etag", "vary", "content-encoding"} & set(h), h)
check("the build's own name is no address", ask("/app.js.gz")[2] == files["/index.html"])
print(f"{count - failed} of {count} pass;", ", ".join(f"{p[1:]} {a}" + (f" -> {b}" if a != b else "") for p, a, b in sizes))
sys.exit(bool(failed))
