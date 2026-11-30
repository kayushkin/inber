package llmbridgeclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "inber-server.env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheTokenFileGivesTheServicePrincipalTokenLine(t *testing.T) {
	path := writeFile(t, "# written by the landing\nLLM_BRIDGE_URL=http://127.0.0.1:8160\nLLM_BRIDGE_SERVICE_PRINCIPAL_TOKEN=token-from-the-file\n")
	token, err := ReadServicePrincipalTokenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if token != "token-from-the-file" {
		t.Errorf("token = %q", token)
	}
}

func TestATokenFileWithoutAUsableTokenIsAnErrorThatHoldsNoSecret(t *testing.T) {
	for name, content := range map[string]string{
		"no line":     "LLM_BRIDGE_URL=http://127.0.0.1:8160\nOTHER_SECRET=do-not-print\n",
		"empty value": "LLM_BRIDGE_SERVICE_PRINCIPAL_TOKEN=\nOTHER_SECRET=do-not-print\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ReadServicePrincipalTokenFile(writeFile(t, content))
			if err == nil {
				t.Fatal("want an error")
			}
			if strings.Contains(err.Error(), "do-not-print") {
				t.Errorf("the error printed the file's contents: %v", err)
			}
		})
	}
	if _, err := ReadServicePrincipalTokenFile(filepath.Join(t.TempDir(), "missing.env")); err == nil {
		t.Error("a missing file gave no error")
	}
}

func TestNewRefusesABadAddressOrAnEmptyToken(t *testing.T) {
	for _, address := range []string{"", "127.0.0.1:8160", "ftp://host", "http://"} {
		if _, err := New(address, "token"); err == nil {
			t.Errorf("New(%q) gave no error", address)
		}
	}
	if _, err := New("http://127.0.0.1:8160", ""); err == nil {
		t.Error("New with an empty token gave no error")
	}
}

func TestEveryCallCarriesTheBearerAndAnErrorAnswerIsAResponseError(t *testing.T) {
	var sawAuthorization, sawQuery, sawBody string
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuthorization = r.Header.Get("Authorization")
		sawQuery = r.URL.RawQuery
		switch r.URL.Path {
		case "/ok":
			if r.Method == http.MethodPost {
				body := make([]byte, r.ContentLength)
				r.Body.Read(body)
				sawBody = string(body)
			}
			w.Write([]byte(`{"answer":42}`))
		default:
			http.Error(w, `{"error":"agent not found: x"}`, http.StatusNotFound)
		}
	}))
	defer bridge.Close()

	client, err := New(bridge.URL+"/", "the-token")
	if err != nil {
		t.Fatal(err)
	}
	var answer struct{ Answer int }
	if err := client.GetJSON(context.Background(), "/ok", url.Values{"harness": {"inber"}}, &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Answer != 42 || sawAuthorization != "Bearer the-token" || sawQuery != "harness=inber" {
		t.Errorf("answer %d, Authorization %q, query %q", answer.Answer, sawAuthorization, sawQuery)
	}
	if err := client.PostJSON(context.Background(), "/ok", map[string]int{"n": 1}, nil); err != nil {
		t.Fatal(err)
	}
	if sawBody != `{"n":1}` {
		t.Errorf("POST body = %q", sawBody)
	}

	err = client.GetJSON(context.Background(), "/missing", nil, &answer)
	var refused *ResponseError
	if !errors.As(err, &refused) || refused.StatusCode != http.StatusNotFound {
		t.Fatalf("a 404 gave %v", err)
	}
	if strings.Contains(err.Error(), "the-token") {
		t.Errorf("the error printed the token: %v", err)
	}
}
