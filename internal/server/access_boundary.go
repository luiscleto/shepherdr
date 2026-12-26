package server

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"

	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/shares"
)

type accessContextKey uint8

const (
	sessionContextKey accessContextKey = iota
	authorityCheckContextKey
	authorityCommitContextKey
)

type authorityCommit func(func() error) error

func (s *Server) ConfigureProtectedAccess(manager *access.Manager) {
	s.access = manager
	s.origin = manager.Origin()
	s.signInOff = false
}

// ConfigureSignInOff gives operator authority to browsers that open
// Shepherdr by loopback on listenPort (127.0.0.1, [::1] or localhost) or,
// when named is set, by that one private HTTPS origin. Every other Host is
// refused, so a DNS-rebinding page cannot reach Shepherdr under its own name.
func (s *Server) ConfigureSignInOff(listenPort string, named *access.Origin) {
	s.access = nil
	s.signInOff = true
	authority := func(host string) string {
		if listenPort == "80" {
			return host
		}
		return host + ":" + listenPort
	}
	s.signInOffOrigins = map[string]string{}
	for _, host := range []string{"127.0.0.1", "[::1]", "localhost"} {
		s.signInOffOrigins[authority(host)] = "http://" + authority(host)
	}
	if named != nil {
		s.signInOffOrigins[named.Authority] = named.Value
	}
}

func sessionFromRequest(request *http.Request) (access.SessionIdentity, bool) {
	session, ok := request.Context().Value(sessionContextKey).(access.SessionIdentity)
	return session, ok
}

func requestAuthorityValid(request *http.Request) bool {
	check, ok := request.Context().Value(authorityCheckContextKey).(func() bool)
	return !ok || check()
}

// withCommitAuthority runs operation while the request's sign-in holds and can't
// end. It holds the lock that all sign-ins share, so operation must not write to
// a browser (sendSignedIn).
func withCommitAuthority(request *http.Request, operation func() error) error {
	commit, ok := request.Context().Value(authorityCommitContextKey).(authorityCommit)
	if !ok {
		return operation()
	}
	return commit(operation)
}

// sendSignedIn writes to an open page while its sign-in holds. A browser can
// take its time, so the lock that all sign-ins share is held only for the
// check. A sign-in that ends breaks the page off (closeWhenDone), and its end is
// answered only once the page's handler has returned, so nothing is written
// after that.
func sendSignedIn(request *http.Request, write func() error) error {
	if err := withCommitAuthority(request, func() error { return nil }); err != nil {
		return err
	}
	return write()
}

// closeWhenDone closes a page's connection as soon as ctx ends, which also ends
// a write that the browser doesn't take. The caller defers the returned stop.
func closeWhenDone(ctx context.Context, connection *websocket.Conn) func() bool {
	return context.AfterFunc(ctx, func() { _ = connection.Close() })
}

func (s *Server) accessBoundary(next http.Handler) http.Handler {
	if s.access == nil {
		return s.signInOffBoundary(next)
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !s.origin.ValidateHost(request.Host) {
			writeAccessError(writer, http.StatusMisdirectedRequest, "This address cannot use Shepherdr.")
			return
		}
		classification := classifyProtectedRoute(request.URL.Path, request.Method)
		if classification == routeUnknown {
			if request.URL.Path == "/api" || strings.HasPrefix(request.URL.Path, "/api/") {
				writeAccessError(writer, http.StatusNotFound, "Not found.")
				return
			}
			next.ServeHTTP(writer, request)
			return
		}
		if isMutationMethod(request.Method) {
			if !s.origin.ValidateOriginHeader(request.Header.Values("Origin")) || !exactMutationContentType(request) {
				writeAccessError(writer, http.StatusForbidden, "This request cannot use Shepherdr.")
				return
			}
		}
		if classification == routeWebSocket && isWebSocketUpgrade(request) &&
			!s.origin.ValidateOriginHeader(request.Header.Values("Origin")) {
			writeAccessError(writer, http.StatusForbidden, "This request cannot use Shepherdr.")
			return
		}
		if classification == routePublic {
			next.ServeHTTP(writer, request)
			return
		}
		session, ok := s.access.AuthenticateToken(cookieValue(request, sessionCookieName))
		if !ok {
			// The refusal leaves the browser's cookie alone. A deletion can't name
			// the value it is for, so after a late request with an old cookie it
			// would take away a newer sign-in. A cookie Shepherdr doesn't know gives
			// no access. A browser drops one at the sign-in's own expiry, or, with
			// -session-lifetime none, when it drops cookies that have no expiry.
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
			return
		}
		contextWithSession := context.WithValue(request.Context(), sessionContextKey, session)
		contextWithSession = context.WithValue(contextWithSession, authorityCheckContextKey, func() bool {
			return s.access.Recheck(session)
		})
		contextWithSession = context.WithValue(contextWithSession, authorityCommitContextKey, authorityCommit(func(operation func() error) error {
			return s.access.WithSessionRead(session, func(string) error { return operation() })
		}))
		next.ServeHTTP(writer, request.WithContext(contextWithSession))
	})
}

