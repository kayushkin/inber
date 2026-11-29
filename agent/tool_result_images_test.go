package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
)

var redSquare = ToolResultImage{MediaType: "image/png", Base64Data: "cmVk"}

// onePixelPNG is a real PNG, so it passes the check AttachToolResultImage
// makes of an image's bytes; redSquare, whose bytes are the text "red", is
// for tests that never go through that door.
const onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func TestAToolResultsImagesGoAfterItsText(t *testing.T) {
	block := NewToolResultBlockWithImages("call_1", "saved", false, []ToolResultImage{redSquare})
	content := block.OfToolResult.Content
	if len(content) != 2 || content[0].OfText == nil || content[0].OfText.Text != "saved" {
		t.Fatalf("content = %+v", content)
	}
	if content[1].OfImage == nil || content[1].OfImage.Source.OfBase64.Data != "cmVk" || string(content[1].OfImage.Source.OfBase64.MediaType) != "image/png" {
		t.Fatalf("image block = %+v", content[1])
	}
}

// The OpenAI loop keeps its history in Anthropic's form; the images have to
// survive the conversion it makes before every call.
func TestToolResultImagesSurviveTheConversionToOpenAIMessages(t *testing.T) {
	messages := []anthropic.MessageParam{
		anthropic.NewUserMessage(NewToolResultBlockWithImages("call_1", "saved", false, []ToolResultImage{redSquare})),
	}
	converted := ConvertAnthropicMessagesToOpenAI(messages)
	if len(converted) != 1 || converted[0].Role != "tool" || len(converted[0].ToolResultImages) != 1 || converted[0].ToolResultImages[0] != redSquare {
		t.Fatalf("converted = %+v", converted)
	}
}

// Chat completions take only text in a tool message, so the images go in a
// user message straight after the run of tool messages.
func TestChatCompletionsGetToolImagesInAUserMessageAfterTheToolMessages(t *testing.T) {
	messages := chatCompletionMessagesWithToolImages([]OpenAIMessage{
		{Role: "assistant", ToolCalls: []OpenAIToolCall{{ID: "call_1"}, {ID: "call_2"}}},
		{Role: "tool", ToolCallID: "call_1", Content: "saved", ToolResultImages: []ToolResultImage{redSquare}},
		{Role: "tool", ToolCallID: "call_2", Content: "plain"},
	})
	if len(messages) != 4 || messages[3].Role != "user" {
		t.Fatalf("messages = %+v", messages)
	}
	encoded, _ := json.Marshal(messages)
	if strings.Contains(string(encoded), "ToolResultImages") {
		t.Fatal("the internal image field was sent")
	}
	if !strings.Contains(string(encoded), `"image_url":{"url":"data:image/png;base64,cmVk"}`) || !strings.Contains(string(encoded), "call_1") {
		t.Fatalf("user message = %s", encoded)
	}
	if plain := chatCompletionMessagesWithToolImages([]OpenAIMessage{{Role: "tool", Content: "x"}}); len(plain) != 1 {
		t.Fatalf("messages without images changed: %+v", plain)
	}
}

