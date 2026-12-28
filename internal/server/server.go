package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/notifications"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

const homeHeartbeatInterval = 2 * time.Second

type Server struct {
	access           *access.Manager
	assets           fs.FS
	epoch            string
	projector        *herdr.Projector
	coreProjector    *herdr.Projector
	workspaceActions *workspaceActionCoordinator
	coreActions      *coreActionCoordinator
	terminal         *TerminalBridge
	coreTerminal     *CoreTerminalBridge
	fileUploads      *uploads.Manager
	coreFileUploads  *uploads.Manager
	fileUploadLimit  uploads.Limit
	fileUploadState  TerminalStateSource
	notifications    *notifications.Manager
	shares           *shares.Store
	tickets          *tickets.Store
	agentTerminals   AgentTerminals
	ticketTyper      TicketTyper
	origin           access.Origin
	requestBodyTime  time.Duration
	uploadMinRate    int64
	signInOff        bool
	signInOffOrigins map[string]string
	upgrader         websocket.Upgrader
}

func (s *Server) SetNotifications(manager *notifications.Manager) {
	s.notifications = manager
}

// SetCoreTerminal opens Herdr Core terminals through bridge.
func (s *Server) SetCoreTerminal(bridge *CoreTerminalBridge) {
	s.coreTerminal = bridge
}

// SetCoreActions offers Herdr Core's actions through client. homeFolder is the
// "~" Home shows, and Home on core refreshes after each action.
func (s *Server) SetCoreActions(client coreActionClient, homeFolder string) {
	var refresh homeRefresher
	if s.coreProjector != nil {
		refresh = s.coreProjector
	}
	s.coreActions = newCoreActionCoordinator(client, homeFolder, refresh)
	if s.coreProjector != nil {
		s.coreActions.published = s.coreProjector
	}
}

// SetCoreAppActions adds the actions the Herdr app window does through app.
// Call it after SetCoreActions.
func (s *Server) SetCoreAppActions(app appActionClient) {
	s.coreActions.app = app
}

// New serves Home from both Herdrs. projector follows the Herdr TUI, whose
// terminals use terminal and whose actions use actionClients; coreProjector
// follows herdr-core, or is herdr.NewNotFollowedProjector when herdr-core is
// not followed. Herdr Core terminals use SetCoreTerminal.
func New(assets fs.FS, projector, coreProjector *herdr.Projector, terminal *TerminalBridge, actionClients ...*herdr.Client) *Server {
	server := &Server{
		assets:          assets,
		epoch:           newServerEpoch(),
		projector:       projector,
		coreProjector:   coreProjector,
		requestBodyTime: DefaultRequestBodyTime,
		uploadMinRate:   DefaultUploadMinRate,
		terminal:        terminal,
		upgrader: websocket.Upgrader{
			HandshakeTimeout: 5 * time.Second,
		},
	}
	if len(actionClients) > 0 && actionClients[0] != nil {
		var refresh homeRefresher
		if projector != nil {
			refresh = projector
		}
		server.workspaceActions = newWorkspaceActionCoordinator(actionClients[0], refresh)
	}
	return server
}

