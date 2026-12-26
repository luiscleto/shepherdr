package server

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/gorilla/websocket"
	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/herdr"
)

func TestInvitationQRCodeIsAnIntrinsicSquarePNG(t *testing.T) {
	value, err := invitationQRDataURL("https://shepherdr.private/#trust=" + strings.Repeat("A", 43))
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(value, prefix) {
		t.Fatalf("QR data URL prefix = %q", value[:min(len(value), len(prefix))])
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, prefix))
	if err != nil {
		t.Fatal(err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != config.Height || config.Width < 200 {
		t.Fatalf("QR dimensions = %dx%d", config.Width, config.Height)
	}
}

func TestProtectedRouteInventoryIsDenyByDefault(t *testing.T) {
	for _, test := range []struct {
		method string
		path   string
		want   protectedRoute
	}{
		{http.MethodGet, "/healthz", routePublic},
		{http.MethodGet, "/", routePublic},
		{http.MethodHead, "/app.js", routePublic},
		{http.MethodGet, "/api/home", routeWebSocket},
		{http.MethodGet, "/api/terminal", routeWebSocket},
		{http.MethodGet, "/api/terminal-lab", routeUnknown},
		{http.MethodGet, "/api/terminal/read", routeProtected},
		{http.MethodGet, "/api/terminal-lab/read", routeUnknown},
		{http.MethodGet, "/api/devices", routeProtected},
		{http.MethodPost, "/api/auth/sign-in/begin", routePublic},
		{http.MethodPost, "/api/auth/sign-in/finish", routePublic},
		{http.MethodPost, "/api/auth/trust/begin", routePublic},
		{http.MethodPost, "/api/auth/trust/finish", routePublic},
		{http.MethodPost, "/api/auth/reauthenticate/begin", routeProtected},
		{http.MethodPost, "/api/auth/reauthenticate/finish", routeProtected},
		{http.MethodPost, "/api/auth/sign-out", routeProtected},
		{http.MethodPost, "/api/devices/invitations", routeProtected},
		{http.MethodPost, "/api/devices/revoke", routeProtected},
		{http.MethodPost, "/api/workspace-actions/prepare", routeProtected},
		{http.MethodPost, "/api/workspace-actions", routeProtected},
		{http.MethodPost, "/api/terminal-actions/prepare", routeProtected},
		{http.MethodPost, "/api/terminal-actions", routeProtected},
		{http.MethodPost, "/api/notifications/config", routeProtected},
		{http.MethodPost, "/api/notifications/settings/read", routeProtected},
		{http.MethodPost, "/api/notifications/settings", routeProtected},
		{http.MethodPost, "/api/terminal/files", routeProtected},
		{http.MethodDelete, "/api/notifications/settings", routeProtected},
		{http.MethodGet, "/api", routeUnknown},
		{http.MethodGet, "/api/unknown", routeUnknown},
		{http.MethodGet, "/api/auth/sign-out", routeUnknown},
		{http.MethodPut, "/api/devices/revoke", routeUnknown},
	} {
		if got := classifyProtectedRoute(test.path, test.method); got != test.want {
			t.Errorf("%s %s classified %d, want %d", test.method, test.path, got, test.want)
		}
	}
}

// Sign-in-off mode accepts only loopback on its listen port and the one named
// origin, so a DNS-rebinding page's own Host and Origin are refused.
func TestSignInOffBoundaryAcceptsOnlyLoopbackAndTheNamedOrigin(t *testing.T) {
	named, err := access.ParseCanonicalOrigin("https://shepherdr-host.example.ts.net")
	if err != nil {
		t.Fatal(err)
	}
	application := New(fstest.MapFS{"index.html": {Data: []byte("home")}}, nil, herdr.NewNotFollowedProjector(), nil)
	application.ConfigureSignInOff("9390", &named)
	handler := application.Handler()
	serve := func(method, host, origin string, upgrade bool) string {
		request := httptest.NewRequest(method, "http://"+host+"/healthz", nil)
		if method != http.MethodGet {
			request = httptest.NewRequest(method, "http://"+host+"/api/notifications/config", strings.NewReader("{}"))
			request.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		if upgrade {
			request.Header.Set("Connection", "Upgrade")
			request.Header.Set("Upgrade", "websocket")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		switch response.Code {
		case http.StatusMisdirectedRequest:
			return "host"
		case http.StatusForbidden:
			return "origin"
		default:
			return "passed"
		}
	}
	results := []string{}
	for _, test := range []struct {
		method, host, origin string
		upgrade              bool
	}{
		{http.MethodGet, "127.0.0.1:9390", "", false},
		{http.MethodGet, "[::1]:9390", "", false},
		{http.MethodGet, "localhost:9390", "", false},
		{http.MethodGet, "shepherdr-host.example.ts.net", "", false},
		{http.MethodGet, "127.0.0.1:9390", "http://127.0.0.1:9390", true},
		{http.MethodGet, "shepherdr-host.example.ts.net", "https://shepherdr-host.example.ts.net", true},
		{http.MethodPost, "localhost:9390", "http://localhost:9390", false},
		{http.MethodPost, "shepherdr-host.example.ts.net", "https://shepherdr-host.example.ts.net", false},
		// A rebinding page, other loopback names and ports, and other names.
		{http.MethodGet, "attacker.example:9390", "", false},
		{http.MethodGet, "attacker.example:9390", "http://attacker.example:9390", true},
		{http.MethodPost, "attacker.example:9390", "http://attacker.example:9390", false},
		{http.MethodGet, "127.0.0.1:9391", "", false},
		{http.MethodGet, "127.0.0.2:9390", "", false},
		{http.MethodGet, "LOCALHOST:9390", "", false},
		{http.MethodGet, "127.0.0.1", "", false},
		{http.MethodGet, "shepherdr-host.example.ts.net:443", "", false},
		{http.MethodGet, "other.example.ts.net", "", false},
		// Each mutation and upgrade needs its own Host's exact Origin.
		{http.MethodGet, "127.0.0.1:9390", "", true},
		{http.MethodGet, "127.0.0.1:9390", "http://attacker.example:9390", true},
		{http.MethodGet, "127.0.0.1:9390", "http://localhost:9390", true},
		{http.MethodPost, "127.0.0.1:9390", "", false},
		{http.MethodPost, "127.0.0.1:9390", "null", false},
		{http.MethodPost, "127.0.0.1:9390", "https://127.0.0.1:9390", false},
		{http.MethodPost, "shepherdr-host.example.ts.net", "http://shepherdr-host.example.ts.net", false},
		{http.MethodDelete, "127.0.0.1:9390", "http://evil.example", false},
	} {
		results = append(results, serve(test.method, test.host, test.origin, test.upgrade))
	}
	want := strings.Repeat("passed,", 8) + strings.Repeat("host,", 9) + strings.TrimSuffix(strings.Repeat("origin,", 8), ",")
	if got := strings.Join(results, ","); got != want {
		t.Fatalf("statuses = %s\nwant       %s", got, want)
	}

	unconfigured := New(fstest.MapFS{"index.html": {Data: []byte("home")}}, nil, herdr.NewNotFollowedProjector(), nil)
	response := httptest.NewRecorder()
	unconfigured.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8787/healthz", nil))
	if response.Code != http.StatusMisdirectedRequest {
		t.Fatalf("unconfigured server returned %d, want 421", response.Code)
	}
}

func TestProtectedBoundaryEnforcesExactHostOriginJSONAndSession(t *testing.T) {
	application, manager, store, token := newProtectedTestServer(t, nil)
	defer manager.Close()
	defer store.Close()
	handler := application.Handler()

	request := httptest.NewRequest(http.MethodGet, "https://other.private/healthz", nil)
	request.Header.Set("X-Forwarded-Host", "shepherdr.private")
	request.Header.Set("X-Forwarded-Proto", "https")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMisdirectedRequest {
		t.Fatalf("forwarded host bypass returned %d", response.Code)
	}

	for _, path := range []string{"/api", "/api/unknown"} {
		response = serveProtected(handler, http.MethodGet, path, "", "", false)
		if response.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", path, response.Code)
		}
	}
	response = serveProtected(handler, http.MethodGet, "/api/devices", "", "", false)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated Devices returned %d", response.Code)
	}
	response = serveProtected(handler, http.MethodGet, "/api/devices", "", token, false)
	if response.Code != http.StatusOK {
		t.Fatalf("authenticated Devices returned %d: %s", response.Code, response.Body.String())
	}
	response = serveProtected(handler, http.MethodPost, "/api/devices/invitations", "https://shepherdr.private", "", true)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("self-authorized invitation returned %d", response.Code)
	}
	response = serveProtected(handler, http.MethodGet, "/api/auth/sign-out", "", token, false)
	if response.Code != http.StatusNotFound {
		t.Fatalf("state-changing auth GET returned %d", response.Code)
	}

	for name, configure := range map[string]func(*http.Request){
		"absent origin": func(*http.Request) {},
		"null origin":   func(request *http.Request) { request.Header.Set("Origin", "null") },
		"other port":    func(request *http.Request) { request.Header.Set("Origin", "https://shepherdr.private:8443") },
		"duplicate origin": func(request *http.Request) {
			request.Header.Add("Origin", "https://shepherdr.private")
			request.Header.Add("Origin", "https://shepherdr.private")
		},
		"parameterized json": func(request *http.Request) {
			request.Header.Set("Origin", "https://shepherdr.private")
			request.Header.Set("Content-Type", "application/json; charset=utf-8")
		},
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "https://shepherdr.private/api/auth/sign-in/begin", strings.NewReader("{}"))
			request.Header.Set("Content-Type", "application/json")
			configure(request)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("response=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
	response = serveProtected(handler, http.MethodPost, "/api/auth/sign-in/begin", "https://shepherdr.private", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("exact public mutation returned %d: %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "https://shepherdr.private/api/auth/sign-in/begin", strings.NewReader(`{"padding":"`+strings.Repeat("x", maxAccessRequestBytes)+`"}`))
	request.Header.Set("Origin", "https://shepherdr.private")
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("oversized ceremony body returned %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "https://shepherdr.private/api/home", nil)
	request.Header.Set("Connection", "keep-alive, Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Origin", "https://other.private")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin WebSocket returned %d", response.Code)
	}
}

func TestProtectedTerminalReadInvalidationCancelsAndCollectsChildBeforeSuccess(t *testing.T) {
	source := newFakeTerminalStateSource(liveTerminalState("pane-block", "term-1", 1))
	bridge := testTerminalBridge(source)
	defer bridge.Close()
	application, manager, store, token := newProtectedTestServer(t, bridge)
	defer manager.Close()
	defer store.Close()
	request := httptest.NewRequest(http.MethodGet, "https://shepherdr.private/api/terminal/read?herdr=tui&pane=pane-block&terminal=term-1&lines=20&source=recent-unwrapped", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	response := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		application.Handler().ServeHTTP(response, request)
		close(finished)
	}()
	waitForTerminalChildren(t, bridge, 1)
	identity, ok := manager.AuthenticateToken(token)
	if !ok {
		t.Fatal("test session was not active")
	}
	runtimes, err := manager.SignOut(identity)
	if err != nil {
		t.Fatal(err)
	}
	access.WaitRuntimes(runtimes)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("protected Terminal read did not finish after invalidation")
	}
	waitForTerminalChildren(t, bridge, 0)
	if response.Code != http.StatusUnauthorized || strings.Contains(response.Body.String(), "replacement output must not escape") {
		t.Fatalf("invalidated read status=%d body=%q", response.Code, response.Body.String())
	}
}

func TestProtectedTerminalSocketsCloseAndCollectChildrenForEveryInvalidation(t *testing.T) {
	for _, name := range []string{"sign-out", "revoke", "reset", "expiry"} {
		t.Run(name, func(t *testing.T) {
			clock := &controlledAccessClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}
			source := newFakeTerminalStateSource(liveTerminalState("pane-1", "term-1", 1))
			bridge := testTerminalBridge(source)
			defer bridge.Close()
			testServer := newProtectedTestServerWithOptions(t, bridge, protectedTestServerOptions{
				credentialCount: 2, lifetime: "1d", clock: clock,
			})
			defer testServer.manager.Close()
			defer testServer.store.Close()
			httpServer := httptest.NewServer(testServer.application.Handler())
			defer httpServer.Close()
			connection := dialProtectedWebSocket(t, httpServer.URL, "/api/terminal?herdr=tui&pane=pane-1&terminal=term-1&mode=observe&cols=80&rows=24", testServer.tokens[0])
			defer connection.Close()
			_ = connection.SetReadDeadline(time.Now().Add(time.Second))
			if _, _, err := connection.ReadMessage(); err != nil {
				t.Fatalf("read initial Terminal frame: %v", err)
			}
			waitForTerminalChildren(t, bridge, 1)
			switch name {
			case "sign-out":
				signOutTestSession(t, testServer.manager, testServer.tokens[0])
			case "revoke":
				result, err := testServer.manager.RevokeLocal(testServer.trustIDs[0])
				if err != nil {
					t.Fatal(err)
				}
				access.WaitRuntimes(result.Runtimes)
			case "reset":
				runtimes, err := testServer.manager.Reset()
				if err != nil {
					t.Fatal(err)
				}
				access.WaitRuntimes(runtimes)
			case "expiry":
				clock.Advance(24 * time.Hour)
			}
			waitForTerminalChildren(t, bridge, 0)
			_ = connection.SetReadDeadline(time.Now().Add(time.Second))
			if _, _, err := connection.ReadMessage(); err == nil {
				t.Fatalf("Terminal socket remained open after %s", name)
			}
		})
	}
}

func TestProtectedHomeSaysWhichTerminalsCanOpen(t *testing.T) {
	for _, test := range []struct {
		name     string
		terminal *TerminalBridge
		wantTUI  bool
	}{
		{name: "herdr not on PATH", terminal: nil, wantTUI: false},
		{name: "Herdr TUI terminal bridge", terminal: &TerminalBridge{}, wantTUI: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			application, manager, store, token := newProtectedTestServer(t, test.terminal)
			defer manager.Close()
			defer store.Close()
			application.projector = herdr.NewProjector(nil)
			httpServer := httptest.NewServer(application.Handler())
			defer httpServer.Close()
			connection := dialProtectedWebSocket(t, httpServer.URL, "/api/home", token)
			defer connection.Close()
			_ = connection.SetReadDeadline(time.Now().Add(time.Second))
			var message struct {
				TUI  map[string]any `json:"tui"`
				Core map[string]any `json:"core"`
			}
			if err := connection.ReadJSON(&message); err != nil {
				t.Fatal(err)
			}
			if message.TUI["can_open_terminals"] != test.wantTUI || message.Core["can_open_terminals"] != false {
				t.Fatalf("can_open_terminals: tui = %v, core = %v; want %t and false", message.TUI["can_open_terminals"], message.Core["can_open_terminals"], test.wantTUI)
			}
		})
	}
}