// The subscription's Responses endpoint takes images inside the call's output.
func TestTheResponsesRequestPutsToolImagesInTheFunctionCallOutput(t *testing.T) {
	body, err := responsesRequestFromChatCompletion(OpenAIRequest{Messages: []OpenAIMessage{
		{Role: "tool", ToolCallID: "call_1", Content: "saved", ToolResultImages: []ToolResultImage{redSquare}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(body["input"])
	want := `[{"call_id":"call_1","output":[{"text":"saved","type":"input_text"},{"image_url":"data:image/png;base64,cmVk","type":"input_image"}],"type":"function_call_output"}]`
	if string(encoded) != want {
		t.Fatalf("input\n got %s\nwant %s", encoded, want)
	}
}

// recordingProvider answers from a list and keeps every request it was sent.
type recordingProvider struct {
	responses []*anthropic.Message
	requests  []anthropic.MessageNewParams
}

func (p *recordingProvider) Complete(ctx context.Context, params *anthropic.MessageNewParams) (*anthropic.Message, error) {
	p.requests = append(p.requests, *params)
	return p.responses[len(p.requests)-1], nil
}

func (p *recordingProvider) CompleteStreaming(ctx context.Context, params *anthropic.MessageNewParams) (StreamingResponse, error) {
	return nil, context.Canceled
}

// On the Anthropic path an image a tool attaches goes into its tool_result
// beside the text, which the model reads on the next call.
func TestOnTheAnthropicPathAToolsImageIsInItsToolResult(t *testing.T) {
	provider := &recordingProvider{responses: []*anthropic.Message{
		toolCallResponse(anthropic.Usage{}),
		finalTextResponse(anthropic.Usage{}),
	}}
	a := New(provider, "system")
	a.tools = []Tool{{
		Name: "spin", Description: "draws",
		Run: func(ctx context.Context, input string) (string, error) {
			if _, err := AttachToolResultImage(ctx, ToolResultImage{MediaType: "image/png", Base64Data: onePixelPNG}); err != nil {
				t.Errorf("attach: %v", err)
			}
			return "saved", nil
		},
	}}
	runOneTurn(t, a)

	if len(provider.requests) != 2 {
		t.Fatalf("the turn made %d calls, want 2", len(provider.requests))
	}
	encoded, _ := json.Marshal(provider.requests[1].Messages)
	if !strings.Contains(string(encoded), `"source":{"data":"`+onePixelPNG+`","media_type":"image/png","type":"base64"}`) {
		t.Fatalf("the second call's messages carry no image: %s", encoded)
	}
}

// A provider answers 400 to an image it cannot read, and the image stays in the
// conversation, so every later turn fails the same way. The check at the door
// refuses what no provider takes and attaches nothing.
func TestAttachRefusesAnImageNoProviderTakes(t *testing.T) {
	cases := map[string]ToolResultImage{
		"AVIF bytes labeled PNG": {MediaType: "image/png", Base64Data: "AAAAHGZ0eXBhdmlm"},
		"text labeled PNG":       {MediaType: "image/png", Base64Data: "cmVk"},
		"not base64":             {MediaType: "image/png", Base64Data: "not base64!"},
		"empty":                  {MediaType: "image/png", Base64Data: ""},
	}
	for name, image := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, attached := ToolResultImagesFor(context.Background())
			if _, err := AttachToolResultImage(ctx, image); err == nil {
				t.Fatal("the image was accepted")
			} else if !strings.Contains(err.Error(), `labeled "image/png"`) {
				t.Errorf("error %q does not name the label", err)
			}
			if images := attached(); len(images) != 0 {
				t.Fatalf("attached %+v", images)
			}
		})
	}
}

// The bytes are what the provider reads, so an image providers take goes in
// under the type its bytes are, whatever its label says, and the caller is
// told the label was wrong.
func TestAttachSendsAMislabeledImageUnderTheTypeItsBytesAre(t *testing.T) {
	ctx, attached := ToolResultImagesFor(context.Background())
	relabelNote, err := AttachToolResultImage(ctx, ToolResultImage{MediaType: "image/jpeg", Base64Data: onePixelPNG})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(relabelNote, "image/png") {
		t.Errorf("relabel note = %q, want it to name the type the bytes are", relabelNote)
	}
	images := attached()
	if len(images) != 1 || images[0].MediaType != "image/png" || images[0].Base64Data != onePixelPNG {
		t.Fatalf("attached %+v", images)
	}

	if note, err := AttachToolResultImage(ctx, ToolResultImage{MediaType: "image/png", Base64Data: onePixelPNG}); err != nil || note != "" {
		t.Fatalf("a correctly labeled image: note %q, err %v", note, err)
	}
}

func TestAttachOutsideATurnSaysSo(t *testing.T) {
	if _, err := AttachToolResultImage(context.Background(), ToolResultImage{MediaType: "image/png", Base64Data: onePixelPNG}); !errors.Is(err, ErrNoToolResultImageHolder) {
		t.Fatalf("err = %v, want ErrNoToolResultImageHolder", err)
	}
}
