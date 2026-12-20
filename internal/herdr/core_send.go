package herdr

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrSendUnsupported is a Herdr Core without terminal.send.
var ErrSendUnsupported = errors.New("this Herdr Core can't send text to a terminal")

// notTyped are the refusals after which core has typed nothing.
var notTyped = []string{"not_found", "machine_unknown", "finished", "blocked", "status_mismatch", "invalid_params"}

// Send pastes text into one terminal of this machine, by its exact address, and
// presses Enter. It is used only for tickets. onlyIf makes core type only while
// the agent's status is idle or working; without it, core refuses only a
// blocked agent, so the text must do nothing in a shell. It never uses force.
// It names no caller either: core would put a tag around the text.
//
// Core waits while somebody has unsent text there. When ctx ends the connection
// closes, and core then types nothing more. Unless it returns an APIError, or a
// MutationError that wasn't submitted, the text may have been typed.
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
	connection, hello, err := c.open(ctx)
	if err != nil {
		return "", &MutationError{Err: err}
	}
	defer connection.conn.Close()
	if !contains(hello.Methods, "terminal.send") {
		return "", &MutationError{Err: ErrSendUnsupported}
	}
	deadline, _ := ctx.Deadline()
	_ = connection.conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = connection.conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	if err := ctx.Err(); err != nil {
		return "", &MutationError{Err: err}
	}
	var result struct {
		Status Status `json:"status"` // null without an agent
	}
	if err := connection.call("terminal.send", params, &result); err != nil {
		var apiError *APIError
		if errors.As(err, &apiError) && slices.Contains(notTyped, apiError.Code) {
			return "", apiError
		}
		return "", &MutationError{Err: err, Submitted: true}
	}
	return result.Status, nil
}