func TestProtectedInvalidationClosesHomeAndTerminalSocketsAndCollectsChildren(t *testing.T) {
	t.Run("Home", func(t *testing.T) {
		application, manager, store, token := newProtectedTestServer(t, nil)
		defer manager.Close()
		defer store.Close()
		application.projector = herdr.NewProjector(nil)
		httpServer := httptest.NewServer(application.Handler())
		defer httpServer.Close()
		connection := dialProtectedWebSocket(t, httpServer.URL, "/api/home", token)
		defer connection.Close()
		_ = connection.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, err := connection.ReadMessage(); err != nil {
			t.Fatalf("read initial Home frame: %v", err)
		}
		signOutTestSession(t, manager, token)
		_ = connection.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, err := connection.ReadMessage(); err == nil {
			t.Fatal("Home socket remained open after sign-out")
		}
	})

	for _, mode := range []string{"observe", "takeover"} {
		t.Run("Terminal "+mode, func(t *testing.T) {
			source := newFakeTerminalStateSource(liveTerminalState("pane-1", "term-1", 1))
			bridge := testTerminalBridge(source)
			defer bridge.Close()
			application, manager, store, token := newProtectedTestServer(t, bridge)
			defer manager.Close()
			defer store.Close()
			httpServer := httptest.NewServer(application.Handler())
			defer httpServer.Close()
			path := "/api/terminal?herdr=tui&pane=pane-1&terminal=term-1&mode=" + mode + "&cols=80&rows=24"
			connection := dialProtectedWebSocket(t, httpServer.URL, path, token)
			defer connection.Close()
			_ = connection.SetReadDeadline(time.Now().Add(time.Second))
			if mode != "observe" {
				var controller struct {
					Type   string `json:"type"`
					Handle string `json:"handle"`
				}
				if err := connection.ReadJSON(&controller); err != nil || controller.Type != "terminal.controller" || len(controller.Handle) != 64 {
					t.Fatalf("initial controller metadata = %+v, error = %v", controller, err)
				}
			}
			var frame struct {
				Type string `json:"type"`
				Seq  int    `json:"seq"`
			}
			if err := connection.ReadJSON(&frame); err != nil {
				t.Fatalf("read initial Terminal frame: %v", err)
			}
			if frame.Type != "terminal.frame" || frame.Seq != 1 {
				t.Fatalf("initial frame = %+v", frame)
			}
			waitForTerminalChildren(t, bridge, 1)
			signOutTestSession(t, manager, token)
			waitForTerminalChildren(t, bridge, 0)
			bridge.mutex.Lock()
			handles := len(bridge.controllers)
			bridge.mutex.Unlock()
			if handles != 0 {
				t.Fatalf("controller handles after sign-out = %d", handles)
			}
			_ = connection.SetReadDeadline(time.Now().Add(time.Second))
			if _, _, err := connection.ReadMessage(); err == nil {
				t.Fatal("Terminal socket remained open after sign-out")
			}
		})
	}
}

