package claude

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/truelogics/engineering-review/internal/domain"
	"github.com/truelogics/engineering-review/internal/provider"
)

func TestNewRequiresAPIKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	_, err := New(Config{})
	if err == nil {
		t.Fatal("New: want an error when no API key is configured anywhere")
	}
	if !provider.IsProviderError(err) || provider.KindOf(err) != provider.ErrKindAuth {
		t.Fatalf("New: err = %v, want a provider.Error{Kind: ErrKindAuth}", err)
	}
}

func TestNewReadsAPIKeyFromEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	p, err := New(Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.cfg.APIKey != "test-key" {
		t.Fatalf("cfg.APIKey = %q, want it read from ANTHROPIC_API_KEY", p.cfg.APIKey)
	}
}

// TestCompleteSendsExpectedRequestAndParsesResponse exercises the real
// HTTP client code path (request construction, header setting, response
// parsing) against a real net/http/httptest.Server — not a real
// Anthropic endpoint, but a real server exercising real net/http
// serialization, matching this project's practice of testing behavior
// rather than mocking it.
func TestCompleteSendsExpectedRequestAndParsesResponse(t *testing.T) {
	var gotBody requestBody
	var gotRaw map[string]any
	var gotHeaders http.Header

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("server: read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Fatalf("server: decode request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotRaw); err != nil {
			t.Fatalf("server: decode request body as map: %v", err)
		}
		resp := responseBody{Content: []contentBlock{{Type: "text", Text: `{"findings":[]}`}}}
		resp.Usage.InputTokens = 42
		resp.Usage.OutputTokens = 7
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	p, err := New(Config{APIKey: "test-key", BaseURL: server.URL})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	completion, err := p.Complete(context.Background(), domain.Prompt{Text: "review this diff"})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if completion.Text != `{"findings":[]}` {
		t.Errorf("completion.Text = %q, want the response's text content", completion.Text)
	}
	if completion.Usage.InputTokens != 42 || completion.Usage.OutputTokens != 7 {
		t.Errorf("completion.Usage = %+v, want {42 7}", completion.Usage)
	}
	if gotBody.Temperature != nil {
		t.Errorf("request Temperature = %v, want nil (omitted)", *gotBody.Temperature)
	}
	if _, present := gotRaw["temperature"]; present {
		t.Error("request JSON contains a \"temperature\" key — Sprint 5 M1 found some models reject the request outright when it's present at all, even as 0")
	}
	if len(gotBody.Messages) != 1 || gotBody.Messages[0].Content != "review this diff" {
		t.Errorf("request Messages = %+v, want the Prompt text as the one user message", gotBody.Messages)
	}
	if gotHeaders.Get("x-api-key") != "test-key" {
		t.Errorf("x-api-key header = %q, want %q", gotHeaders.Get("x-api-key"), "test-key")
	}
	if gotHeaders.Get("anthropic-version") == "" {
		t.Error("anthropic-version header not set")
	}
}

// TestFindingSchemaRequestsEvidence locks in Sprint 6 Milestone 2's
// output contract: every finding's schema must ask for an evidence
// array shaped {document, excerpt} — Validator (internal/validator)
// decodes exactly this shape into rawFinding.Evidence.
func TestFindingSchemaRequestsEvidence(t *testing.T) {
	findingProps := findingSchema["properties"].(map[string]any)["findings"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	evidence, ok := findingProps["evidence"].(map[string]any)
	if !ok {
		t.Fatal("findingSchema: findings[].evidence not defined")
	}
	items := evidence["items"].(map[string]any)
	props := items["properties"].(map[string]any)
	for _, want := range []string{"document", "excerpt"} {
		if _, ok := props[want]; !ok {
			t.Errorf("findingSchema: findings[].evidence[].%s not defined", want)
		}
	}
	topRequired := findingSchema["properties"].(map[string]any)["findings"].(map[string]any)["items"].(map[string]any)["required"].([]string)
	found := false
	for _, r := range topRequired {
		if r == "evidence" {
			found = true
		}
	}
	if !found {
		t.Error(`findingSchema: findings[].required does not include "evidence"`)
	}
}

func TestCompleteClassifiesRateLimitAsRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		json.NewEncoder(w).Encode(errorBody{Error: struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}{Type: "rate_limit_error", Message: "slow down"}})
	}))
	defer server.Close()

	p, err := New(Config{APIKey: "test-key", BaseURL: server.URL})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = p.Complete(context.Background(), domain.Prompt{Text: "x"})
	if err == nil {
		t.Fatal("Complete: want an error on HTTP 429")
	}
	if provider.KindOf(err) != provider.ErrKindRateLimit {
		t.Fatalf("KindOf(err) = %v, want ErrKindRateLimit", provider.KindOf(err))
	}
}

func TestCompleteClassifiesInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer server.Close()

	p, err := New(Config{APIKey: "test-key", BaseURL: server.URL})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = p.Complete(context.Background(), domain.Prompt{Text: "x"})
	if err == nil {
		t.Fatal("Complete: want an error on an unparseable response")
	}
	if provider.KindOf(err) != provider.ErrKindInvalidResponse {
		t.Fatalf("KindOf(err) = %v, want ErrKindInvalidResponse", provider.KindOf(err))
	}
	if !strings.Contains(err.Error(), "decode response") {
		t.Errorf("err = %v, want it to mention decoding the response", err)
	}
}
