// Command passkeys records registrations and sign-ins that Chromium's virtual
// authenticator makes for today's Shepherdr.
//
//	passkeys <output file> <shepherdr> <chromium>
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
	"github.com/luiscleto/shepherdr/internal/oracle/browser"
)

const host = "shepherdr.example"

var (
	serverPort, relayPort, debugPort = oracle.Port(0), oracle.Port(1), oracle.Port(2)

	stops []func()
	out   strings.Builder
	outMu sync.Mutex
)

func stopAll() {
	for _, stop := range slices.Backward(stops) {
		stop()
	}
	stops = nil
}

func check(err error) {
	if err != nil {
		stopAll()
		fmt.Fprintln(os.Stderr, "passkeys:", err)
		os.Exit(1)
	}
}

func row(from, what, payload string) {
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Fprintf(&out, "%s\t%s\t%s\n", oracle.Escape(from), oracle.Escape(what), oracle.Escape(payload))
}

func main() {
	folder, err := os.MkdirTemp("", "o-")
	check(err)
	state := folder + "/config/shepherdr/access.json"
	row("from", "what", "payload")
	file := func() {
		data, err := os.ReadFile(state)
		check(err)
		row("shepherdr", "access.json", string(data))
	}
	step := func(text string) { row("", "step", text) }

	output, err := os.Create(folder + "/shepherdr.log")
	check(err)
	server := exec.Command(os.Args[2], "-listen", "127.0.0.1:"+serverPort, "-public-origin", "https://"+host,
		"-herdr-socket", folder+"/no-tui.sock", "-herdr-core-socket", folder+"/no-core.sock", "-session-lifetime", "7d")
	for _, name := range []string{"HOME=/home", "XDG_CONFIG_HOME=/config", "XDG_STATE_HOME=/state", "XDG_DATA_HOME=/data", "XDG_RUNTIME_DIR=/run", "TMPDIR=/tmp"} {
		key, value, _ := strings.Cut(name, "=")
		check(os.MkdirAll(folder+value, 0o700))
		server.Env = append(server.Env, key+"="+folder+value)
	}
	server.Env = append(server.Env, "PATH="+os.Getenv("PATH"))
	server.Stdout, server.Stderr = output, output
	check(server.Start())
	stops = append(stops, func() { _ = server.Process.Signal(syscall.SIGTERM); _ = server.Wait() })

	link := ""
	for range 100 {
		data, _ := os.ReadFile(output.Name())
		if link = regexp.MustCompile(`https://\S+#trust=\S+`).FindString(string(data)); link != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if link == "" {
		check(fmt.Errorf("no invitation, see %s", output.Name()))
	}

	key, certificate := makeCertificate()
	relay(key, certificate)
	pin := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	chromium, err := browser.Start(os.Args[3], folder+"/profile", debugPort,
		"--host-resolver-rules=MAP "+host+":443 127.0.0.1:"+relayPort+", MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
		"--ignore-certificate-errors-spki-list="+base64.StdEncoding.EncodeToString(pin[:]))
	check(err)
	stops = append(stops, chromium.Stop)
	page, err := chromium.Open()
	check(err)
	check(page.Call("WebAuthn.enable", nil, nil))
	authenticator := ""
	plug := func(options map[string]any) {
		if authenticator != "" {
			check(page.Call("WebAuthn.removeVirtualAuthenticator", map[string]any{"authenticatorId": authenticator}, nil))
		}
		all := map[string]any{"protocol": "ctap2", "ctap2Version": "ctap2_1", "transport": "internal", "hasResidentKey": true, "hasUserVerification": true, "isUserVerified": true, "automaticPresenceSimulation": true}
		for name, value := range options {
			all[name] = value
		}
		var added struct{ AuthenticatorID string }
		check(page.Call("WebAuthn.addVirtualAuthenticator", map[string]any{"options": all}, &added))
		authenticator = added.AuthenticatorID
	}

	step("Shepherdr starts for the first time")
	file()
	plug(nil)
	step("A new device opens the invitation and presses Trust this device")
	check(page.Call("Page.navigate", map[string]any{"url": link}, nil))
	check(page.Wait("document.querySelector('input')"))
	check(page.Run("document.querySelector('input').value = 'Phone <1>'", nil))
	check(page.Click("Trust this device"))
	check(page.Wait("document.cookie === '' && document.querySelector('h1')?.textContent === 'Home'"))
	file()

	step("It signs in again from a browser that isn't signed in")
	check(page.Call("Network.clearBrowserCookies", nil, nil))
	check(page.Call("Page.navigate", map[string]any{"url": "https://" + host + "/"}, nil))
	check(page.Click("Sign in with a passkey"))
	check(page.Wait("document.querySelector('h1')?.textContent === 'Home'"))
	file()

	// From here a script stands in for the page, on a picture of the same site:
	// Home would go on asking with the cookie that a confirmation replaces, and
	// the refusal takes the new cookie away. The page itself pauses for that.
	check(page.Call("Page.navigate", map[string]any{"url": "https://" + host + "/icon-192.png"}, nil))
	check(page.Wait("location.pathname === '/icon-192.png' && document.readyState === 'complete'"))
	result := func(text string) {
		row("browser", "result", text)
		if strings.Contains(text, "/api/") {
			check(fmt.Errorf("the script can't go on: %s", text))
		}
	}
	step("It confirms with its passkey while signed in")
	check(page.Run(script+`oracleSignIn('/api/auth/reauthenticate')`, nil))
	file()

	step("The same device is trusted a second time")
	var refused string
	check(page.Run(script+`oracleTrust(null, 'Again', null).then(() => 'made', e => e.name + ': ' + e.message)`, &refused))
	result(refused)

	// Chromium's authenticator makes none of the other seven that Go offers.
	for _, each := range []struct {
		name      string
		algorithm int
	}{{"ES256", -7}, {"RS256", -257}, {"EdDSA", -8}} {
		step(fmt.Sprintf("A device that makes only %s (%d)", each.name, each.algorithm))
		plug(nil)
		var made string
		check(page.Run(script+fmt.Sprintf(`oracleTrust(null, '%s', %d).then(() => 'made', e => e.name + ': ' + e.message)`, each.name, each.algorithm), &made))
		result(made)
		if made != "made" {
			continue
		}
		file()
		check(page.Run(script+`oracleSignIn('/api/auth/sign-in')`, nil))
		file()
	}
	for _, each := range []struct {
		name    string
		options map[string]any
	}{
		{"A device whose passkey is backed up", map[string]any{"defaultBackupEligibility": true, "defaultBackupState": true}},
		{"A device that doesn't check who holds it", map[string]any{"isUserVerified": false}},
		{"A security key without passkeys", map[string]any{"transport": "usb", "hasResidentKey": false}},
		{"A security key", map[string]any{"transport": "usb"}},
	} {
		step(each.name)
		plug(each.options)
		var made string
		check(page.Run(script+`oracleTrust(null, 'Other', null).then(() => 'made', e => e.name + ': ' + e.message)`, &made))
		result(made)
		if made == "made" {
			file()
			check(page.Run(script+`oracleSignIn('/api/auth/sign-in')`, nil))
			file()
		}
	}
	stopAll()
	check(os.WriteFile(os.Args[1], []byte(out.String()), 0o644))
	fmt.Println(len(out.String()), "bytes")
}

// script does what the page's own access.ts does, and can keep one algorithm.
const script = `
var from64 = s => Uint8Array.from(atob(s.replaceAll('-', '+').replaceAll('_', '/')), c => c.charCodeAt(0));
var to64 = b => btoa(String.fromCharCode(...new Uint8Array(b))).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
var post = async (path, body) => {
	const reply = await fetch(path, {method: 'POST', headers: {Accept: 'application/json', 'Content-Type': 'application/json'}, body: JSON.stringify(body)});
	const result = await reply.json();
	if (!reply.ok) throw new Error(path + ' ' + reply.status + ' ' + result.error);
	return result;
};
var oracleTrust = async (token, label, algorithm) => {
	token ??= new URL((await post('/api/devices/invitations', {})).link).hash.slice('#trust='.length);
	const {publicKey} = await post('/api/auth/trust/begin', {label, token});
	publicKey.challenge = from64(publicKey.challenge);
	publicKey.user.id = from64(publicKey.user.id);
	publicKey.excludeCredentials = (publicKey.excludeCredentials ?? []).map(c => ({...c, id: from64(c.id)}));
	if (algorithm !== null) publicKey.pubKeyCredParams = publicKey.pubKeyCredParams.filter(p => p.alg === algorithm);
	const made = await navigator.credentials.create({publicKey});
	const r = made.response, key = r.getPublicKey();
	return post('/api/auth/trust/finish', {
		id: made.id, rawId: to64(made.rawId), type: made.type,
		response: {attestationObject: to64(r.attestationObject), clientDataJSON: to64(r.clientDataJSON), transports: r.getTransports(), authenticatorData: to64(r.getAuthenticatorData()), ...(key ? {publicKey: to64(key)} : {}), publicKeyAlgorithm: r.getPublicKeyAlgorithm()},
		authenticatorAttachment: made.authenticatorAttachment ?? undefined, clientExtensionResults: made.getClientExtensionResults(),
	});
};
var oracleSignIn = async path => {
	const {publicKey} = await post(path + '/begin', {});
	publicKey.challenge = from64(publicKey.challenge);
	const got = await navigator.credentials.get({publicKey});
	const r = got.response;
	return post(path + '/finish', {
		id: got.id, rawId: to64(got.rawId), type: got.type,
		response: {authenticatorData: to64(r.authenticatorData), clientDataJSON: to64(r.clientDataJSON), signature: to64(r.signature), ...(r.userHandle ? {userHandle: to64(r.userHandle)} : {})},
		authenticatorAttachment: got.authenticatorAttachment ?? undefined, clientExtensionResults: got.getClientExtensionResults(),
	});
};
`

func makeCertificate() (*ecdsa.PrivateKey, *x509.Certificate) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	data, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	check(err)
	certificate, err := x509.ParseCertificate(data)
	check(err)
	return key, certificate
}