// Tabs share one cookie, so a request that left with an old one may be answered
// after the browser signed in again. A deletion would take the newer sign-in.
func TestALateRequestLeavesTheBrowsersNewerSignIn(t *testing.T) {
	routes := map[string][2]string{
		"devices": {http.MethodGet, "/api/devices"}, "a shared file": {http.MethodGet, "/api/shared/0123456789abcdef0123456789abcdef"},
		"revoke": {http.MethodPost, "/api/devices/revoke"}, "sign-out": {http.MethodPost, "/api/auth/sign-out"}, "the page's socket": {http.MethodGet, "/api/home"},
	}
	for _, old := range []string{"unknown", "empty", "missing", "signed out or replaced", "revoked", "expired"} {
		t.Run(old, func(t *testing.T) {
			clock := &controlledAccessClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}
			server := newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 2, lifetime: "1d", clock: clock})
			defer server.store.Close()
			defer server.manager.Close()
			handler := server.application.Handler()
			token, newer := server.tokens[0], server.tokens[1]
			switch old {
			case "unknown":
				token = strings.Repeat("u", 43)
			case "empty":
				token = ""
			case "signed out or replaced":
				signOutTestSession(t, server.manager, token)
			case "revoked":
				if _, err := server.manager.RevokeLocal(server.trustIDs[0]); err != nil {
					t.Fatal(err)
				}
			case "expired":
				clock.Advance(24 * time.Hour)
			}
			for name, route := range routes {
				request := httptest.NewRequest(route[0], "https://shepherdr.private"+route[1], strings.NewReader("{}"))
				request.Header.Set("Origin", "https://shepherdr.private")
				if route[0] == http.MethodPost {
					request.Header.Set("Content-Type", "application/json")
				}
				if name == "the page's socket" {
					request.Header.Set("Connection", "Upgrade")
					request.Header.Set("Upgrade", "websocket")
				}
				if old != "missing" {
					request.Header.Set("Cookie", sessionCookieName+"="+token)
				}
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != http.StatusUnauthorized || response.Body.String() != "{\"error\":\"Sign in again.\"}\n" {
					t.Errorf("%s: %d %q", name, response.Code, response.Body.String())
				}
				if set := response.Header().Values("Set-Cookie"); len(set) != 0 {
					t.Errorf("%s set %q", name, set)
				}
			}
			if old != "expired" { // the newer one is as old here
				if response := serveProtected(handler, http.MethodGet, "/api/devices", "", newer, false); response.Code != http.StatusOK {
					t.Fatalf("the newer sign-in got %d", response.Code)
				}
			}
		})
	}
}

