package engine

import (
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
	sessionMod "github.com/kayushkin/inber/session"
)

// The tool inputs cache was freed only in PostToolResult, which a failed call
// and a chained call never reach, so their whole input JSON stayed for the life
// of the session. This drives the hooks in the order both provider loops call
// them: a response, then the batch's calls and results, then the next response.
func TestToolInputsCacheIsEmptiedByTheNextResponse(t *testing.T) {
	engineSession, err := sessionMod.New(t.TempDir(), "claude-sonnet-4-5-20250929", "test", "", nil, "")
	if err != nil {
		t.Fatalf("building the engine's session: %v", err)
	}
	e := &Engine{Session: engineSession, toolInputsCache: make(map[string]string)}
	hooks := e.buildHooks()

	hooks.OnResponse(&anthropic.Message{StopReason: anthropic.StopReasonToolUse})

	// One success, one failure, one chained call: the three kinds of entry.
	hooks.OnToolCall("toolu_ok", "read_files", []byte(`{"path":"a.go"}`))
	hooks.OnToolCall("toolu_ok-chain", "shell_commands", []byte(`{"command":"go test"}`))
	hooks.OnToolCall("toolu_err", "write_files", []byte(`{"path":"b.go","content":"x"}`))

	// The current batch's inputs must still be there for its post-hooks. A
	// sweep that ran too early would hand them an empty input.
	if got := e.toolInputsCache["toolu_err"]; got != `{"path":"b.go","content":"x"}` {
		t.Fatalf("the failed call's input is %q before its batch ended; the post-hooks need it whole", got)
	}

	hooks.OnToolResult("toolu_ok-chain", "shell_commands", "ok", false)
	hooks.PostToolResult("toolu_ok", "read_files", "package main", false)
	hooks.OnToolResult("toolu_err", "write_files", "permission denied", true)

	hooks.OnResponse(&anthropic.Message{StopReason: anthropic.StopReasonEndTurn})

	if len(e.toolInputsCache) != 0 {
		t.Errorf("after the next response the cache still holds %d entries (%v); a finished batch must leave none", len(e.toolInputsCache), keysOf(e.toolInputsCache))
	}
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
