#!/usr/bin/env python3
"""Asks a running program for the page's files in every form and compares them with a folder.

    pages.py PORT PAGE_FOLDER      `page` in the folder that app/build.sh made; a few seconds

The Brotli forms are compared with the files of the folder, which the build has unpacked and compared.
"""
import gzip, hashlib, http.client, os, re, sys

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
names = [n for n in sorted(os.listdir(FOLDER)) if not n.endswith((".gz", ".br"))]
files, brotli = {}, {}
for n in names:
    path = "/" + re.sub("^kept-([0-9a-f]{32})-", r"kept/\1/", n).replace("bloodterm-", "bloodterm/", 1); files[path] = open(os.path.join(FOLDER, n), "rb").read()
    if os.path.exists(os.path.join(FOLDER, n + ".br")): brotli[path] = open(os.path.join(FOLDER, n + ".br"), "rb").read()
kept = [p for p in files if p.startswith("/kept/")]; hashes = {p.split("/")[2] for p in kept}
if kept:
    HASH, = hashes
    # The same sum as in app/keep, so a file that changes without its address shows here.
    sums = b"".join(f"kept-{n[38:]}\n".encode() + hashlib.sha256(open(os.path.join(FOLDER, n), "rb").read()).digest() for n in names if n.startswith("kept-"))
    check("the address is the content's", HASH == hashlib.sha256(sums).hexdigest()[:32], HASH)
    fixed = {p[1:] for p in files if p not in kept}
    check("only these are asked for each time", fixed == {"index.html", "service-worker.js", "manifest.webmanifest", "icon.svg", "icon-192.png", "icon-512.png", "apple-touch-icon.png", "IBM-Plex-Mono-LICENSE.txt"}, fixed)
    for path in kept:
        name = path[39:]
        for other, keep in (f"/{name}", "no-cache"), (f"/kept/{'0' * 32}/{name}", "no-store"):
            status, h, body = ask(other)
            check(f"{other} isn't kept", (status, h["cache-control"], body) == (200, keep, files[path]), h)
    for path in f"/kept/{HASH}/none.js", f"/kept/{HASH}/index.html", f"/kept/{'0' * 32}/none.js", f"/kept/{HASH}":
        status, h, body = ask(path)
        check(f"{path} is nothing", (status, h["cache-control"]) == (404, "no-store"), h)