// Signing out and revoking one's own device delete the cookie, but not when
// that sign-in was replaced while the request was on its way.
func TestOnlyTheEndOfItsOwnSignInDeletesTheCookie(t *testing.T) {
	for _, test := range []struct {
		name, path, body string
		replaced         bool
		status           int
	}{
		{"sign-out", "/api/auth/sign-out", "{}", false, http.StatusOK},
		{"sign-out of a replaced sign-in", "/api/auth/sign-out", "{}", true, http.StatusUnauthorized},
		{"revoke this device", "/api/devices/revoke", "own", false, http.StatusOK},
		{"revoke this device from a replaced sign-in", "/api/devices/revoke", "own", true, http.StatusConflict},
		{"revoke another device", "/api/devices/revoke", "other", false, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 2})
			defer server.store.Close()
			defer server.manager.Close()
			body := test.body
			switch body {
			case "own":
				body = `{"trust_id":"` + server.trustIDs[0] + `"}`
			case "other":
				body = `{"trust_id":"` + server.trustIDs[1] + `"}`
			}
			// The body is read after Shepherdr took the cookie.
			arrives := readerFunc(func() {
				if test.replaced {
					signOutTestSession(t, server.manager, server.tokens[0])
				}
			})
			request := httptest.NewRequest(http.MethodPost, "https://shepherdr.private"+test.path, io.MultiReader(arrives, strings.NewReader(body)))
			request.Header.Set("Origin", "https://shepherdr.private")
			request.Header.Set("Content-Type", "application/json")
			request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: server.tokens[0]})
			response := httptest.NewRecorder()
			server.application.Handler().ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d %s", response.Code, response.Body)
			}
			deletes := !test.replaced && test.body != "other"
			cookies := response.Result().Cookies()
			if deletes && (len(cookies) != 1 || cookies[0].Name != sessionCookieName || cookies[0].Value != "" || cookies[0].MaxAge != -1) || !deletes && len(cookies) != 0 {
				t.Fatalf("cookies = %+v", cookies)
			}
			_, valid := server.manager.AuthenticateToken(server.tokens[0])
			if ended := deletes || test.replaced; valid == ended {
				t.Fatalf("the sign-in still valid = %t", valid)
			}
		})
	}
}

