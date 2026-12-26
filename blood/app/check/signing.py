"""Signing in to a Shepherdr: from the browser, for `signed_in.py`, `notices.py` and `long.py`, and without one."""
import base64, hashlib, json, os, re, ssl, subprocess, threading

from tools import *

HOST = "shepherdr.example"


def relay(host=HOST, port=PORT, at=PORT + 1, late=None):
    """The HTTPS in front of the Shepherdr on `port`. `late` says for a request how many seconds its answer is held back."""
    key, cert = f"{FOLDER}/{host}.key", f"{FOLDER}/{host}.cert"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-days", "2", "-subj", f"/CN={host}", "-addext", f"subjectAltName=DNS:{host}",
        "-keyout", key, "-out", cert], check=True, capture_output=True)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); context.load_cert_chain(cert, key)
    listener = socket.create_server(("127.0.0.1", at))

    def pipe(a, b, seen=lambda data: None):
        try:
            while data := a.recv(65536): seen(data); b.sendall(data)
        except OSError: pass
        for s in (a, b):
            try: s.shutdown(socket.SHUT_RDWR)
            except OSError: pass

    def serve(raw):
        try: a, b = context.wrap_socket(raw, server_side=True), socket.create_connection(("127.0.0.1", port))
        except OSError: raw.close(); return
        wait = [0]
        # A request can come in several pieces.
        def asked(data): wait[0] = late and late(data) or wait[0]
        def answered(data): time.sleep(wait[0]); wait[0] = 0
        threading.Thread(target=pipe, args=(a, b, asked), daemon=True).start(); pipe(b, a, answered)

    def accept():
        while True: threading.Thread(target=serve, args=(listener.accept()[0],), daemon=True).start()
    threading.Thread(target=accept, daemon=True).start()


def cookie(tab, host=HOST): return next((f"Cookie: {c['name']}={c['value']}" for c in tab.call("Network.getCookies", urls=[f"https://{host}/"])["cookies"] if c["name"] == "__Host-shepherdr_session"), None)
def passkey(tab): tab.call("WebAuthn.enable"); tab.keys = tab.call("WebAuthn.addVirtualAuthenticator", options={"protocol": "ctap2", "ctap2Version": "ctap2_1", "transport": "internal", "hasResidentKey": True, "hasUserVerification": True, "isUserVerified": True, "automaticPresenceSimulation": True})["authenticatorId"]
def is_home(tab): return tab.until("document.body?.innerText.includes('Live') && document.body.innerText.includes('engine')")


def trust(tab, link, label):
    tab.open(link); tab.until("!!document.querySelector('input')")
    tab.js(f"(e => {{ e.value = {json.dumps(label)}; e.dispatchEvent(new Event('input', {{bubbles: true}})) }})(document.querySelector('input'))")
    tab.press("Trust this device")


def text64(data): return base64.urlsafe_b64encode(data).decode().rstrip("=")


class Passkey:
    """A made-up passkey for `host`. Its key is made and used by `openssl`."""
    def __init__(self, host):
        self.host, self.id, self.user = host, os.urandom(32), None; self.key = f"{FOLDER}/{self.id.hex()}.passkey"
        self.openssl("ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", self.key)

    def openssl(self, *words, data=b""): return subprocess.run(["openssl", *words], input=data, check=True, capture_output=True, timeout=20).stdout

    def answer(self, kind, public, flags, more=b""):
        """What the browser and the passkey say to a question: a user is there, and was checked."""
        said = json.dumps({"type": f"webauthn.{kind}", "challenge": public["challenge"], "origin": f"https://{self.host}", "crossOrigin": False}).encode()
        return said, hashlib.sha256(self.host.encode()).digest() + bytes([flags, 0, 0, 0, 0]) + more

    def reply(self, **response): return {"id": text64(self.id), "rawId": text64(self.id), "type": "public-key", "response": {k: v if isinstance(v, (str, list)) else text64(v) for k, v in response.items()}, "clientExtensionResults": {}}

    def make(self, public):
        self.user = public["user"]["id"]; point = self.openssl("ec", "-in", self.key, "-pubout", "-outform", "DER")[-64:]
        cose = b"\xa5\x01\x02\x03\x26\x20\x01\x21\x58\x20" + point[:32] + b"\x22\x58\x20" + point[32:]
        said, data = self.answer("create", public, 0x45, bytes(16) + len(self.id).to_bytes(2, "big") + self.id + cose)
        return self.reply(clientDataJSON=said, attestationObject=b"\xa3\x63fmt\x64none\x67attStmt\xa0\x68authData\x58" + bytes([len(data)]) + data, transports=["internal"])

    def use(self, public):
        said, data = self.answer("get", public, 0x05)
        return self.reply(clientDataJSON=said, authenticatorData=data, signature=self.openssl("dgst", "-sha256", "-sign", self.key, data=data + hashlib.sha256(said).digest()), userHandle=self.user)


class Somebody:
    """Somebody with a passkey and a sign-in of their own, but without a browser. Asks what a `Program` is asked."""
    get, post, page = Program.get, Program.post, Program.page

    def __init__(self, program, passkey): self.program, self.passkey, self.cookie = program, passkey, None
    def __getattr__(self, name): return getattr(self.program, name)
    def raw(self, method, path, *headers, body=b""): return self.program.raw(method, path, *([f"Cookie: {self.cookie}"] if self.cookie else []), *headers, body=body)

    def ceremony(self, what, act, **body):
        """Asks for a question, answers it, and takes the new sign-in."""
        began = self.post(f"/api/auth/{what}/begin", body=json.dumps(body).encode()); asked = re.search(r"__Host-shepherdr_ceremony_\w+=[^;]+", began)
        if not asked: raise ValueError(f"{what}: {began[:200]!r}")
        answer = json.dumps(act(json.loads(began.split("\r\n\r\n", 1)[1])["publicKey"])).encode()
        said = self.program.post(f"/api/auth/{what}/finish", "Cookie: " + "; ".join(c for c in (self.cookie, asked[0]) if c), body=answer); own = re.search(r"__Host-shepherdr_session=[^;]+", said)
        if not said.startswith("HTTP/1.1 200") or not own: raise ValueError(f"{what}: {said[:200]!r}")
        self.cookie = own[0]

    def trust(self, link): self.ceremony("trust", self.passkey.make, label="Somebody", token=link.split("#trust=")[1])
    def sign_in(self): self.ceremony("sign-in", self.passkey.use)
    def renew(self): self.ceremony("reauthenticate", self.passkey.use)

    def sign_out(self):
        said = self.post("/api/auth/sign-out")
        if not said.startswith("HTTP/1.1 200"): raise ValueError(f"sign-out: {said[:200]!r}")
        self.cookie = None