// signInOffBoundary accepts only the exact Hosts ConfigureSignInOff allows,
// and requires each mutation and WebSocket upgrade to carry that Host's exact
// Origin. A server that was never configured refuses every request.
func (s *Server) signInOffBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		origin, ok := s.signInOffOrigins[request.Host]
		if !s.signInOff || !ok {
			writeAccessError(writer, http.StatusMisdirectedRequest, "This address cannot use Shepherdr.")
			return
		}
		if isMutationMethod(request.Method) || isWebSocketUpgrade(request) {
			values := request.Header.Values("Origin")
			if len(values) != 1 || values[0] != origin {
				writeAccessError(writer, http.StatusForbidden, "This request cannot use Shepherdr.")
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

type protectedRoute uint8

const (
	routeUnknown protectedRoute = iota
	routePublic
	routeProtected
	routeWebSocket
)

func classifyProtectedRoute(path, method string) protectedRoute {
	if method == http.MethodGet || method == http.MethodHead {
		switch path {
		case "/healthz":
			return routePublic
		case "/api/home", "/api/terminal":
			if method == http.MethodGet {
				return routeWebSocket
			}
			return routeUnknown
		case "/api/terminal/read", "/api/devices":
			return routeProtected
		}
		if rest, found := strings.CutPrefix(path, "/api/shared/"); found && shares.ValidID(strings.TrimSuffix(rest, sharedThumbnailSuffix)) {
			return routeProtected
		}
		if _, valid := ticketNumber(path); valid {
			return routeProtected
		}
		if path != "/api" && !strings.HasPrefix(path, "/api/") {
			return routePublic
		}
		return routeUnknown
	}
	if isMutationMethod(method) {
		switch path {
		case "/api/auth/sign-in/begin", "/api/auth/sign-in/finish", "/api/auth/trust/begin", "/api/auth/trust/finish":
			if method == http.MethodPost {
				return routePublic
			}
		case "/api/auth/reauthenticate/begin", "/api/auth/reauthenticate/finish", "/api/auth/sign-out",
			"/api/devices/invitations", "/api/devices/revoke", "/api/workspace-actions/prepare", "/api/workspace-actions",
			"/api/terminal-actions/prepare", "/api/terminal-actions",
			"/api/notifications/config", "/api/notifications/settings/read", "/api/notifications/settings", "/api/terminal/files",
			"/api/shared/delete",
			"/api/tickets/new", "/api/tickets/answer", "/api/tickets/assign", "/api/tickets/watchers/add", "/api/tickets/watchers/remove",
			"/api/tickets/comment", "/api/tickets/finish", "/api/tickets/drop", "/api/tickets/delete",
			"/api/tickets/move", "/api/tickets/projects/save", "/api/tickets/projects/delete",
			"/api/tickets/waking", "/api/tickets/edit",
			"/api/tickets/waits-on/add", "/api/tickets/waits-on/remove", "/api/tickets/assigning", "/api/tickets/move-tickets":
			if method == http.MethodPost || path == "/api/notifications/settings" && method == http.MethodDelete {
				return routeProtected
			}
		}
	}
	return routeUnknown
}

func isMutationMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

// exactMutationContentType is exact JSON, or for a file send exact
// application/octet-stream. Neither is a type a page on another site can
// send without asking first.
func exactMutationContentType(request *http.Request) bool {
	if request.URL.Path == "/api/terminal/files" {
		return exactFileSendContentType(request)
	}
	return exactJSONContentType(request)
}

func exactJSONContentType(request *http.Request) bool {
	values := request.Header.Values("Content-Type")
	if len(values) != 1 || values[0] != "application/json" {
		return false
	}
	mediaType, parameters, err := mime.ParseMediaType(values[0])
	return err == nil && mediaType == "application/json" && len(parameters) == 0
}

func isWebSocketUpgrade(request *http.Request) bool {
	return headerContainsToken(request.Header.Values("Connection"), "upgrade") && headerContainsToken(request.Header.Values("Upgrade"), "websocket")
}

func headerContainsToken(values []string, token string) bool {
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

func writeAccessError(writer http.ResponseWriter, status int, message string) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]string{"error": message})
}