// What can't be saved doesn't happen: the sign-ins, their open pages and the
// browser's cookie stay, and the same request works once it can be saved.
func TestAnEndThatCannotBeSavedEndsNothing(t *testing.T) {
	for _, test := range []struct {
		name, path, body string
		status           int
		answer           string
		ends             [2]bool
		deletes          bool
	}{
		{"sign-out", "/api/auth/sign-out", "{}", http.StatusServiceUnavailable, "Could not sign out. Try again.", [2]bool{true, false}, true},
		{"revoke this device", "/api/devices/revoke", "own", http.StatusConflict, "This trusted sign-in could not be revoked.", [2]bool{true, false}, true},
		{"revoke another device", "/api/devices/revoke", "other", http.StatusConflict, "This trusted sign-in could not be revoked.", [2]bool{false, true}, false},
		{"reset", "", "", 0, "", [2]bool{true, true}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 2})
			defer server.store.Close()
			defer server.manager.Close()
			handler, folder := server.application.Handler(), filepath.Dir(server.path)
			body := test.body
			switch body {
			case "own":
				body = `{"trust_id":"` + server.trustIDs[0] + `"}`
			case "other":
				body = `{"trust_id":"` + server.trustIDs[1] + `"}`
			}
			var open [2]*access.SessionLease
			for index, token := range server.tokens {
				session, _ := server.manager.AuthenticateToken(token)
				lease, ok := server.manager.Bind(session)
				if !ok {
					t.Fatal("no open page")
				}
				open[index] = lease
				context.AfterFunc(lease.Context(), lease.Close)
			}
			// try says whether it worked, and checks which sign-ins it ended.
			try := func(ends [2]bool) (*httptest.ResponseRecorder, bool) {
				t.Helper()
				var response *httptest.ResponseRecorder
				worked := false
				if test.path == "" {
					runtimes, err := server.manager.Reset()
					access.WaitRuntimes(runtimes)
					worked = err == nil
				} else {
					request := httptest.NewRequest(http.MethodPost, "https://shepherdr.private"+test.path, strings.NewReader(body))
					request.Header.Set("Origin", "https://shepherdr.private")
					request.Header.Set("Content-Type", "application/json")
					request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: server.tokens[0]})
					response = httptest.NewRecorder()
					handler.ServeHTTP(response, request)
					worked = response.Code == http.StatusOK
				}
				for index, token := range server.tokens {
					_, valid := server.manager.AuthenticateToken(token)
					if closed := open[index].Context().Err() != nil; valid == ends[index] || closed != ends[index] {
						t.Errorf("sign-in %d: valid = %t, its open page closed = %t", index, valid, closed)
					}
				}
				return response, worked
			}
			before, err := os.ReadFile(server.path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
			if err := os.Chmod(folder, 0o500); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				response, worked := try([2]bool{})
				if worked {
					t.Fatal("it worked without being saved")
				}
				if response != nil && (response.Code != test.status || response.Body.String() != `{"error":"`+test.answer+"\"}\n" || len(response.Result().Cookies()) != 0) {
					t.Fatalf("answer = %d %s, cookies = %+v", response.Code, response.Body, response.Result().Cookies())
				}
			}
			if after, err := os.ReadFile(server.path); err != nil || !bytes.Equal(before, after) {
				t.Fatalf("the saved sign-ins changed: %v", err)
			}
			if err := os.Chmod(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			response, worked := try(test.ends)
			if !worked {
				t.Fatal("it still fails")
			}
			if response != nil {
				if cookies := response.Result().Cookies(); test.deletes != (len(cookies) == 1 && cookies[0].Name == sessionCookieName && cookies[0].MaxAge == -1) {
					t.Fatalf("cookies = %+v", cookies)
				}
			}
		})
	}
}

// A passkey check that can't be saved leaves the sign-in, its open pages and the
// browser's cookie as they were, however often it is tried.
func TestAPasskeyCheckThatCannotBeSavedChangesNothing(t *testing.T) {
	passkey, other := newServerTestPasskey(t), newServerTestPasskey(t)
	clock := &controlledAccessClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}
	server := newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 2, clock: clock, publicKey: passkey.publicKey(t)})
	defer server.store.Close()
	defer server.manager.Close()
	handler, folder, token := server.application.Handler(), filepath.Dir(server.path), server.tokens[0]
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	writable := func(mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(folder, mode); err != nil {
			t.Fatal(err)
		}
	}
	post := func(path string, body io.Reader, more ...*http.Cookie) *httptest.ResponseRecorder {
		return postAs(handler, token, path, body, more...)
	}
	revoke := func() int {
		return post("/api/devices/revoke", strings.NewReader(`{"trust_id":"`+server.trustIDs[1]+`"}`)).Code
	}
	// check returns the answer and the sign-in cookie that it sets or deletes.
	check := func(with serverTestPasskey, meanwhile func()) (string, *http.Cookie) {
		t.Helper()
		begin := post("/api/auth/reauthenticate/begin", strings.NewReader("{}"))
		if begin.Code != http.StatusOK {
			t.Fatalf("begin = %d %s", begin.Code, begin.Body)
		}
		finish := post("/api/auth/reauthenticate/finish", io.MultiReader(readerFunc(meanwhile), strings.NewReader(with.answer(t, begin.Body.Bytes()))), begin.Result().Cookies()...)
		for _, cookie := range finish.Result().Cookies() {
			if cookie.Name == sessionCookieName {
				return finish.Body.String(), cookie
			}
		}
		return http.StatusText(finish.Code) + " " + finish.Body.String(), nil
	}
	nothing := func() {}
	const unauthorized = "Unauthorized {\"error\":\"Sign in again.\"}\n"

	session, _ := server.manager.AuthenticateToken(token)
	lease, ok := server.manager.Bind(session)
	if !ok {
		t.Fatal("no open page")
	}
	context.AfterFunc(lease.Context(), lease.Close)
	clock.Advance(access.FreshLifetime + time.Second)
	if status := revoke(); status != http.StatusPreconditionRequired {
		t.Fatalf("revoke asked for no passkey: %d", status)
	}
	before, err := os.ReadFile(server.path)
	if err != nil {
		t.Fatal(err)
	}
	writable(0o500)
	for try := range 7 { // more than the failed checks that are allowed
		answer, cookie := check(passkey, nothing)
		if answer != "Service Unavailable {\"error\":\"Could not save the passkey check. Try again.\"}\n" || cookie != nil {
			t.Fatalf("try %d: %q, cookie = %+v", try, answer, cookie)
		}
	}
	if answer, cookie := check(other, nothing); answer != failedPasskeyCheck || cookie != nil {
		t.Fatalf("a wrong passkey: %q, cookie = %+v", answer, cookie)
	}
	if _, valid := server.manager.AuthenticateToken(token); !valid || lease.Context().Err() != nil {
		t.Fatalf("the sign-in still valid = %t, its open page: %v", valid, lease.Context().Err())
	}
	if after, err := os.ReadFile(server.path); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the saved sign-ins changed: %v", err)
	}

	writable(0o700)
	answer, renewed := check(passkey, nothing)
	if renewed == nil || renewed.Value == "" || renewed.Value == token {
		t.Fatalf("it still fails: %q, cookie = %+v", answer, renewed)
	}
	if _, valid := server.manager.AuthenticateToken(token); valid || lease.Context().Err() == nil {
		t.Fatal("the old sign-in goes on beside the renewed one")
	}
	token = renewed.Value
	if status := revoke(); status != http.StatusOK {
		t.Fatalf("revoke = %d", status)
	}
	if answer, cookie := check(passkey, func() {
		signOutTestSession(t, server.manager, token)
		writable(0o500)
	}); answer != unauthorized || cookie != nil {
		t.Fatalf("a sign-in that ended meanwhile: %q, cookie = %+v", answer, cookie)
	}
}

const failedPasskeyCheck = "Conflict {\"error\":\"The passkey check failed. Try again.\"}\n"