func newServerEpoch() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("create server epoch: %v", err))
	}
	return hex.EncodeToString(value[:])
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	if s.access != nil {
		s.registerAccessRoutes(mux)
	}
	mux.HandleFunc("GET /api/home", s.homeSocket)
	if s.workspaceActions != nil || s.coreActions != nil {
		mux.HandleFunc("POST /api/workspace-actions/prepare", s.sideAction(actionSide.prepare))
		mux.HandleFunc("POST /api/workspace-actions", s.sideAction(actionSide.run))
		mux.HandleFunc("POST /api/terminal-actions/prepare", s.sideAction(actionSide.prepareTerminal))
		mux.HandleFunc("POST /api/terminal-actions", s.sideAction(actionSide.runTerminal))
	}
	if s.terminal != nil || s.coreTerminal != nil {
		mux.HandleFunc("GET /api/terminal", s.terminalSocket)
		mux.HandleFunc("GET /api/terminal/read", s.terminalRead)
		if s.terminal != nil && s.fileUploads != nil || s.coreTerminal != nil && s.coreFileUploads != nil {
			mux.HandleFunc("POST /api/terminal/files", s.terminalFileSend)
		}
	}
	if s.shares != nil {
		mux.HandleFunc("GET /api/shared/{id}", s.sharedFileResponse)
		mux.HandleFunc("GET /api/shared/{id}"+sharedThumbnailSuffix, s.sharedThumbnailResponse)
		mux.HandleFunc("POST /api/shared/delete", s.sharedDelete)
	}
	if s.tickets != nil {
		mux.HandleFunc("GET "+ticketsPath, s.ticketShow)
		for name := range ticketRoutes {
			mux.HandleFunc("POST "+ticketsPath+name, s.ticketChange(name))
		}
		for name := range projectRoutes {
			mux.HandleFunc("POST "+ticketsPath+name, s.projectChange(name))
		}
		mux.HandleFunc("POST "+ticketEditPath, s.ticketEdit())
		mux.HandleFunc("POST "+ticketMovePath, s.ticketMove())
		mux.HandleFunc("POST "+wakingPath, s.settingChange(tickets.Person.SetWaking))
		mux.HandleFunc("POST "+assigningPath, s.settingChange(tickets.Person.SetAssigning))
	}
	if s.notifications != nil {
		mux.HandleFunc("POST /api/notifications/config", s.notificationConfig)
		mux.HandleFunc("POST /api/notifications/settings/read", s.notificationSettingsRead)
		mux.HandleFunc("POST /api/notifications/settings", s.notificationSettingsSave)
		mux.HandleFunc("DELETE /api/notifications/settings", s.notificationSettingsRemove)
	}
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /", s.asset)
	return limitBodyTime(securityHeaders(s.accessBoundary(mux)), s.requestBodyTime)
}

// actionSide is one Herdr's actions. Each Herdr runs one action at a time,
// and neither waits for the other.
type actionSide interface {
	prepare(http.ResponseWriter, *http.Request, map[string]json.RawMessage)
	run(http.ResponseWriter, *http.Request, map[string]json.RawMessage)
	prepareTerminal(http.ResponseWriter, *http.Request, map[string]json.RawMessage)
	runTerminal(http.ResponseWriter, *http.Request, map[string]json.RawMessage)
}

// sideAction sends an action request to the Herdr its required herdr field
// names, "tui" or "core". A Herdr without actions refuses it.
func (s *Server) sideAction(handle func(actionSide, http.ResponseWriter, *http.Request, map[string]json.RawMessage)) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		fields, ok := readActionObject(writer, request)
		if !ok {
			return
		}
		name, named := decodeString(fields["herdr"])
		delete(fields, "herdr")
		var side actionSide
		switch {
		case named && name == string(herdr.BackendTUI) && s.workspaceActions != nil:
			side = s.workspaceActions
		case named && name == string(herdr.BackendCore) && s.coreActions != nil:
			side = s.coreActions
		default:
			writeRefusal(writer, http.StatusBadRequest, "invalid_request", "")
			return
		}
		handle(side, writer, request, fields)
	}
}

// terminalHerdr picks the Herdr named by the required herdr parameter of a
// terminal endpoint. It writes the failure itself and returns false.
func (s *Server) terminalHerdr(writer http.ResponseWriter, request *http.Request) (herdr.Backend, bool) {
	switch request.URL.Query().Get("herdr") {
	case "tui":
		if s.terminal == nil {
			http.Error(writer, "Terminal unavailable", http.StatusNotFound)
			return "", false
		}
		return herdr.BackendTUI, true
	case "core":
		if s.coreTerminal == nil {
			http.Error(writer, "Terminal unavailable", http.StatusNotFound)
			return "", false
		}
		return herdr.BackendCore, true
	default:
		http.Error(writer, "herdr must be tui or core", http.StatusBadRequest)
		return "", false
	}
}

func (s *Server) terminalSocket(writer http.ResponseWriter, request *http.Request) {
	backend, ok := s.terminalHerdr(writer, request)
	if !ok {
		return
	}
	if backend == herdr.BackendCore {
		s.boundTerminalSocket(writer, request, s.coreTerminal.productionSocket)
		return
	}
	s.boundTerminalSocket(writer, request, s.terminal.productionSocket)
}

func (s *Server) boundTerminalSocket(writer http.ResponseWriter, request *http.Request, serve http.HandlerFunc) {
	request, lease, ok := s.bindAccessRequest(request)
	if !ok {
		writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		return
	}
	if lease != nil {
		defer lease.Close()
		defer cleanupBoundRequest(request)
	}
	serve(writer, request)
}

