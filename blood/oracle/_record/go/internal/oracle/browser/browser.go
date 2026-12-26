// Package browser drives one Chromium over its debugging connection.
package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type message struct {
	ID        int             `json:"id"`
	SessionID string          `json:"sessionId"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Browser is a running Chromium with its own profile.
type Browser struct {
	command *exec.Cmd
	conn    *websocket.Conn
	mu      sync.Mutex
	next    int
	waiting map[int]chan message
	pages   map[string]*Page
}

// Page is one tab.
type Page struct {
	browser *Browser
	session string
	target  string
	mu      sync.Mutex
	heard   map[string][]func(json.RawMessage)
}

// Start runs the Chromium at path with a new profile in folder.
func Start(path, folder, port string, arguments ...string) (*Browser, error) {
	arguments = append([]string{
		"--headless=new", "--remote-debugging-port=" + port, "--user-data-dir=" + folder, "--no-first-run", "--disable-gpu",
		"--no-default-browser-check", "--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions",
		"--password-store=basic", "--disk-cache-size=1", "--force-color-profile=srgb", "--lang=en-US",
	}, arguments...)
	command := exec.Command(path, append(arguments, "about:blank")...)
	log, err := os.Create(folder + ".log")
	if err != nil {
		return nil, err
	}
	defer log.Close()
	command.Stderr = log
	if err := command.Start(); err != nil {
		return nil, err
	}
	b := &Browser{command: command, waiting: map[int]chan message{}, pages: map[string]*Page{}}
	var version struct {
		Address string `json:"webSocketDebuggerUrl"`
	}
	for range 150 {
		if reply, err := http.Get("http://127.0.0.1:" + port + "/json/version"); err == nil {
			err = json.NewDecoder(reply.Body).Decode(&version)
			reply.Body.Close()
			if err == nil {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if version.Address == "" {
		b.kill()
		return nil, errors.New("Chromium didn't start")
	}
	conn, _, err := websocket.DefaultDialer.Dial(version.Address, nil)
	if err != nil {
		b.kill()
		return nil, err
	}
	b.conn = conn
	go b.read()
	return b, nil
}

func (b *Browser) read() {
	for {
		var got message
		if err := b.conn.ReadJSON(&got); err != nil {
			b.mu.Lock()
			for id, wait := range b.waiting {
				close(wait)
				delete(b.waiting, id)
			}
			b.mu.Unlock()
			return
		}
		b.mu.Lock()
		wait, page := b.waiting[got.ID], b.pages[got.SessionID]
		delete(b.waiting, got.ID)
		b.mu.Unlock()
		if got.Method == "" {
			if wait != nil {
				wait <- got
			}
			continue
		}
		if page != nil {
			page.mu.Lock()
			heard := page.heard[got.Method]
			page.mu.Unlock()
			for _, each := range heard {
				each(got.Params)
			}
		}
	}
}

func (b *Browser) call(session, method string, params, result any) error {
	if params == nil {
		params = struct{}{}
	}
	wait := make(chan message, 1)
	b.mu.Lock()
	b.next++
	id := b.next
	b.waiting[id] = wait
	request := map[string]any{"id": id, "method": method, "params": params}
	if session != "" {
		request["sessionId"] = session
	}
	err := b.conn.WriteJSON(request)
	b.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case got, ok := <-wait:
		if !ok {
			return fmt.Errorf("%s: Chromium is gone", method)
		}
		if got.Error != nil {
			return fmt.Errorf("%s: %s", method, got.Error.Message)
		}
		if result != nil {
			return json.Unmarshal(got.Result, result)
		}
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("%s: no answer", method)
	}
}

// Open makes a new tab and shows it.
func (b *Browser) Open() (*Page, error) {
	var target struct{ TargetID string }
	if err := b.call("", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return nil, err
	}
	var attached struct{ SessionID string }
	if err := b.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return nil, err
	}
	p := &Page{browser: b, session: attached.SessionID, target: target.TargetID, heard: map[string][]func(json.RawMessage){}}
	b.mu.Lock()
	b.pages[p.session] = p
	b.mu.Unlock()
	for _, method := range []string{"Page.enable", "Runtime.enable", "Page.bringToFront"} {
		if err := p.Call(method, nil, nil); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Close ends the tab.
func (p *Page) Close() error {
	return p.browser.call("", "Target.closeTarget", map[string]any{"targetId": p.target}, nil)
}

// Call runs one method of Chromium's protocol on the tab.
func (p *Page) Call(method string, params, result any) error {
	return p.browser.call(p.session, method, params, result)
}

// On runs do for each event of that name. It must not call the page itself.
func (p *Page) On(event string, do func(json.RawMessage)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.heard[event] = append(p.heard[event], do)
}

// Run evaluates script, waits for a promise, and reads its value into result.
func (p *Page) Run(script string, result any) error {
	var got struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	err := p.Call("Runtime.evaluate", map[string]any{"expression": script, "awaitPromise": true, "returnByValue": true, "userGesture": true}, &got)
	if err != nil {
		return err
	}
	if got.ExceptionDetails != nil {
		return errors.New(got.ExceptionDetails.Text + " " + got.ExceptionDetails.Exception.Description)
	}
	if result == nil || got.Result.Value == nil {
		return nil
	}
	return json.Unmarshal(got.Result.Value, result)
}

// Wait runs script until it gives true.
func (p *Page) Wait(script string) error {
	deadline := time.Now().Add(15 * time.Second)
	for {
		var ok bool
		err := p.Run("Boolean("+script+")", &ok)
		if err == nil && ok {
			return nil
		}
		if time.Now().After(deadline) {
			var text string
			_ = p.Run("document.body?.innerText ?? ''", &text)
			return fmt.Errorf("never true: %s (%v); the page says %q", script, err, strings.TrimSpace(text))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Click presses the button with that text.
func (p *Page) Click(text string) error {
	quoted, _ := json.Marshal(text)
	find := "[...document.querySelectorAll('button')].find(b => b.textContent.trim() === " + string(quoted) + " && b.checkVisibility() && !b.disabled)"
	if err := p.Wait(find); err != nil {
		return err
	}
	return p.Run(find+".click()", nil)
}

func (b *Browser) kill() {
	_ = b.command.Process.Kill()
	_ = b.command.Wait()
}

// Stop ends Chromium.
func (b *Browser) Stop() {
	_ = b.call("", "Browser.close", nil, nil)
	ended := make(chan struct{})
	go func() { _ = b.command.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		_ = b.command.Process.Kill()
		<-ended
	}
}