// A passkey check that fails, for whatever reason, gives nothing and takes
// nothing: only a sign-in that has ended is told to sign in again.
func TestAFailedPasskeyCheckLeavesThePersonSignedIn(t *testing.T) {
	type attempt struct {
		clock   *controlledAccessClock
		server  protectedTestServer
		passkey serverTestPasskey
		begin   func() *httptest.ResponseRecorder
	}
	nothing := func(*testing.T, *attempt) {}
	for _, test := range []struct {
		name string
		// before changes something first, and meanwhile between begin and finish.
		before, meanwhile func(*testing.T, *attempt)
		ended, notAgain   bool
	}{
		{name: "a passkey that isn't trusted", before: func(t *testing.T, a *attempt) { a.passkey = newServerTestPasskey(t) }, meanwhile: nothing},
		{name: "a passkey that was revoked", before: func(t *testing.T, a *attempt) {
			if _, err := a.server.manager.RevokeLocal(a.server.trustIDs[0]); err != nil {
				t.Fatal(err)
			}
		}, meanwhile: nothing, notAgain: true},
		{name: "another check started meanwhile", before: nothing, meanwhile: func(_ *testing.T, a *attempt) { a.begin() }},
		{name: "longer than five minutes", before: nothing, meanwhile: func(_ *testing.T, a *attempt) { a.clock.Advance(access.ReservationLifetime) }},
		{name: "the sign-in ended meanwhile", before: nothing, meanwhile: func(t *testing.T, a *attempt) {
			signOutTestSession(t, a.server.manager, a.server.tokens[1])
		}, ended: true},
		{name: "the sign-in expired meanwhile", before: nothing, meanwhile: func(_ *testing.T, a *attempt) { a.clock.Advance(24 * time.Hour) }, ended: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			trusted := newServerTestPasskey(t)
			a := &attempt{clock: &controlledAccessClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}, passkey: trusted}
			a.server = newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 3, clock: a.clock, lifetime: "1d", publicKey: trusted.publicKey(t)})
			defer a.server.store.Close()
			defer a.server.manager.Close()
			handler, token := a.server.application.Handler(), a.server.tokens[1]
			a.begin = func() *httptest.ResponseRecorder {
				return postAs(handler, token, "/api/auth/reauthenticate/begin", strings.NewReader("{}"))
			}
			finish := func(meanwhile func()) *httptest.ResponseRecorder {
				t.Helper()
				begin := a.begin()
				if begin.Code != http.StatusOK {
					t.Fatalf("begin = %d %s", begin.Code, begin.Body)
				}
				return postAs(handler, token, "/api/auth/reauthenticate/finish",
					io.MultiReader(readerFunc(meanwhile), strings.NewReader(a.passkey.answer(t, begin.Body.Bytes()))), begin.Result().Cookies()...)
			}
			session, _ := a.server.manager.AuthenticateToken(token)
			lease, ok := a.server.manager.Bind(session)
			if !ok {
				t.Fatal("no open page")
			}
			context.AfterFunc(lease.Context(), lease.Close)
			a.clock.Advance(access.FreshLifetime + time.Second)
			test.before(t, a)
			saved, err := os.ReadFile(a.server.path)
			if err != nil {
				t.Fatal(err)
			}

			response := finish(func() { test.meanwhile(t, a) })
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == sessionCookieName {
					t.Fatalf("cookie = %+v", cookie)
				}
			}
			answer := http.StatusText(response.Code) + " " + response.Body.String()
			if test.ended {
				if answer != "Unauthorized {\"error\":\"Sign in again.\"}\n" {
					t.Fatalf("answer = %q", answer)
				}
				return
			}
			if answer != failedPasskeyCheck {
				t.Fatalf("answer = %q", answer)
			}
			if after, err := os.ReadFile(a.server.path); err != nil || !bytes.Equal(saved, after) || !lease.Valid() {
				t.Fatalf("the sign-in changed: %v, still valid = %t", err, lease.Valid())
			}
			for path, body := range map[string]string{"/api/devices/revoke": `{"trust_id":"` + a.server.trustIDs[2] + `"}`, "/api/devices/invitations": "{}"} {
				if response := postAs(handler, token, path, strings.NewReader(body)); response.Code != http.StatusPreconditionRequired {
					t.Fatalf("%s after a failed check = %d %s", path, response.Code, response.Body)
				}
			}
			if test.notAgain {
				return
			}
			a.passkey = trusted
			if response := finish(func() {}); response.Code != http.StatusOK {
				t.Fatalf("trying again = %d %s", response.Code, response.Body)
			}
		})
	}
}

// Five failed tries are the limit until their five minutes are over, also for
// the right passkey, and the person stays signed in meanwhile.
func TestFailedPasskeyChecksStayLimited(t *testing.T) {
	trusted, other := newServerTestPasskey(t), newServerTestPasskey(t)
	clock := &controlledAccessClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}
	server := newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 2, clock: clock, publicKey: trusted.publicKey(t)})
	defer server.store.Close()
	defer server.manager.Close()
	handler, token := server.application.Handler(), server.tokens[0]
	begin := func() *httptest.ResponseRecorder {
		return postAs(handler, token, "/api/auth/reauthenticate/begin", strings.NewReader("{}"))
	}
	finish := func(with serverTestPasskey) string {
		t.Helper()
		begun := begin()
		if begun.Code != http.StatusOK {
			t.Fatalf("begin = %d %s", begun.Code, begun.Body)
		}
		response := postAs(handler, token, "/api/auth/reauthenticate/finish", strings.NewReader(with.answer(t, begun.Body.Bytes())), begun.Result().Cookies()...)
		return http.StatusText(response.Code) + " " + response.Body.String()
	}
	for try := range 5 {
		if answer := finish(other); answer != failedPasskeyCheck {
			t.Fatalf("try %d: %q", try, answer)
		}
	}
	clock.Advance(access.ReservationLifetime - time.Second)
	if response := begin(); http.StatusText(response.Code)+" "+response.Body.String() != failedPasskeyCheck || len(response.Result().Cookies()) != 0 {
		t.Fatalf("after five tries = %d %s", response.Code, response.Body)
	}
	if _, valid := server.manager.AuthenticateToken(token); !valid {
		t.Fatal("the sign-in ended")
	}
	clock.Advance(time.Second)
	if answer := finish(trusted); answer != "OK {\"verified\":true}\n" {
		t.Fatalf("five minutes later: %q", answer)
	}
}

