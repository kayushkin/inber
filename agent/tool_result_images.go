package agent

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/anthropics/anthropic-sdk-go"
)

// A tool returns text, and some tools also produce images the model should
// see: an MCP server's image content (the bridge's generate_image returns a
// preview of the picture it made). The images travel beside the text rather
// than through Tool.Run's return value, so every wrapper a tool passes
// through (rooting, output truncation, caching) stays as it is: the turn
// loops give each call a holder in its context, a tool attaches its images
// to it, and the loop puts them into the call's tool_result after the text.

// ToolResultImage is one image a tool call returned, base64-encoded.
type ToolResultImage struct {
	MediaType  string
	Base64Data string
}

type toolResultImagesKey struct{}

// toolResultImages holds the images one tool call attached.
type toolResultImages struct {
	mu     sync.Mutex
	images []ToolResultImage
}

// withToolResultImages gives one tool call a holder for its images.
func withToolResultImages(ctx context.Context) (context.Context, *toolResultImages) {
	holder := &toolResultImages{}
	return context.WithValue(ctx, toolResultImagesKey{}, holder), holder
}

// ErrNoToolResultImageHolder is AttachToolResultImage's answer when ctx
// carries no holder: the tool ran outside a turn loop, so no model will see
// the image.
var ErrNoToolResultImageHolder = errors.New("no turn is waiting for this call's images")

// providerImageMediaTypes are the image types every provider inber talks to
// accepts in a request: Anthropic takes exactly these four, and OpenAI's
// endpoints take the same four (a GIF only when it is not animated, which
// this check does not look at).
var providerImageMediaTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

// checkToolResultImage reads an image's type from its bytes, because a
// provider answers 400 to an image whose bytes it cannot read or whose label
// does not match them, and the 400 repeats on every later turn: the image
// stays in the conversation. It refuses data that is not base64 and bytes of
// a type no provider takes. A label that disagrees with bytes of a type
// providers do take is replaced by the type the bytes are, and the returned
// note says so.
func checkToolResultImage(image ToolResultImage) (checked ToolResultImage, relabelNote string, err error) {
	decoded, err := base64.StdEncoding.DecodeString(image.Base64Data)
	if err != nil {
		return ToolResultImage{}, "", fmt.Errorf("the image labeled %q is not valid base64: %w", image.MediaType, err)
	}
	bytesType := http.DetectContentType(decoded)
	if !providerImageMediaTypes[bytesType] {
		return ToolResultImage{}, "", fmt.Errorf("the image labeled %q is %s by its bytes, and providers take only PNG, JPEG, GIF and WebP", image.MediaType, bytesType)
	}
	if bytesType != image.MediaType {
		relabelNote = fmt.Sprintf("the image labeled %q is %s by its bytes, so it is sent as %s", image.MediaType, bytesType, bytesType)
	}
	return ToolResultImage{MediaType: bytesType, Base64Data: image.Base64Data}, relabelNote, nil
}

// AttachToolResultImage checks an image (checkToolResultImage) and adds it to
// the tool result of the call ctx belongs to. It is the one door a tool's
// image enters the conversation by, so the check lives here. It returns
// ErrNoToolResultImageHolder when ctx carries no holder, and the refusal when
// the image fails the check; either way nothing is attached, and the caller
// should tell the model the image went nowhere. relabelNote is not empty when
// the image went in under the type its bytes are rather than its label.
func AttachToolResultImage(ctx context.Context, image ToolResultImage) (relabelNote string, err error) {
	holder, ok := ctx.Value(toolResultImagesKey{}).(*toolResultImages)
	if !ok {
		return "", ErrNoToolResultImageHolder
	}
	checked, relabelNote, err := checkToolResultImage(image)
	if err != nil {
		return "", err
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	holder.images = append(holder.images, checked)
	return relabelNote, nil
}

func (h *toolResultImages) attached() []ToolResultImage {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]ToolResultImage(nil), h.images...)
}

// NewToolResultBlockWithImages is anthropic.NewToolResultBlock with the
// call's images after its text.
func NewToolResultBlockWithImages(toolUseID, text string, isError bool, images []ToolResultImage) anthropic.ContentBlockParamUnion {
	block := anthropic.NewToolResultBlock(toolUseID, text, isError)
	for _, image := range images {
		block.OfToolResult.Content = append(block.OfToolResult.Content, anthropic.ToolResultBlockParamContentUnion{
			OfImage: &anthropic.ImageBlockParam{Source: anthropic.ImageBlockParamSourceUnion{
				OfBase64: &anthropic.Base64ImageSourceParam{
					Data:      image.Base64Data,
					MediaType: anthropic.Base64ImageSourceMediaType(image.MediaType),
				},
			}},
		})
	}
	return block
}

// ToolResultImagesFor gives a tool call outside this package (the OpenAI turn
// loop in engine) a holder, and returns a function that reads what the call
// attached.
func ToolResultImagesFor(ctx context.Context) (context.Context, func() []ToolResultImage) {
	callCtx, holder := withToolResultImages(ctx)
	return callCtx, holder.attached
}
