package herdr

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

var (
	// ErrSendUnsupported is a Herdr Core without terminal.send.
	ErrSendUnsupported = errors.New("this Herdr Core can't send text to a terminal")
	// ErrSendTooOld is a Herdr Core that CoreCanSend refuses.
	ErrSendTooOld = errors.New("this Herdr Core is too old to send text to a terminal safely")
)

// minimumSendCoreVersion is the first core that holds a text back while somebody
// has unsent text in the terminal, and that can be asked to give up. An older one
// submits both together, and types a held text even after its caller is gone.
const minimumSendCoreVersion = "0.1.20"

// CoreCanSend reports whether Send types with a core of this version. One that
// can't be read is refused.
func CoreCanSend(version string) bool {
	parsed, ok := parseSemanticVersion(version)
	return ok && semver.Compare(parsed, "v"+minimumSendCoreVersion) >= 0
}

// notTyped are the refusals after which core has typed nothing.
var notTyped = []string{"not_found", "machine_unknown", "finished", "blocked", "status_mismatch", "invalid_params", SendCancelled}

const (
	// SendCancelled is the APIError of a text that was still held back when ctx
	// ended.
	SendCancelled = "cancelled"
	// cancelTime is how long core gets to say so before the connection closes.
	// It does within milliseconds, unless it typed the text already.
	cancelTime = time.Second
)

// Send pastes text into one terminal of this machine, by its exact address, and
// presses Enter. It is used only for tickets. onlyIf makes core type only while
// the agent's status is idle or working; without it, core refuses only a
// blocked agent, so the text must do nothing in a shell. It never uses force.
// It names no caller either: core would put a tag around the text.
//
// Core waits while somebody has unsent text there. When ctx ends, core is asked
// to give up and the connection closes, and core then types nothing more. Unless
// it returns an APIError, or a MutationError that wasn't submitted, the text may
// have been typed.
//
// Without an error it was typed, and the status is the one at that moment, empty
// when no agent was there any more.
func (c *CoreClient) Send(ctx context.Context, address, text string, onlyIf Status) (Status, error) {
	if address == "" || strings.Contains(address, "/") {
		return "", &MutationError{Err: errors.New("send target is invalid")}
	}
	params := map[string]any{"terminal": address, "text": text}
	switch onlyIf {
	case StatusIdle, StatusWorking:
		params["if"] = onlyIf
	case "":
	default:
		return "", &MutationError{Err: fmt.Errorf("Herdr Core can't send only while %s", onlyIf)}
	}
	dialer := net.Dialer{Timeout: requestTimeout}
	conn, err := dialer.DialContext(ctx, "unix", c.socketPath)
	if err != nil {
		return "", &MutationError{Err: fmt.Errorf("connect to Herdr Core: %w", err)}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(requestTimeout))
	// Only a framed connection can ask core to give up, and hear whether it did.
	connection := &CoreAttachment{conn: conn, reader: bufio.NewReader(conn)}
	hello, err := connection.hello(c)
	if err == nil && !contains(hello.Methods, "terminal.send") {
		err = ErrSendUnsupported
	}
	if err == nil && !CoreCanSend(hello.Version) {
		err = ErrSendTooOld
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return "", &MutationError{Err: err}
	}
	const id = 1
	_ = conn.SetReadDeadline(time.Time{})
	if err := connection.writeCall(id, "terminal.send", params); err != nil {
		return "", &MutationError{Err: err, Submitted: true}
	}
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetReadDeadline(time.Now().Add(cancelTime))
		cancel, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "$/cancelRequest", "params": map[string]any{"id": id}})
		_ = connection.writeFrame(0, coreFrameData, cancel)
	})
	defer stop()
	var result struct {
		Status Status `json:"status"` // null without an agent
	}
	if err := connection.setupReply(id, "terminal.send", &result); err != nil {
		var apiError *APIError
		if errors.As(err, &apiError) && slices.Contains(notTyped, apiError.Code) {
			return "", apiError
		}
		return "", &MutationError{Err: err, Submitted: true}
	}
	return result.Status, nil
}