// postAs is what a page sends that is signed in with token.
func postAs(handler http.Handler, token, path string, body io.Reader, more ...*http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "https://shepherdr.private"+path, body)
	request.Header.Set("Origin", "https://shepherdr.private")
	request.Header.Set("Content-Type", "application/json")
	for _, cookie := range append(more, &http.Cookie{Name: sessionCookieName, Value: token}) {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// serverTestPasskey answers a passkey check for the first test credential.
type serverTestPasskey struct{ key *ecdsa.PrivateKey }

func newServerTestPasskey(t *testing.T) serverTestPasskey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return serverTestPasskey{key}
}

// publicKey is the ES256 key as passkeys store it, in COSE's form.
func (p serverTestPasskey) publicKey(t *testing.T) []byte {
	t.Helper()
	point, err := p.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	encoded := append([]byte{0xa5, 1, 2, 3, 0x26, 0x20, 1, 0x21, 0x58, 32}, point[1:33]...)
	return append(append(encoded, 0x22, 0x58, 32), point[33:]...)
}

func (p serverTestPasskey) answer(t *testing.T, begin []byte) string {
	t.Helper()
	var options struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(begin, &options); err != nil {
		t.Fatal(err)
	}
	clientData := []byte(`{"type":"webauthn.get","challenge":"` + options.PublicKey.Challenge + `","origin":"https://shepherdr.private","crossOrigin":false}`)
	relyingParty, clientDataHash := sha256.Sum256([]byte("shepherdr.private")), sha256.Sum256(clientData)
	const presentAndVerified = 0x05
	data := append(relyingParty[:], presentAndVerified, 0, 0, 0, 0)
	digest := sha256.Sum256(append(bytes.Clone(data), clientDataHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, p.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return `{"id":"AQ","rawId":"AQ","type":"public-key","response":{"clientDataJSON":"` + encode(clientData) + `","authenticatorData":"` + encode(data) +
		`","signature":"` + encode(signature) + `","userHandle":"` + encode(bytes.Repeat([]byte{5}, 64)) + `"}}`
}

// readerFunc is an empty reader that calls the function when it is read.
type readerFunc func()

func (f readerFunc) Read([]byte) (int, error) {
	f()
	return 0, io.EOF
}

func TestAccessCookiesAreHostOnlyStrictAndUseIssuanceLifetime(t *testing.T) {
	created := time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)
	expires := created.Add(365 * 24 * time.Hour)
	finite := httptest.NewRecorder()
	setSessionCookie(finite, access.SessionIssue{Token: "finite", CreatedAt: created, ExpiresAt: &expires, Lifetime: "365d"})
	cookies := finite.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookieName || cookies[0].Domain != "" || cookies[0].Path != "/" ||
		!cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].MaxAge != 365*24*60*60 || !cookies[0].Expires.Equal(expires) {
		t.Fatalf("finite session cookie = %+v", cookies)
	}
	browser := httptest.NewRecorder()
	setSessionCookie(browser, access.SessionIssue{Token: "browser", CreatedAt: created, Lifetime: "none"})
	cookies = browser.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge != 0 || !cookies[0].Expires.IsZero() {
		t.Fatalf("browser session cookie = %+v", cookies)
	}
}

func TestCeremonyFinishCookieSurvivesRetryAndClearsOnTerminalOrSuccess(t *testing.T) {
	application, manager, store, _ := newProtectedTestServer(t, nil)
	defer manager.Close()
	defer store.Close()
	handler := application.Handler()
	var ceremonyCookie *http.Cookie
	var deadline time.Time
	for attempt := 1; attempt <= 5; attempt++ {
		begin := httptest.NewRequest(http.MethodPost, "https://shepherdr.private/api/auth/sign-in/begin", strings.NewReader("{}"))
		begin.Header.Set("Origin", "https://shepherdr.private")
		begin.Header.Set("Content-Type", "application/json")
		if ceremonyCookie != nil {
			begin.AddCookie(ceremonyCookie)
		}
		beginResponse := httptest.NewRecorder()
		handler.ServeHTTP(beginResponse, begin)
		if beginResponse.Code != http.StatusOK {
			t.Fatalf("begin attempt %d returned %d: %s", attempt, beginResponse.Code, beginResponse.Body.String())
		}
		cookies := beginResponse.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Name != signInCeremonyCookie {
			t.Fatalf("begin attempt %d cookies=%+v", attempt, cookies)
		}
		ceremonyCookie = cookies[0]
		if attempt == 1 {
			deadline = ceremonyCookie.Expires
		} else if !ceremonyCookie.Expires.Equal(deadline) {
			t.Fatalf("begin attempt %d extended cookie deadline to %v, want %v", attempt, ceremonyCookie.Expires, deadline)
		}

		finish := httptest.NewRequest(http.MethodPost, "https://shepherdr.private/api/auth/sign-in/finish", strings.NewReader("{}"))
		finish.Header.Set("Origin", "https://shepherdr.private")
		finish.Header.Set("Content-Type", "application/json")
		finish.AddCookie(ceremonyCookie)
		finishResponse := httptest.NewRecorder()
		handler.ServeHTTP(finishResponse, finish)
		if finishResponse.Code != http.StatusUnauthorized {
			t.Fatalf("finish attempt %d returned %d", attempt, finishResponse.Code)
		}
		finishCookies := finishResponse.Result().Cookies()
		if attempt < 5 && len(finishCookies) != 0 {
			t.Fatalf("ordinary failure %d changed ceremony cookie: %+v", attempt, finishCookies)
		}
		if attempt == 5 && (len(finishCookies) != 1 || finishCookies[0].Name != signInCeremonyCookie || finishCookies[0].MaxAge != -1) {
			t.Fatalf("terminal failure did not clear ceremony cookie: %+v", finishCookies)
		}
	}

	success := httptest.NewRecorder()
	finishCeremonyCookie(success, trustCeremonyCookie, nil)
	cookies := success.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != trustCeremonyCookie || cookies[0].MaxAge != -1 {
		t.Fatalf("successful ceremony did not clear its cookie: %+v", cookies)
	}
}