named = re.findall(r'(?:src|href)="(/[^"]+)"', files["/index.html"].decode())
check("index.html names only files", named and all(p in files for p in named), named)
for path, data in {**files, "/": files["/index.html"], "/no/such/file": files["/index.html"]}.items():
    keep = "max-age=31536000, immutable" if path in kept else "no-cache"
    status, plain, body = ask(path)
    check(f"{path} plain", status == 200 and body == data and "content-encoding" not in plain, status)
    check(f"{path} {keep} and a tag", plain["cache-control"] == keep and re.fullmatch('"[0-9a-f]{32}"', plain["etag"]), plain)
    kind = KINDS.get((path if path in files else "/index.html").rsplit(".", 1)[-1])
    check(f"{path} type", not kind or plain["content-type"] == kind, plain.get("content-type"))
    status, small, body = ask(path, Accept_Encoding="gzip, deflate")
    file = path if path in files else "/index.html"; packed = len(body)
    zipped = "content-encoding" in small; two = zipped or file in brotli
    if zipped:
        check(f"{path} gzip", status == 200 and small["content-encoding"] == "gzip" and gzip.decompress(body) == data and len(body) < len(data))
        check(f"{path} two tags", small["etag"] != plain["etag"])
    else: check(f"{path} no gzip", body == data and small["etag"] == plain["etag"] and len(gzip.compress(data)) > len(data) * 0.93)
    status, best, body = ask(path, Accept_Encoding="gzip, deflate, br, zstd")
    if file in brotli:
        check(f"{path} Brotli", (status, best["content-encoding"], body) == (200, "br", brotli[file]) and len(body) < min(packed, len(data)), (status, best))
        check(f"{path} a tag for each form", len({h["etag"] for h in (plain, small, best)}) == 2 + zipped)
    else: check(f"{path} no Brotli", best["etag"] == small["etag"], best)
    check(f"{path} Vary on all", {h.get("vary") for h in (plain, small, best)} == {"Accept-Encoding" if two else None}, plain)
    for said, form in ("br;q=0.9, gzip", small), ("gzip;q=0.5, br;q=0.5", best), ("br;q=0, gzip", small), ("br;q=0, gzip;q=0", plain), ("identity, br;q=0.9, gzip;q=0.9", plain), ("BR", best if file in brotli else plain):
        check(f"{path} {said}", ask(path, Accept_Encoding=said)[1]["etag"] == form["etag"])
    if path in files:
        sizes.append((path, *dict.fromkeys((len(data), packed, len(body)))))
        for h in plain, small, best: tags.setdefault(h["etag"], set()).add(data)
    for encoding, form in (("", plain), ("gzip", small), ("br, gzip", best)):
        extra = {"Accept_Encoding": encoding} if encoding else {}
        tag, others = form["etag"], {h["etag"] for h in (plain, small, best)} - {form["etag"]}
        what = f"{path} {encoding or 'plain'}"
        for method in "GET", "HEAD":
            status, h, body = ask(path, method, If_None_Match=f'"a", W/{tag}', **extra)
            check(f"{what} {method} 304", status == 304 and body == b"" and h["etag"] == tag and h.get("vary") == form.get("vary") and h["cache-control"] == keep
                  and not {"content-type", "content-encoding", "content-length"} & set(h) and h["content-security-policy"] == form["content-security-policy"], h)
        check(f"{what} HEAD", (lambda r: (r[0], r[2], r[1]["etag"], r[1].get("content-encoding")) == (200, b"", tag, form.get("content-encoding")))(ask(path, "HEAD", **extra)))
        for other in others: check(f"{what} another form's tag", ask(path, If_None_Match=other, **extra)[0] == 200)
        check(f"{what} If-Match", ask(path, If_Match=tag, **extra)[0] == 200 and ask(path, If_Match="*", **extra)[0] == 200)
        check(f"{what} If-Match another", [ask(path, If_Match=t, **extra)[0::2] for t in ('"a"', "W/" + tag)] == [(412, b"")] * 2)
        # No ranges, as before: the whole of the chosen form, and nothing that offers them.
        status, h, body = ask(path, Range="bytes=1-3", If_Range=tag, **extra)
        check(f"{what} Range", status == 200 and {"gzip": lambda: gzip.decompress(body) == data, "br": lambda: body == brotli[file], None: lambda: body == data}[h.get("content-encoding")]() and "accept-ranges" not in h and "content-range" not in h, status)
    status, h, body = ask(path, "POST", Accept_Encoding="gzip, br", If_None_Match=plain["etag"])
    check(f"{path} POST as before", status == 405 and not {"etag", "vary", "content-encoding"} & set(h), status)
check("a second address for the terminal's files", all(ask(p[p.index("/bloodterm/"):].replace("/bloodterm/", "/bloodterm/again/"))[2] == d for p, d in files.items() if "/bloodterm/" in p))
check("each content has its own tags", all(len(d) == 1 for d in tags.values()))
for path in "/healthz", "/api/none":
    h = ask(path, Accept_Encoding="gzip, br")[1]
    check(f"{path} is untouched", not {"etag", "vary", "content-encoding"} & set(h), h)
check("the build's own name is no address", all(ask(f"/page.js.{e}")[2] == files["/index.html"] for e in ("gz", "br")))
print(f"{count - failed} of {count} pass;", ", ".join(f"{p[1:]} {' -> '.join(map(str, n))}" for p, *n in sizes))
sys.exit(bool(failed))
