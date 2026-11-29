package engine

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/kayushkin/inber/agent"
)

// openAIRequestProblem returns why an OpenAI-compatible server would refuse
// this chat-completions request's tool pairing, or "" when it would take it.
// The fake servers in these tests answer a refused request with a 400, as the
// real ones do. They used to take any request, which is how a history whose
// tool calls had no id went unseen: the tool result still named the real id,
// the test read the tool result, and only a real provider refused the second
// request of every tool turn.
//
// The rules, as the chat-completions API applies them:
//   - every tool call an assistant message makes has an id and a function name;
//   - the messages right after that assistant message are tool messages, one
//     answering each of its calls by tool_call_id, before any other message;
//   - a tool message answers a call of the assistant message before it.
func openAIRequestProblem(request agent.OpenAIRequest) string {
	unanswered := map[string]bool{}
	callsAt := -1
	for index, message := range request.Messages {
		if message.Role == "tool" {
			if callsAt < 0 {
				return fmt.Sprintf("messages[%d] is a tool message with no assistant tool call before it", index)
			}
			if !unanswered[message.ToolCallID] {
				return fmt.Sprintf("messages[%d] answers tool_call_id %q, which messages[%d] did not make or another tool message already answered", index, message.ToolCallID, callsAt)
			}
			delete(unanswered, message.ToolCallID)
			continue
		}
		if len(unanswered) > 0 {
			return fmt.Sprintf("messages[%d] made tool calls %s that no tool message answers before messages[%d]", callsAt, sortedKeys(unanswered), index)
		}
		callsAt = -1
		if message.Role != "assistant" || len(message.ToolCalls) == 0 {
			continue
		}
		callsAt = index
		for callIndex, call := range message.ToolCalls {
			if call.ID == "" {
				return fmt.Sprintf("messages[%d].tool_calls[%d] has no id", index, callIndex)
			}
			if call.Function.Name == "" {
				return fmt.Sprintf("messages[%d].tool_calls[%d] has no function name", index, callIndex)
			}
			if unanswered[call.ID] {
				return fmt.Sprintf("messages[%d] makes two tool calls with id %q", index, call.ID)
			}
			unanswered[call.ID] = true
		}
	}
	if len(unanswered) > 0 {
		return fmt.Sprintf("messages[%d] made tool calls %s that the request ends without answering", callsAt, sortedKeys(unanswered))
	}
	return ""
}

func sortedKeys(set map[string]bool) string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return "[" + strings.Join(keys, ", ") + "]"
}

func toolCallMessage(ids ...string) agent.OpenAIMessage {
	message := agent.OpenAIMessage{Role: "assistant"}
	for _, id := range ids {
		message.ToolCalls = append(message.ToolCalls, agent.OpenAIToolCall{
			ID: id, Type: "function", Function: agent.OpenAIFunctionCall{Name: "read_it", Arguments: `{}`},
		})
	}
	return message
}

func toolMessage(id string) agent.OpenAIMessage {
	return agent.OpenAIMessage{Role: "tool", ToolCallID: id, Content: "contents"}
}

// TestOpenAIRequestProblemNamesEachRefusal pins the rules themselves, so that a
// fake server that stops refusing is a failing test and not a quiet one.
func TestOpenAIRequestProblemNamesEachRefusal(t *testing.T) {
	user := agent.OpenAIMessage{Role: "user", Content: "hi"}
	blankID := toolCallMessage("call_1")
	blankID.ToolCalls[0].ID = ""
	blankName := toolCallMessage("call_1")
	blankName.ToolCalls[0].Function.Name = ""

	cases := []struct {
		name     string
		messages []agent.OpenAIMessage
		want     string
	}{
		{"a paired turn", []agent.OpenAIMessage{user, toolCallMessage("call_1", "call_2"), toolMessage("call_2"), toolMessage("call_1"), user}, ""},
		{"no tools at all", []agent.OpenAIMessage{user, {Role: "assistant", Content: "hello"}, user}, ""},
		{"a call with no id", []agent.OpenAIMessage{user, blankID, toolMessage("call_1")}, "has no id"},
		{"a call with no name", []agent.OpenAIMessage{user, blankName, toolMessage("call_1")}, "has no function name"},
		{"an answer to a call nobody made", []agent.OpenAIMessage{user, toolCallMessage("call_1"), toolMessage("call_9")}, `answers tool_call_id "call_9"`},
		{"one call answered twice", []agent.OpenAIMessage{user, toolCallMessage("call_1"), toolMessage("call_1"), toolMessage("call_1")}, `answers tool_call_id "call_1"`},
		{"a tool message with no call before it", []agent.OpenAIMessage{user, toolMessage("call_1")}, "no assistant tool call before it"},
		{"a call left open by the next message", []agent.OpenAIMessage{user, toolCallMessage("call_1", "call_2"), toolMessage("call_1"), user}, "[call_2] that no tool message answers before messages[3]"},
		{"a call left open at the end", []agent.OpenAIMessage{user, toolCallMessage("call_1")}, "ends without answering"},
		{"two calls with one id", []agent.OpenAIMessage{user, toolCallMessage("call_1", "call_1")}, `two tool calls with id "call_1"`},
		{"an answer to an earlier turn's call", []agent.OpenAIMessage{user, toolCallMessage("call_1"), toolMessage("call_1"), user, toolMessage("call_1")}, "no assistant tool call before it"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := openAIRequestProblem(agent.OpenAIRequest{Messages: testCase.messages})
			if testCase.want == "" {
				if got != "" {
					t.Fatalf("refused a request a real server takes: %s", got)
				}
				return
			}
			if !strings.Contains(got, testCase.want) {
				t.Fatalf("problem = %q, want it to contain %q", got, testCase.want)
			}
		})
	}
}
