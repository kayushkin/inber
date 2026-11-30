// Package llmbridgeclient calls llm-bridge-server's routes for the stores it
// took in: agent-store at /agents and /configs, model-store at /models/api/,
// and the scheduler at /scheduler/. inber-server reaches those stores through
// it when INBER_LLM_BRIDGE_URL is set, instead of opening their SQLite files.
//
// It calls as a service principal: the bridge issues the principal a token,
// the landing writes it to a file, and every request carries it as
// "Authorization: Bearer <token>". The token never appears in an error.
package llmbridgeclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ServicePrincipalTokenVariable is the line in the token file that carries the
// service principal's token, as `LLM_BRIDGE_SERVICE_PRINCIPAL_TOKEN=<token>`.
const ServicePrincipalTokenVariable = "LLM_BRIDGE_SERVICE_PRINCIPAL_TOKEN"

// requestTimeout bounds one call. The routes inber calls answer from the
// bridge's own database, so a call that takes longer is a bridge in trouble.
const requestTimeout = 30 * time.Second

// Client calls one llm-bridge-server as one service principal.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// New returns a client for the bridge at baseURL (scheme and host, with or
// without a trailing slash) that sends token on every request.
func New(baseURL, token string) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("llm-bridge address %q: %w", baseURL, err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("llm-bridge address %q: want http:// or https:// and a host", baseURL)
	}
	if token == "" {
		return nil, fmt.Errorf("llm-bridge address %q is set but the token is empty", baseURL)
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		httpClient: &http.Client{Timeout: requestTimeout},
	}, nil
}

// ReadServicePrincipalTokenFile returns the token on the file's
// LLM_BRIDGE_SERVICE_PRINCIPAL_TOKEN line. A missing file, a missing line or
// an empty value is an error; the error never holds the file's contents.
func ReadServicePrincipalTokenFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read llm-bridge token file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) != ServicePrincipalTokenVariable {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" {
			return "", fmt.Errorf("llm-bridge token file %s: %s is empty", path, ServicePrincipalTokenVariable)
		}
		return value, nil
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("read llm-bridge token file %s: %w", path, err)
	}
	return "", fmt.Errorf("llm-bridge token file %s has no %s line", path, ServicePrincipalTokenVariable)
}

// BaseURL is the bridge's address, with no trailing slash.
func (c *Client) BaseURL() string { return c.baseURL }

// Token is the bearer the client sends. It exists for the one caller that
// builds its own requests to a bridge route: the scheduler tool.
func (c *Client) Token() string { return c.token }

// ResponseError is a bridge answer outside 2xx.
type ResponseError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("llm-bridge %s %s answered %d: %s", e.Method, e.Path, e.StatusCode, strings.TrimSpace(e.Body))
}

// GetJSON GETs path (with query, which may be nil) and decodes the answer into out.
func (c *Client) GetJSON(ctx context.Context, path string, query url.Values, out any) error {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return c.do(ctx, http.MethodGet, path, nil, out)
}

// PostJSON POSTs body as JSON to path and decodes the answer into out, which
// may be nil to discard it.
func (c *Client) PostJSON(ctx context.Context, path string, body, out any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode llm-bridge POST %s: %w", path, err)
	}
	return c.do(ctx, http.MethodPost, path, encoded, out)
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, out any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("llm-bridge %s %s: %w", method, path, err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("llm-bridge %s %s: %w", method, path, err)
	}
	defer response.Body.Close()

	answer, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("llm-bridge %s %s: read answer: %w", method, path, err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &ResponseError{Method: method, Path: path, StatusCode: response.StatusCode, Body: string(answer)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("llm-bridge %s %s: decode answer: %w", method, path, err)
	}
	return nil
}
