// Package claude implements engine.Provider against Anthropic's
// Messages API — the first real Provider (RFC-0003, Sprint 4 Milestone
// 1). Vendor-specific by design: nothing here is referenced by
// RFC-0001/0002/0003, which stay backend-agnostic.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/truelogics/engineering-review/internal/domain"
	"github.com/truelogics/engineering-review/internal/provider"
)

const (
	defaultBaseURL    = "https://api.anthropic.com"
	defaultModel      = "claude-sonnet-5"
	defaultMaxTokens  = 4096
	anthropicVersion  = "2023-06-01"
	apiKeyEnvVariable = "ANTHROPIC_API_KEY"
)

// Config configures a Provider. APIKey, if empty, is read from
// ANTHROPIC_API_KEY at New (RFC-0003: credentials come from an
// environment variable, not a config file, in v1).
type Config struct {
	APIKey     string
	BaseURL    string // defaults to Anthropic's public API
	Model      string
	MaxTokens  int
	HTTPClient *http.Client // defaults to http.DefaultClient; injectable for tests
}

// Provider implements engine.Provider.
type Provider struct {
	cfg Config
}

// New validates cfg (reading APIKey from ANTHROPIC_API_KEY if unset)
// and returns a Provider, or a *provider.Error{Kind: ErrKindAuth} if no
// credential is available anywhere — RFC-0003's error model applies
// even to construction failures, not just Complete calls.
func New(cfg Config) (*Provider, error) {
	if cfg.APIKey == "" {
		cfg.APIKey = os.Getenv(apiKeyEnvVariable)
	}
	if cfg.APIKey == "" {
		return nil, &provider.Error{
			Kind: provider.ErrKindAuth,
			Err:  fmt.Errorf("claude: no API key: set %s", apiKeyEnvVariable),
		}
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	if cfg.MaxTokens <= 0 {
		cfg.MaxTokens = defaultMaxTokens
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	return &Provider{cfg: cfg}, nil
}

type requestBody struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Messages  []message `json:"messages"`
	// Temperature is omitted entirely (not sent as 0), not adjustable.
	// Confirmed against the live API (Sprint 5 M1): some models reject
	// the request outright ("temperature is deprecated for this
	// model") rather than accepting 0 as a value. RFC-0002's
	// "temperature 0 for reproducibility" is unreachable for those
	// models regardless — reproducibility stays a best-effort claim, now
	// for a second reason beyond model-version drift (RFC-0002
	// Trade-offs).
	Temperature *float64 `json:"temperature,omitempty"`
	// OutputConfig requests structured output matching Validator's exact
	// schema (Sprint 5 M1 finding: a prose "respond with JSON" instruction
	// alone let the model wrap its answer in markdown code fences,
	// producing a raw.Text Validator couldn't parse — output_config.format
	// makes the shape a guarantee, not a request. RFC-0003: this is the
	// claude Provider's own choice of "how a backend gets there," not a
	// change to Validator's contract).
	OutputConfig outputConfig `json:"output_config"`
}

type outputConfig struct {
	Format outputFormat `json:"format"`
}

type outputFormat struct {
	Type   string         `json:"type"`
	Schema map[string]any `json:"schema"`
}

// findingSchema mirrors validator.rawFinding/rawReference exactly — keep
// the two in sync if either changes.
var findingSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"summary": map[string]any{"type": "string"},
		"findings": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"severity":   map[string]any{"type": "string", "enum": []string{"error", "warning", "info"}},
					"category":   map[string]any{"type": "string", "enum": []string{"architecture", "security", "style", "correctness"}},
					"file":       map[string]any{"type": "string"},
					"line":       map[string]any{"type": "integer"},
					"message":    map[string]any{"type": "string"},
					"confidence": map[string]any{"type": "string", "enum": []string{"high", "medium", "low"}},
					"suggestion": map[string]any{"type": "string"},
					"references": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"path":  map[string]any{"type": "string"},
								"score": map[string]any{"type": "number"},
							},
							"required":             []string{"path", "score"},
							"additionalProperties": false,
						},
					},
					// evidence asks for document+excerpt only — never
					// section or confidence, both of which Validator
					// alone determines (Sprint 6 Milestone 2): section
					// because nothing in the prompt gives the model
					// heading data to quote in the first place, and
					// confidence because "is this excerpt genuinely
					// present" isn't something the model can self-report,
					// only something Validator can verify.
					"evidence": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"document": map[string]any{"type": "string"},
								"excerpt":  map[string]any{"type": "string"},
							},
							"required":             []string{"document", "excerpt"},
							"additionalProperties": false,
						},
					},
				},
				"required":             []string{"severity", "category", "file", "line", "message", "confidence", "suggestion", "references", "evidence"},
				"additionalProperties": false,
			},
		},
		"suggestions": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"questions":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	},
	"required":             []string{"summary", "findings", "suggestions", "questions"},
	"additionalProperties": false,
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseBody struct {
	Content []contentBlock `json:"content"`
	Usage   struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type errorBody struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// Complete implements engine.Provider. Does not send a temperature —
// RFC-0002's "temperature 0 for reproducibility" turned out to be
// unreachable against the live API for some models, which reject the
// parameter outright rather than accepting 0 (Sprint 5 M1 finding; see
// requestBody.Temperature). RFC-0003: respects ctx's deadline/
// cancellation, imposes no default timeout of its own.
func (p *Provider) Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error) {
	payload, err := json.Marshal(requestBody{
		Model:        p.cfg.Model,
		MaxTokens:    p.cfg.MaxTokens,
		Messages:     []message{{Role: "user", Content: prompt.Text}},
		OutputConfig: outputConfig{Format: outputFormat{Type: "json_schema", Schema: findingSchema}},
	})
	if err != nil {
		return domain.Completion{}, &provider.Error{Kind: provider.ErrKindUnknown, Err: fmt.Errorf("claude: encode request: %w", err)}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return domain.Completion{}, &provider.Error{Kind: provider.ErrKindUnknown, Err: fmt.Errorf("claude: build request: %w", err)}
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", p.cfg.APIKey)
	req.Header.Set("anthropic-version", anthropicVersion)

	resp, err := p.cfg.HTTPClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return domain.Completion{}, &provider.Error{Kind: provider.ErrKindTimeout, Err: err}
		}
		return domain.Completion{}, &provider.Error{Kind: provider.ErrKindUnknown, Err: err}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.Completion{}, &provider.Error{Kind: provider.ErrKindUnknown, Err: fmt.Errorf("claude: read response: %w", err)}
	}

	if resp.StatusCode != http.StatusOK {
		return domain.Completion{}, &provider.Error{Kind: classifyStatus(resp.StatusCode, raw), Err: fmt.Errorf("claude: %s: %s", resp.Status, raw)}
	}

	var out responseBody
	if err := json.Unmarshal(raw, &out); err != nil {
		return domain.Completion{}, &provider.Error{Kind: provider.ErrKindInvalidResponse, Err: fmt.Errorf("claude: decode response: %w", err)}
	}

	var text string
	for _, block := range out.Content {
		if block.Type == "text" {
			text += block.Text
		}
	}
	if text == "" {
		return domain.Completion{}, &provider.Error{Kind: provider.ErrKindInvalidResponse, Err: fmt.Errorf("claude: response had no text content")}
	}

	return domain.Completion{
		Text: text,
		Usage: domain.Usage{
			InputTokens:  out.Usage.InputTokens,
			OutputTokens: out.Usage.OutputTokens,
		},
	}, nil
}

func classifyStatus(status int, body []byte) provider.ErrorKind {
	var eb errorBody
	_ = json.Unmarshal(body, &eb)
	switch eb.Error.Type {
	case "rate_limit_error":
		return provider.ErrKindRateLimit
	case "authentication_error", "permission_error":
		return provider.ErrKindAuth
	}
	switch status {
	case http.StatusTooManyRequests:
		return provider.ErrKindRateLimit
	case http.StatusUnauthorized, http.StatusForbidden:
		return provider.ErrKindAuth
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return provider.ErrKindTimeout
	}
	return provider.ErrKindUnknown
}
