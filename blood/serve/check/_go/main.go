// The same small server as ../main.blood on Go's net/http and gorilla/websocket,
// the two that today's Shepherdr uses. compare.mjs sends both the same bytes.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var origins = map[string]string{}

func refuse(writer http.ResponseWriter, status int, message string) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]string{"error": message})
}

func hasToken(values []string, token string) bool {
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

func outer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Body != nil && request.Body != http.NoBody {
			_ = http.NewResponseController(writer).SetReadDeadline(time.Now().Add(3 * time.Second))
		}
		writer.Header().Set("X-Frame-Options", "DENY")
		origin, ok := origins[request.Host]
		if !ok {
			refuse(writer, http.StatusMisdirectedRequest, "This address cannot use Shepherdr.")
			return
		}
		mutation := request.Method == "POST" || request.Method == "PUT" || request.Method == "PATCH" || request.Method == "DELETE"
		upgrade := hasToken(request.Header.Values("Connection"), "upgrade") && hasToken(request.Header.Values("Upgrade"), "websocket")
		if mutation || upgrade {
			if values := request.Header.Values("Origin"); len(values) != 1 || values[0] != origin {
				refuse(writer, http.StatusForbidden, "This request cannot use Shepherdr.")
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

func plain(writer http.ResponseWriter, text string) {
	writer.Header().Set("Content-Type", "text/plain")
	_, _ = io.WriteString(writer, text)
}

func home(writer http.ResponseWriter, request *http.Request) {
	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	connection, err := upgrader.Upgrade(writer, request, nil)
	if err != nil {
		return
	}
	defer connection.Close()
	connection.SetReadLimit(1024)
	var one sync.Mutex
	write := func(text string) {
		one.Lock()
		defer one.Unlock()
		_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if connection.WriteMessage(websocket.TextMessage, []byte(text)) != nil {
			_ = connection.Close()
		}
	}
	write("{\"state\":1}\n")
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			kind, data, err := connection.ReadMessage()
			if err != nil {
				return
			}
			if kind == websocket.TextMessage && len(data) > 0 && data[0] == '=' {
				write(string(data))
			}
		}
	}()
	beat := time.NewTicker(2 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-beat.C:
			write("{\"type\":\"home.heartbeat\"}\n")
		case <-closed:
			return
		}
	}
}

func main() {
	address := "127.0.0.1:" + os.Args[1]
	for _, host := range []string{"127.0.0.1", "[::1]", "localhost"} {
		origins[host+":"+os.Args[1]] = "http://" + host + ":" + os.Args[1]
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(writer, "ok\n")
	})
	mux.HandleFunc("GET /", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(request.URL.Path))
	})
	mux.HandleFunc("GET /long", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain")
		line := make([]byte, 1000)
		for i := range line {
			line[i] = byte('a' + i%26)
		}
		for range 300 {
			_, _ = writer.Write(line)
		}
	})
	mux.HandleFunc("POST /echo", func(writer http.ResponseWriter, request *http.Request) {
		total, err := io.Copy(io.Discard, request.Body)
		why := "end"
		var timeout interface{ Timeout() bool }
		if errors.As(err, &timeout) && timeout.Timeout() {
			why = "late"
		} else if err != nil {
			why = "broken"
		}
		plain(writer, fmt.Sprintf("%d %s", total, why))
	})
	mux.HandleFunc("POST /small", func(writer http.ResponseWriter, request *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, 1000))
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			http.Error(writer, "too large", http.StatusRequestEntityTooLarge)
		} else if err != nil {
			http.Error(writer, "bad body", http.StatusBadRequest)
		} else {
			plain(writer, string(data))
		}
	})
	mux.HandleFunc("POST /late", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Length", "4")
		plain(writer, "done")
		_ = http.NewResponseController(writer).Flush()
		_, _ = io.ReadAll(http.MaxBytesReader(writer, request.Body, 100_000))
	})
	mux.HandleFunc("GET /cookies", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("content-type", "text/html")
		writer.Header().Set("Content-TYPE", "text/plain")
		writer.Header().Set("Set-Cookie", "gone=1")
		writer.Header().Set("set-cookie", "a=; Max-Age=0")
		writer.Header().Add("X-Last", "1")
		writer.Header().Add("Set-Cookie", "b=2")
		for _, value := range request.Header.Values("Cookie") {
			_, _ = io.WriteString(writer, value+";")
		}
	})
	mux.HandleFunc("GET /refuse", func(writer http.ResponseWriter, _ *http.Request) {
		refuse(writer, http.StatusForbidden, "a \"quoted\" <text> & more\n")
	})
	mux.HandleFunc("GET /api/home", home)
	item := func(writer http.ResponseWriter, request *http.Request) { plain(writer, request.PathValue("id")) }
	mux.HandleFunc("GET /item/{id}/part", item)
	mux.HandleFunc("DELETE /item/{id}", item)
	mux.HandleFunc("POST /item/exact", func(writer http.ResponseWriter, _ *http.Request) { plain(writer, "exact") })
	server := &http.Server{Addr: address, Handler: outer(mux), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	panic(server.ListenAndServe())
}