func (s *Server) terminalRead(writer http.ResponseWriter, request *http.Request) {
	backend, ok := s.terminalHerdr(writer, request)
	if !ok {
		return
	}
	if backend == herdr.BackendCore {
		s.boundTerminalRead(writer, request, s.coreTerminal.productionRead)
		return
	}
	s.boundTerminalRead(writer, request, s.terminal.productionRead)
}

func (s *Server) boundTerminalRead(writer http.ResponseWriter, request *http.Request, serve http.HandlerFunc) {
	request, lease, ok := s.bindAccessRequest(request)
	if !ok {
		writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		return
	}
	if lease == nil {
		serve(writer, request)
		return
	}
	defer lease.Close()
	defer cleanupBoundRequest(request)
	capture := newBufferedResponse()
	serve(capture, request)
	if !requestAuthorityValid(request) {
		writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		return
	}
	capture.Send(writer, lease)
}

func (s *Server) bindAccessRequest(request *http.Request) (*http.Request, *access.SessionLease, bool) {
	if s.access == nil {
		return request, nil, true
	}
	session, ok := sessionFromRequest(request)
	if !ok {
		return request, nil, false
	}
	lease, ok := s.access.Bind(session)
	if !ok {
		return request, nil, false
	}
	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(lease.Context(), cancel)
	ctx = context.WithValue(ctx, accessRequestCleanupKey{}, func() {
		stop()
		cancel()
	})
	return request.WithContext(ctx), lease, true
}

type accessRequestCleanupKey struct{}

func cleanupBoundRequest(request *http.Request) {
	if cleanup, ok := request.Context().Value(accessRequestCleanupKey{}).(func()); ok {
		cleanup()
	}
}

type bufferedResponse struct {
	body   bytes.Buffer
	header http.Header
	status int
}

func newBufferedResponse() *bufferedResponse    { return &bufferedResponse{header: make(http.Header)} }
func (r *bufferedResponse) Header() http.Header { return r.header }
func (r *bufferedResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}
func (r *bufferedResponse) Write(value []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(value)
}

// Send writes the whole response to the browser before it returns, or as much
// as the browser took when the sign-in ended. A browser can take its time, so
// it is never called with the lock held that all sign-ins share. lease is nil
// with sign-in off.
func (r *bufferedResponse) Send(writer http.ResponseWriter, lease *access.SessionLease) {
	defer endWithSignIn(writer, lease)()
	for name, values := range r.header {
		writer.Header()[name] = append([]string(nil), values...)
	}
	writer.Header().Set("Content-Length", strconv.Itoa(r.body.Len()))
	status := r.status
	if status == 0 {
		status = http.StatusOK
	}
	writer.WriteHeader(status)
	_, _ = writer.Write(r.body.Bytes())
}

// endWithSignIn ends a response's writes when the sign-in ends, also one that
// the browser doesn't take. The caller defers the returned function, which
// sends what is still buffered, so that nothing is left to send once the sign-in's
// end is answered. lease is nil with sign-in off.
func endWithSignIn(writer http.ResponseWriter, lease *access.SessionLease) func() {
	if lease == nil {
		return func() {}
	}
	connection := http.NewResponseController(writer)
	stop := whenSignInEnds(lease, func() { _ = connection.SetWriteDeadline(time.Now()) })
	return func() {
		_ = connection.Flush()
		stop()
	}
}

// endBodyWithSignIn stops waiting for the rest of a request's body when the
// sign-in ends. Closing the body wouldn't: that waits for the read under way.
// A body that has come whole is left alone, like a file send's. The caller
// defers the returned function.
func endBodyWithSignIn(writer http.ResponseWriter, request *http.Request, lease *access.SessionLease) func() {
	body := &uploadBody{ReadCloser: request.Body, controller: http.NewResponseController(writer)}
	request.Body = body
	return whenSignInEnds(lease, body.stop)
}

// whenSignInEnds runs end once the sign-in ends, until the returned function is
// called. After that nothing of it runs any more: the connection may serve a
// next request, which it must not end. lease is nil with sign-in off.
func whenSignInEnds(lease *access.SessionLease, end func()) func() {
	if lease == nil {
		return func() {}
	}
	ended := make(chan struct{})
	stop := context.AfterFunc(lease.Context(), func() {
		defer close(ended)
		end()
	})
	return func() {
		if !stop() {
			<-ended
		}
	}
}

func ValidateListenAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid listen address: %w", err)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("Shepherdr must listen on localhost (127.0.0.1, [::1], or localhost)")
	}
	return nil
}

func (s *Server) homeSocket(writer http.ResponseWriter, request *http.Request) {
	var sessionLease *access.SessionLease
	if s.access != nil {
		session, ok := sessionFromRequest(request)
		if !ok {
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
			return
		}
		var bound bool
		sessionLease, bound = s.access.Bind(session)
		if !bound {
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
			return
		}
		defer sessionLease.Close()
	}
	connection, err := s.upgrader.Upgrade(writer, request, nil)
	if err != nil {
		return
	}
	defer connection.Close()
	if sessionLease != nil {
		defer closeWhenDone(sessionLease.Context(), connection)()
	}
	connection.SetReadLimit(1024)

	// Each message carries both Herdrs' complete states, so a missed message
	// never needs replaying: the next one is complete.
	tuiUpdates, unsubscribeTUI := s.projector.Subscribe()
	defer unsubscribeTUI()
	coreUpdates, unsubscribeCore := s.coreProjector.Subscribe()
	defer unsubscribeCore()
	// Each Herdr's terminals can open when its terminal bridge exists.
	message := homeMessage{
		Epoch: s.epoch,
		TUI:   homeSide{State: <-tuiUpdates, CanOpenTerminals: s.terminal != nil},
		Core:  homeSide{State: <-coreUpdates, CanOpenTerminals: s.coreTerminal != nil},
	}
	// writeChanged sends a complete message unless it is the one sent last.
	writeChanged := func(message any, last *[]byte) error {
		data, err := json.Marshal(message)
		if err != nil || string(data) == string(*last) {
			return err
		}
		*last = data
		return sendSignedIn(request, func() error {
			_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
			return connection.WriteMessage(websocket.TextMessage, data)
		})
	}
	var lastHome, lastShared, lastTickets []byte
	writeHome := func() error { return writeChanged(message, &lastHome) }
	if err := writeHome(); err != nil {
		return
	}
	// The shared files and ticket lists are their own complete messages, sent
	// when this opens and again only when they change. Files go first, since a
	// ticket links to them.
	var sharedChanges <-chan struct{}
	if s.shares != nil {
		changes, unsubscribe := s.shares.Subscribe()
		defer unsubscribe()
		sharedChanges = changes
	}
	// A page from before tickets, or from before this form of their list, would
	// take it for a broken connection, so only a page that asks for it gets it.
	// A page from before moving a closed terminal's tickets, or from before each
	// linked file carried its round, gets none.
	showTickets := s.tickets != nil && request.URL.Query().Get("tickets") == "5"
	var ticketChanges <-chan struct{}
	writeLists := func() error {
		if showTickets {
			ticketChanges = s.tickets.Changed()
		}
		if s.shares != nil {
			if err := writeChanged(s.sharedList(), &lastShared); err != nil {
				return err
			}
		}
		if showTickets {
			return writeChanged(s.ticketList(), &lastTickets)
		}
		return nil
	}
	if err := writeLists(); err != nil {
		return
	}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		s.readHomeMessages(connection, request)
	}()

	heartbeat := time.NewTicker(homeHeartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case state, ok := <-tuiUpdates:
			if !ok {
				return
			}
			message.TUI.State = state
			if err := writeHome(); err != nil {
				return
			}
			// A terminal that closed or opened may change which files and
			// tickets are from a current terminal, and an agent's own status what
			// an answer types to it.
			if err := writeLists(); err != nil {
				return
			}
		case state, ok := <-coreUpdates:
			if !ok {
				return
			}
			message.Core.State = state
			if err := writeHome(); err != nil {
				return
			}
			if err := writeLists(); err != nil {
				return
			}
		case <-sharedChanges:
			if err := writeLists(); err != nil {
				return
			}
		case <-ticketChanges:
			if err := writeLists(); err != nil {
				return
			}
		case <-heartbeat.C:
			if err := sendSignedIn(request, func() error {
				return writeJSON(connection, map[string]string{"type": "home.heartbeat", "epoch": s.epoch})
			}); err != nil {
				return
			}
		case <-closed:
			return
		case <-request.Context().Done():
			return
		case <-sessionDone(sessionLease):
			return
		}
	}
}

type homeMessage struct {
	Epoch string   `json:"epoch"`
	TUI   homeSide `json:"tui"`
	Core  homeSide `json:"core"`
}

