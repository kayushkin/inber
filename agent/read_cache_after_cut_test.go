package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// pathReader answers a read of each path with that path's text.
func pathReader(name string, files map[string]string) Tool {
	return Tool{
		Name: name,
		Run: func(_ context.Context, input string) (string, error) {
			var in struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal([]byte(input), &in); err != nil {
				return "", err
			}
			out, ok := files[in.Path]
			if !ok {
				return "", fmt.Errorf("no such file %q", in.Path)
			}
			return out, nil
		},
	}
}

// The defect these tests pin: executeTools recorded a full read in the read
// cache from the tool's own output, and only afterwards let ModifyToolResult
// cut what the model gets. Production's hook is Session.TruncateToolResult,
// which keeps the head and tail of any result over 1,000 estimated tokens. So
// a file over about 4 KB reached the model as a sixth of itself, and the next
// full read of the same path in that turn never ran: the cache answered
// "already in context". The cache must describe what the model was given.

// cuttingHook stands in for Session.TruncateToolResult: it returns a shorter
// text for every result, as the real hook does for a large one.
func cuttingHook(toolID, name, output string, isError bool) string {
	return output[:len(output)/2] + "\n[... truncated ...]"
}

// TestACutFullReadIsNotRecorded is the defect itself.
func TestACutFullReadIsNotRecorded(t *testing.T) {
	a := &Agent{readCache: NewReadCache(), hooks: &Hooks{ModifyToolResult: cuttingHook}}
	reader := &recordingTool{output: strings.Repeat("line\n", 300) + "[complete file — 300 lines]"}

	runBlocks(t, a,
		[]Tool{reader.tool("read_files")},
		toolUseBlock("t1", "read_files", `{"path":"/big.go"}`),
		toolUseBlock("t2", "read_files", `{"path":"/big.go"}`),
	)

	if _, cached := a.readCache.Check("/big.go"); cached {
		t.Error("a full read the model got only part of was recorded as in context")
	}
	if len(reader.inputs) != 2 {
		t.Errorf("the second full read of a cut file ran %d of 2 times: it was answered "+
			"\"already in context\" while the model held only part of the file", len(reader.inputs))
	}
}

// TestAnUncutFullReadIsStillRecorded is the control: without it, a fix that
// stopped recording every read would pass the test above.
func TestAnUncutFullReadIsStillRecorded(t *testing.T) {
	leaveAlone := func(toolID, name, output string, isError bool) string { return "" }
	a := &Agent{readCache: NewReadCache(), hooks: &Hooks{ModifyToolResult: leaveAlone}}
	reader := &recordingTool{output: "package a\n[complete file — 2 lines]"}

	runBlocks(t, a,
		[]Tool{reader.tool("read_files")},
		toolUseBlock("t1", "read_files", `{"path":"/small.go"}`),
		toolUseBlock("t2", "read_files", `{"path":"/small.go"}`),
	)

	if stub, cached := a.readCache.Check("/small.go"); !cached || !strings.Contains(stub, "2 lines") {
		t.Errorf("a whole full read was not recorded (cached=%v, stub=%q)", cached, stub)
	}
	if len(reader.inputs) != 1 {
		t.Errorf("the second read of a file the model holds whole ran again (%d runs)", len(reader.inputs))
	}
}

// TestACutChainedReadIsNotRecorded covers the chained call, which records its
// own full read from its own output.
func TestACutChainedReadIsNotRecorded(t *testing.T) {
	a := &Agent{readCache: NewReadCache(), hooks: &Hooks{ModifyToolResult: cuttingHook}}
	files := map[string]string{
		"/a.go": "package a\n[complete file — 12 lines]",
		"/b.go": strings.Repeat("line\n", 300) + "[complete file — 300 lines]",
	}
	runBlocks(t, a,
		[]Tool{pathReader("read_files", files)},
		toolUseBlock("t1", "read_files", `{"path":"/a.go","then":{"tool":"read_files","input":{"path":"/b.go"}}}`),
	)

	for _, path := range []string{"/a.go", "/b.go"} {
		if _, cached := a.readCache.Check(path); cached {
			t.Errorf("%s was recorded as in context from a result the model got only part of", path)
		}
	}
}