func serveProtected(handler http.Handler, method, path, origin, token string, jsonBody bool) *httptest.ResponseRecorder {
	var body *strings.Reader
	if jsonBody {
		body = strings.NewReader("{}")
	} else {
		body = strings.NewReader("")
	}
	request := httptest.NewRequest(method, "https://shepherdr.private"+path, body)
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if jsonBody {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

type protectedTestServerOptions struct {
	clock           access.Clock
	credentialCount int
	lifetime        string
	publicKey       []byte
}

type protectedTestServer struct {
	application *Server
	manager     *access.Manager
	store       *access.Store
	tokens      []string
	trustIDs    []string
	path        string
}

type controlledAccessClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (c *controlledAccessClock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now
}

func (c *controlledAccessClock) Advance(duration time.Duration) {
	c.mutex.Lock()
	c.now = c.now.Add(duration)
	c.mutex.Unlock()
}

func newProtectedTestServer(t *testing.T, bridge *TerminalBridge) (*Server, *access.Manager, *access.Store, string) {
	t.Helper()
	server := newProtectedTestServerWithOptions(t, bridge, protectedTestServerOptions{credentialCount: 1})
	return server.application, server.manager, server.store, server.tokens[0]
}

func newProtectedTestServerWithOptions(t *testing.T, bridge *TerminalBridge, options protectedTestServerOptions) protectedTestServer {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "access.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if options.credentialCount == 0 {
		options.credentialCount = 1
	}
	if options.lifetime == "" {
		options.lifetime = "30d"
	}
	now := time.Now().UTC()
	if options.clock != nil {
		now = options.clock.Now()
	}
	lifetime, err := access.ParseSessionLifetime(options.lifetime)
	if err != nil {
		t.Fatal(err)
	}
	state := access.State{
		Version: 1, PublicOrigin: "https://shepherdr.private", RPID: "shepherdr.private", SessionLifetime: options.lifetime,
		UserHandle:  base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{5}, 64)),
		Credentials: []access.CredentialRecord{}, Sessions: []access.SessionRecord{},
		Invitations: []access.InvitationRecord{},
	}
	tokens := make([]string, 0, options.credentialCount)
	trustIDs := make([]string, 0, options.credentialCount)
	for index := 0; index < options.credentialCount; index++ {
		trustID := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(3 + index)}, 16))
		token := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(20 + index)}, 32))
		digest := sha256.Sum256([]byte(token))
		state.Credentials = append(state.Credentials, access.CredentialRecord{
			TrustID: trustID, Label: "Device <script>", CreatedAt: now, LastUsedAt: now, BackupObservedAt: now,
			Credential: webauthn.Credential{ID: []byte{byte(1 + index*2)}, PublicKey: []byte{byte(2 + index*2)}},
		})
		if index == 0 && options.publicKey != nil {
			state.Credentials[0].Credential.PublicKey = options.publicKey
		}
		session := access.SessionRecord{
			Digest: base64.RawURLEncoding.EncodeToString(digest[:]), TrustID: trustID, CreatedAt: now, Lifetime: options.lifetime,
			FreshTrustID: trustID, FreshAt: now,
		}
		if !lifetime.None {
			expires := now.Add(lifetime.Duration())
			session.ExpiresAt = &expires
		}
		state.Sessions = append(state.Sessions, session)
		tokens = append(tokens, token)
		trustIDs = append(trustIDs, trustID)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := access.OpenProtected(access.OpenOptions{Path: path, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := access.NewManager(opened.Store, options.clock)
	if err != nil {
		opened.Store.Close()
		t.Fatal(err)
	}
	application := New(fstest.MapFS{"index.html": {Data: []byte("home")}}, nil, herdr.NewNotFollowedProjector(), bridge)
	application.ConfigureProtectedAccess(manager)
	return protectedTestServer{application: application, manager: manager, store: opened.Store, tokens: tokens, trustIDs: trustIDs, path: path}
}

func dialProtectedWebSocket(t *testing.T, serverURL, path, token string) *websocket.Conn {
	t.Helper()
	local, err := url.Parse(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	dialer := websocket.Dialer{NetDialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, local.Host)
	}}
	header := http.Header{}
	header.Set("Origin", "https://shepherdr.private")
	header.Set("Cookie", sessionCookieName+"="+token)
	connection, response, err := dialer.Dial("ws://shepherdr.private"+path, header)
	if err != nil {
		status := 0
		if response != nil {
			status = response.StatusCode
		}
		t.Fatalf("dial protected WebSocket: %v (status %d)", err, status)
	}
	return connection
}

func signOutTestSession(t *testing.T, manager *access.Manager, token string) {
	t.Helper()
	identity, ok := manager.AuthenticateToken(token)
	if !ok {
		t.Fatal("test session was not active")
	}
	runtimes, err := manager.SignOut(identity)
	if err != nil {
		t.Fatal(err)
	}
	access.WaitRuntimes(runtimes)
}

// Sign-in-off test servers listen on port 80, so test requests to
// http://localhost pass the loopback Host allowlist; signInOffRequest also
// gives a request that Host's exact Origin.
const testSignInOffHost = "localhost"

func configureTestSignInOff(application *Server) {
	application.ConfigureSignInOff("80", nil)
}

func signInOffRequest(method, path string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, "http://"+testSignInOffHost+path, body)
	request.Header.Set("Origin", "http://"+testSignInOffHost)
	return request
}

func signInOffHandler(application *Server) http.Handler {
	configureTestSignInOff(application)
	return application.Handler()
}

// signInOffServer serves application in sign-in-off mode on a loopback test
// listener; dial it with signInOffDial, which sends the listener's Origin.
func signInOffServer(t *testing.T, application *Server) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	application.ConfigureSignInOff(port, nil)
	server.Config.Handler = application.Handler()
	server.Start()
	t.Cleanup(server.Close)
	return server
}

func signInOffDial(t *testing.T, serverURL, path string) *websocket.Conn {
	t.Helper()
	connection, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(serverURL, "http")+path, http.Header{"Origin": {serverURL}})
	if err != nil {
		t.Fatal(err)
	}
	return connection
}
