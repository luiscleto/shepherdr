package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

func TestRecordTerminalCommands(t *testing.T) {
	table := oracle.Create(t, "rules/terminal-commands.tsv", "message", "view", "core bytes, or size and hold", "Herdr TUI commands", "request id", "refusal")
	key := func(fields string) string {
		return `{"type":"terminal.send-key","request_id":1,"key":{` + fields + `}}`
	}
	for _, message := range []string{
		``, `{}`, `null`, `[]`, `{"type":"x"}`, `{"type":"terminal.input"`, `{"TYPE":"terminal.release"}`, `{"type":"terminal.release"} x`, `{"type":"terminal.release"}{}`,
		`{"type":"terminal.input","request_id":1,"text":""}`, `{"type":"terminal.input","request_id":1,"text":"a\u001b[A\u00e9\ud83d"}`, "{\"type\":\"terminal.input\",\"request_id\":1,\"text\":\"\xff\"}", `{"type":"terminal.input","request_id":1,"text":null}`, `{"type":"terminal.input","request_id":1}`,
		`{"type":"terminal.input","request_id":0,"text":"a"}`, `{"type":"terminal.input","request_id":9007199254740991,"text":"a"}`, `{"type":"terminal.input","request_id":9007199254740992,"text":"a"}`, `{"type":"terminal.input","request_id":1.0,"text":"a"}`, `{"type":"terminal.input","request_id":-1,"text":"a"}`, `{"type":"terminal.input","request_id":"1","text":"a"}`,
		`{"type":"terminal.input","request_id":1,"bytes":"/wA="}`, `{"type":"terminal.input","request_id":1,"bytes":""}`, `{"type":"terminal.input","request_id":1,"bytes":"/wA"}`, `{"type":"terminal.input","request_id":1,"bytes":"_wA="}`, `{"type":"terminal.input","request_id":1,"bytes":"/wA=","text":"a"}`, `{"type":"terminal.input","request_id":1,"text":"a","cols":1}`, `{"type":"terminal.input","request_id":1,"text":"a","cols":0,"rows":null}`, `{"type":"terminal.input","request_id":1,"text":"a","chunks":[]}`, `{"type":"terminal.input","request_id":1,"text":"a","chunks":["b"]}`, `{"type":"terminal.input","request_id":1,"text":"a","row":0}`,
		`{"type":"terminal.input-batch","request_id":1,"chunks":["a","b"]}`, `{"type":"terminal.input-batch","request_id":1,"chunks":[]}`, `{"type":"terminal.input-batch","request_id":1,"chunks":["a",""]}`, `{"type":"terminal.input-batch","request_id":1,"chunks":["a",null]}`, `{"type":"terminal.input-batch","request_id":1,"chunks":["a"],"text":"b"}`,
		`{"type":"terminal.input-batch","request_id":1,"chunks":[` + strings.TrimSuffix(strings.Repeat(`"a",`, 256), ",") + `]}`, `{"type":"terminal.input-batch","request_id":1,"chunks":[` + strings.TrimSuffix(strings.Repeat(`"a",`, 257), ",") + `]}`,
		`{"type":"terminal.resize","cols":2,"rows":1}`, `{"type":"terminal.resize","cols":1000,"rows":1000,"keep":true}`, `{"type":"terminal.resize","cols":80,"rows":24,"keep":false}`, `{"type":"terminal.resize","cols":80,"rows":24,"keep":null}`, `{"type":"terminal.resize","cols":1,"rows":24}`, `{"type":"terminal.resize","cols":1001,"rows":24}`, `{"type":"terminal.resize","cols":80,"rows":0}`, `{"type":"terminal.resize","cols":80,"rows":1001}`, `{"type":"terminal.resize","cols":80,"rows":24,"request_id":1}`, `{"type":"terminal.resize","cols":80,"rows":24,"keep":1}`,
		`{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":0,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"down","lines":1000,"source":"wheel","column":999,"row":999,"modifiers":13}`, `{"type":"terminal.scroll","direction":"left","lines":3,"source":"wheel","column":0,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"up","lines":0,"source":"wheel","column":0,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"up","lines":1001,"source":"wheel","column":0,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"up","lines":3,"source":"key","column":0,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"up","lines":3,"column":0,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":1000,"row":0,"modifiers":0}`, `{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":0,"row":0,"modifiers":14}`, `{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":0,"row":0}`,
		`{"type":"terminal.release"}`, `{"type":"terminal.release","request_id":1}`, `{"type":"terminal.release","keep":false}`,
		`{"type":"terminal.view","visible":true}`, `{"type":"terminal.view","visible":false}`, `{"type":"terminal.view","visible":null}`, `{"type":"terminal.view"}`, `{"type":"terminal.view","visible":true,"extra":1}`, `{"type":"terminal.view","visible":1}`, `{"Type":"terminal.view","VISIBLE":true}`,
		key(`"base":"a","ctrl":false,"alt":false,"shift":false,"super":false`), key(`"base":"a"`), key(`"base":"a","ctrl":null`), key(`"base":null`), key(``), key(`"base":"a","extra":1`), key(`"base":"\ud800"`), key(`"base":"\ufffd"`), key(`"base":"\uFFFD"`), key(`"base":"` + "\ufffd" + `"`), key("\"base\":\"\xff\""), key(`"BASE":"a"`),
		`{"type":"terminal.send-key","request_id":1,"key":null}`, `{"type":"terminal.send-key","request_id":0,"key":{"base":"a"}}`, `{"type":"terminal.send-key","request_id":1,"key":{"base":"a"},"text":"b"}`,
	} {
		visible, isView := coreViewMessage([]byte(message))
		view := ""
		if isView {
			view = fmt.Sprint(visible)
		}
		command, err := validatedTerminalCommand([]byte(message))
		core, tui := "", ""
		if err == nil && command.isKey {
			tui = command.key
			if core, err = coreKeyName(command.keySelection); err != nil {
				core, err = "not on Herdr Core: "+err.Error(), nil
			}
		} else if err == nil {
			chunks, size, chunkErr := coreCommandBytes(command)
			err = chunkErr
			data, _ := json.Marshal(command.childCommands)
			tui = string(data)
			for index, chunk := range chunks {
				core += fmt.Sprintf("%d:%s ", index+1, base64.StdEncoding.EncodeToString(chunk))
			}
			core = strings.TrimSuffix(core, " ")
			if size != nil {
				core = fmt.Sprintf("%d by %d", size[0], size[1])
				if command.holdSize != nil {
					core += fmt.Sprintf(", hold %t", *command.holdSize)
				}
			}
			if len(chunks) > 5 {
				core, tui = fmt.Sprintf("%d chunks", len(chunks)), ""
			}
		}
		table.Row(message, view, core, tui, fmt.Sprint(command.requestID), oracle.Failed(err))
	}
	keys := oracle.Create(t, "rules/terminal-keys.tsv", "base", "ctrl, alt, shift, super", "Herdr TUI", "Herdr TUI refusal", "Herdr Core", "Herdr Core refusal")
	row := func(value terminalKey) {
		tui, tuiErr := value.canonical()
		core, coreErr := coreKeyName(value)
		held := ""
		for _, on := range []bool{value.Ctrl, value.Alt, value.Shift, value.Super} {
			held += map[bool]string{true: "1", false: "0"}[on]
		}
		keys.Row(value.Base, held, tui, oracle.Failed(tuiErr), core, oracle.Failed(coreErr))
	}
	for r := rune(0x20); r < 0x7f; r++ {
		row(terminalKey{Base: string(r)})
	}
	for _, base := range []string{"", "enter", "Return", "ESC", "escape", "tab", "backspace", "bs", "left", "up", "down", "right", "space", "minus", "comma", "period", "slash", "backslash", "quote", "double_quote", "double-quote", "semicolon", "colon", "percent", "ampersand", "backtick", "plus",
		"f1", "F12", "f0", "f13", "f01", "f", "1", "12", "+1", "home", "delete", "pageup", "é", "É", "e\u0301", "日", "😀", "\u00a0", "\u200b", "\u00ad", "\t", "\x7f", "\xff", "\ufffd", "\U0001fae8", "\u0378", "K\u212a", "\u212a"} {
		row(terminalKey{Base: base})
	}
	for held := range 16 {
		for _, base := range []string{"c", "C", "up", "+"} {
			row(terminalKey{Base: base, Ctrl: held&1 != 0, Alt: held&2 != 0, Shift: held&4 != 0, Super: held&8 != 0})
		}
	}
	queries := oracle.Create(t, "rules/terminal-queries.tsv", "query", "stream refusal", "Reader refusal")
	for _, query := range []string{"", "pane=a&mode=observe&cols=80&rows=24&lines=1&source=recent", "pane=w1:p1&mode=takeover&cols=2&rows=1&lines=20000&source=recent-unwrapped", "pane=a&pane=-&mode=control&cols=80&rows=24&lines=5&source=recent", "pane=&mode=observe", "pane=a%20b", "pane=_a", "pane=a%00", "pane=" + strings.Repeat("a", 256) + "&mode=observe&cols=80&rows=24&lines=1&source=recent", "pane=" + strings.Repeat("a", 257), "pane=é",
		"pane=a&mode=observe&cols=080&rows=0x10&lines=1_0&source=recent", "pane=a&mode=observe&cols=80&rows=1_0", "pane=a&mode=observe&cols=%2B80&rows=%2B24&lines=%2B5&source=recent", "pane=a&mode=observe&cols=80.0&rows=24&lines=0", "pane=a&mode=Observe&cols=80&rows=24&lines=5&source=", "pane=a;mode=observe", "pane=a&mode=observe&cols=80&rows=24&lines=5&source=recent&bad=%zz"} {
		request := httptest.NewRequest("GET", "/", nil)
		request.URL = &url.URL{Path: "/", RawQuery: query}
		_, stream := parseTerminalBridgeSettings(request)
		_, reader := parseTerminalReadSettings(request)
		queries.Row(query, oracle.Failed(stream), oracle.Failed(reader))
	}
}
