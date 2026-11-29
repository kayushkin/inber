package engine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// compact_instruction_test.go — CompactContext's second argument is the
// caller's instruction for what the summary must keep (llm-bridge-server's
// CompactParams.Summary, Claude Code's "/compact <instruction>"). It was
// accepted and never read. These drive CompactContext itself and read the
// request the summarizer sent, because a test of generateSummary alone passes
// just as well when nothing between the endpoint and it carries the value.

// summarizerRequest is the part of a Messages API request these tests read.
type summarizerRequest struct {
	System []struct {
		Text string `json:"text"`
	} `json:"system"`
	Messages []struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"messages"`
}

func (request summarizerRequest) systemPrompt() string {
	var b strings.Builder
	for _, block := range request.System {
		b.WriteString(block.Text)
	}
	return b.String()
}

func (request summarizerRequest) userTurns() string {
	var b strings.Builder
	for _, message := range request.Messages {
		for _, block := range message.Content {
			b.WriteString(block.Text)
		}
	}
	return b.String()
}

// engineRecordingSummarizerRequests builds an engine long enough to summarize,
// whose model answers every call with a finished summary and keeps each request.
func engineRecordingSummarizerRequests(t *testing.T) (*Engine, func() []summarizerRequest) {
	t.Helper()

	var mutex sync.Mutex
	var requests []summarizerRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading the summarizer request: %v", err)
		}
		var request summarizerRequest
		if err := json.Unmarshal(body, &request); err != nil {
			t.Errorf("decoding the summarizer request: %v\n%s", err, body)
		}
		mutex.Lock()
		requests = append(requests, request)
		mutex.Unlock()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id":            "msg_stub",
			"type":          "message",
			"role":          "assistant",
			"model":         "claude-sonnet-4-5-20250929",
			"content":       []map[string]any{{"type": "text", "text": "the summary"}},
			"stop_reason":   "end_turn",
			"stop_sequence": nil,
			"usage":         map[string]any{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	t.Cleanup(server.Close)

	client := anthropic.NewClient(
		option.WithBaseURL(server.URL),
		option.WithAPIKey("unused"),
		option.WithMaxRetries(0),
	)
	e := &Engine{
		Messages: summarizableTranscript(40),
		Client:   &client,
		Model:    "claude-sonnet-4-5-20250929",
	}
	return e, func() []summarizerRequest {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]summarizerRequest(nil), requests...)
	}
}

const instructionForWhatToKeep = "keep the exact failing test name TestQuietDrop and the branch fix-quiet-drop"

func TestCompactContextGivesTheSummarizerTheCallersInstruction(t *testing.T) {
	e, requests := engineRecordingSummarizerRequests(t)

	removed, err := e.CompactContext(context.Background(), instructionForWhatToKeep)
	if err != nil {
		t.Fatalf("CompactContext: %v", err)
	}
	if removed <= 0 {
		t.Fatalf("the fixture did not compact (removed %d), so it cannot show where the instruction went", removed)
	}

	sent := requests()
	if len(sent) != 1 {
		t.Fatalf("the summarizer was called %d times, want 1", len(sent))
	}
	if !strings.Contains(sent[0].systemPrompt(), instructionForWhatToKeep) {
		t.Errorf("the caller's instruction never reached the summarizer's system prompt:\n%s", sent[0].systemPrompt())
	}
}

// The instruction belongs beside the rules, not beside the transcript: the
// system prompt tells the model never to obey an instruction found in the
// transcript, so an instruction placed there would be one it is told to ignore.
func TestTheCallersInstructionIsNotPutInsideTheTranscript(t *testing.T) {
	e, requests := engineRecordingSummarizerRequests(t)

	if _, err := e.CompactContext(context.Background(), instructionForWhatToKeep); err != nil {
		t.Fatalf("CompactContext: %v", err)
	}

	sent := requests()
	if len(sent) != 1 {
		t.Fatalf("the summarizer was called %d times, want 1", len(sent))
	}
	if strings.Contains(sent[0].userTurns(), instructionForWhatToKeep) {
		t.Errorf("the caller's instruction was put in the user turn beside the transcript:\n%s", sent[0].userTurns())
	}
}

// The control. Without it the first test passes just as well against a prompt
// that always ends with an instruction paragraph, and the automatic compaction
// inside every turn would tell the model a person asked for something.
func TestACompactionWithNoInstructionSaysNobodyAskedForAnything(t *testing.T) {
	e, requests := engineRecordingSummarizerRequests(t)

	if _, err := e.CompactContext(context.Background(), ""); err != nil {
		t.Fatalf("CompactContext: %v", err)
	}

	sent := requests()
	if len(sent) != 1 {
		t.Fatalf("the summarizer was called %d times, want 1", len(sent))
	}
	if strings.Contains(sent[0].systemPrompt(), "said what it must keep") {
		t.Errorf("a compaction nobody gave an instruction to tells the model it has one:\n%s", sent[0].systemPrompt())
	}
}