// relay is the HTTPS in front of Shepherdr, and writes down what passes about
// signing in.
func relay(key *ecdsa.PrivateKey, certificate *x509.Certificate) {
	target, err := url.Parse("http://127.0.0.1:" + serverPort)
	check(err)
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorLog = log.New(io.Discard, "", 0)
	// The list of devices is asked for by the page in its own time.
	keep := func(path string) bool {
		return strings.HasPrefix(path, "/api/auth/") || path == "/api/devices/invitations"
	}
	proxy.ModifyResponse = func(reply *http.Response) error {
		if !keep(reply.Request.URL.Path) {
			return nil
		}
		body, err := io.ReadAll(reply.Body)
		if err != nil {
			return err
		}
		reply.Body = io.NopCloser(bytes.NewReader(body))
		// The picture in an invitation is large and proves nothing here.
		shown := regexp.MustCompile(`data:image/png;base64,[^"]*`).ReplaceAllString(string(body), "<picture>")
		text := reply.Status + "\n"
		for _, cookie := range reply.Header.Values("Set-Cookie") {
			text += "Set-Cookie: " + cookie + "\n"
		}
		row("shepherdr", "reply", text+"\n"+shown)
		return nil
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:"+relayPort, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{certificate.Raw}, PrivateKey: key}}})
	check(err)
	server := &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if keep(request.URL.Path) {
			body, _ := io.ReadAll(request.Body)
			request.Body = io.NopCloser(bytes.NewReader(body))
			cookies := ""
			if value := request.Header.Get("Cookie"); value != "" {
				cookies = "Cookie: " + value + "\n"
			}
			row("browser", "request", request.Method+" "+request.URL.Path+"\n"+cookies+"\n"+string(body))
		}
		proxy.ServeHTTP(writer, request)
	})}
	go func() { _ = server.Serve(listener) }()
	stops = append(stops, func() { _ = server.Close() })
}