// homeSide is one Herdr's state and whether the Terminal page can open its
// terminals.
type homeSide struct {
	herdr.State
	CanOpenTerminals bool `json:"can_open_terminals"`
}

func sessionDone(lease *access.SessionLease) <-chan struct{} {
	if lease == nil {
		return nil
	}
	return lease.Context().Done()
}

// terminalModules starts the folder that holds the terminal's WebAssembly
// modules (web/scripts/build.mjs). Its name ends in their version, so a browser
// may keep them, and a page from before an update gets none of the new ones.
const terminalModules = "bloodterm-"

func (s *Server) asset(writer http.ResponseWriter, request *http.Request) {
	name := strings.TrimPrefix(path.Clean(request.URL.Path), "/")
	if strings.HasPrefix(name, "api/") {
		http.NotFound(writer, request)
		return
	}
	if name == "." || name == "" {
		name = "index.html"
	}
	data, err := fs.ReadFile(s.assets, name)
	terminalModule := strings.HasPrefix(name, terminalModules)
	if err != nil && terminalModule {
		http.NotFound(writer, request)
		return
	}
	if err != nil && !strings.HasPrefix(name, "api/") {
		name = "index.html"
		data, err = fs.ReadFile(s.assets, name)
	}
	if err != nil {
		http.Error(writer, "Browser assets are not built. Run the production build first.", http.StatusServiceUnavailable)
		return
	}
	contentType := mime.TypeByExtension(path.Ext(name))
	if path.Ext(name) == ".webmanifest" {
		contentType = "application/manifest+json"
	}
	if contentType != "" {
		writer.Header().Set("Content-Type", contentType)
	}
	cache := "no-cache"
	if terminalModule {
		cache = "public, max-age=31536000, immutable"
	}
	writer.Header().Set("Cache-Control", cache)
	_, _ = writer.Write(data)
}

// browserPermissions turns off powerful features Shepherdr never uses. It
// leaves passkeys, clipboard, notifications and file choosing at their
// defaults, and leaves camera and microphone alone so a phone's file picker
// keeps offering its camera.
const browserPermissions = "accelerometer=(), browsing-topics=(), display-capture=(), geolocation=(), gyroscope=(), hid=(), magnetometer=(), midi=(), payment=(), serial=(), usb=()"

// DefaultRequestBodyTime is how long a client has to send a request body
// unless -request-body-time sets another. The bodies Shepherdr reads are
// small, and a file send paces its own body.
const DefaultRequestBodyTime = 30 * time.Second

// SetBodyLimits sets how long a request body may take and the slowest average
// a file send's body may arrive at after its grace, in bytes a second; 0
// turns that pace off.
func (s *Server) SetBodyLimits(requestBodyTime time.Duration, uploadMinRate int64) {
	s.requestBodyTime = requestBodyTime
	s.uploadMinRate = uploadMinRate
}

// limitBodyTime gives every request body a read deadline, so a client that
// sends its body slowly can't hold a connection open. A request without a
// body gets none: Go is already reading its connection to notice a client
// that leaves, and a deadline there would end the request instead.
// WebSocket upgrades carry no body, and their connections set their own.
func limitBodyTime(next http.Handler, requestBodyTime time.Duration) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Body != nil && request.Body != http.NoBody {
			_ = http.NewResponseController(writer).SetReadDeadline(time.Now().Add(requestBodyTime))
		}
		next.ServeHTTP(writer, request)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		// The terminal renderers apply validated color and geometry values through
		// element styles. Terminal content is always inserted as text, never HTML.
		styleSource := "style-src 'self' 'unsafe-inline'"
		// 'wasm-unsafe-eval' lets the page run the terminal's WebAssembly, which
		// comes from here like every script. It doesn't allow JavaScript from text.
		writer.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; script-src 'self' 'wasm-unsafe-eval'; "+styleSource+"; img-src 'self' data: blob:; media-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		writer.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		writer.Header().Set("Permissions-Policy", browserPermissions)
		writer.Header().Set("Referrer-Policy", "no-referrer")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		if sharedFilePath(request.URL.Path) {
			writer = &sharedFileWriter{ResponseWriter: writer}
		}
		next.ServeHTTP(writer, request)
	})
}

func writeJSON(connection *websocket.Conn, value any) error {
	_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return connection.WriteJSON(value)
}
