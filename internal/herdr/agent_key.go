package herdr

import "strings"

// agentKeyNames are the agents Shepherdr knows for the agent shortcut row, by
// the key it sends the browser, with the other names Herdr, the Herdr app or
// the agents themselves use. The browser has the same keys, with their names
// and shortcuts, in web/src/terminal/agent-shortcuts.json.
var agentKeyNames = map[string][]string{
	"claude":      {"claude-code"},
	"codex":       nil,
	"gemini":      nil,
	"antigravity": {"agy"},
	"grok":        {"grok-build"},
	"omp":         {"oh-my-pi"},
	"opencode":    nil,
	"amp":         nil,
	"cline":       nil,
	"copilot":     {"github-copilot"},
	"crush":       nil,
	"cursor":      {"cursor-agent"},
	"devin":       nil,
	"droid":       nil,
	"goose":       nil,
	"hermes":      nil,
	"kilo":        nil,
	"kimi":        {"kimi-code", "kimicodecli"},
	"kiro":        {"kiro-cli"},
	"letta":       nil,
	"maki":        nil,
	"mastracode":  nil,
	"muse":        nil,
	"pi":          nil,
	"qoder":       {"qodercli"},
	"qwen":        nil,
}

var agentKeys = func() map[string]string {
	keys := make(map[string]string, len(agentKeyNames))
	for key, names := range agentKeyNames {
		keys[key] = key
		for _, name := range names {
			keys[name] = key
		}
	}
	return keys
}()

// agentKey is the known agent with that name, or empty.
func agentKey(name string) string {
	return agentKeys[strings.ToLower(name)]
}

// KnownAgent reports the name of an agent Shepherdr knows.
func KnownAgent(name string) bool { return agentKey(name) != "" }

// coreAgentKey is the agent a Herdr Core terminal runs: the one its status
// report names, else the program running in it, for agents that report
// nothing. A reported name Shepherdr doesn't know gives no key.
func coreAgentKey(terminal CoreTerminal) string {
	program := coreProgram(terminal)
	if key := agentKey(program.Key); key != "" {
		return key
	}
	// A program the app's table lacks keeps its own name.
	return agentKey(program.Name)
}
