package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// gzippedServer answers every request with status and body, gzip-compressed,
// so the bytes on the wire are far fewer than the bytes the body yields.
func gzippedServer(t *testing.T, status int, body []byte) *httptest.Server {
	t.Helper()
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Encoding", "gzip")
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(status)
		_, _ = response.Write(compressed.Bytes())
	}))
	t.Cleanup(server.Close)
	return server
}

func oversizedBody() []byte {
	return bytes.Repeat([]byte(" "), maxProviderResponseBodyBytes+1)
}

func TestAnOversizedSuccessfulResponseFailsInsteadOfBeingBuffered(t *testing.T) {
	server := gzippedServer(t, http.StatusOK, oversizedBody())
	client := NewOpenAIClient(server.URL, "test-key", "test-model")

	_, err := client.ChatCompletion(context.Background(), OpenAIRequest{})
	if !errors.Is(err, ErrProviderResponseTooLarge) {
		t.Fatalf("a 200 whose decompressed body is over the limit returned %v, want ErrProviderResponseTooLarge", err)
	}
}

// The error path is the one a gateway's HTML error page takes, and before the
// limit its whole body became the error string.
func TestAnOversizedErrorResponseFailsWithItsStatusAndNotItsBody(t *testing.T) {
	server := gzippedServer(t, http.StatusBadGateway, oversizedBody())
	client := NewOpenAIClient(server.URL, "test-key", "test-model")

	_, err := client.ChatCompletion(context.Background(), OpenAIRequest{})
	if !errors.Is(err, ErrProviderResponseTooLarge) {
		t.Fatalf("a 502 whose decompressed body is over the limit returned an error of %d bytes, want ErrProviderResponseTooLarge", len(err.Error()))
	}
	if !strings.Contains(err.Error(), "status 502") {
		t.Fatalf("error %q does not name the status", err)
	}
	if len(err.Error()) > 1024 {
		t.Fatalf("error is %d bytes; it should name the limit, not carry the body", len(err.Error()))
	}
}

func TestAResponseUnderTheLimitIsStillParsed(t *testing.T) {
	server := gzippedServer(t, http.StatusOK, []byte(`{"choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`))
	client := NewOpenAIClient(server.URL, "test-key", "test-model")

	response, err := client.ChatCompletion(context.Background(), OpenAIRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Choices) != 1 {
		t.Fatalf("got %d choices, want 1", len(response.Choices))
	}
}

func TestAnErrorResponseUnderTheLimitStillCarriesItsBody(t *testing.T) {
	server := gzippedServer(t, http.StatusTooManyRequests, []byte(`{"error":"rate limited"}`))
	client := NewOpenAIClient(server.URL, "test-key", "test-model")

	_, err := client.ChatCompletion(context.Background(), OpenAIRequest{})
	if err == nil || !strings.Contains(err.Error(), "API error 429") || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("got %v, want the 429 and its body", err)
	}
}

func TestReadProviderResponseBodyAcceptsExactlyTheLimit(t *testing.T) {
	data, err := readProviderResponseBody(strings.NewReader("12345"), 5)
	if err != nil || string(data) != "12345" {
		t.Fatalf("a body of exactly the limit returned %q, %v", data, err)
	}
	if _, err := readProviderResponseBody(strings.NewReader("123456"), 5); !errors.Is(err, ErrProviderResponseTooLarge) {
		t.Fatalf("a body one byte over the limit returned %v, want ErrProviderResponseTooLarge", err)
	}
}
