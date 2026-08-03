// Package fake implements engine.Provider deterministically — no LLM,
// no network call. RFC-0002 Rollout step 0: prove the full pipeline
// (every contract, every data flow, every API boundary) before any real
// Provider's variability enters the picture.
package fake

import (
	"context"

	"github.com/truelogics/ai-review/internal/domain"
)

// Provider always returns the same fixed, structured Completion,
// regardless of Prompt content. Its one Finding cites two References:
// one path ("README.md") realistic end-to-end tests keep real, and one
// deliberately fake path — proving Validator actually drops references
// that don't match real AI Memory/diff paths, not just ones that happen
// to be well-formed.
type Provider struct{}

// New returns a Provider.
func New() *Provider {
	return &Provider{}
}

const fixedCompletion = `{"findings":[{"severity":"warning","category":"style","file":"README.md","line":1,"message":"Fake finding for pipeline validation — FakeProvider is deterministic, not a real reviewer.","suggestion":"Replace FakeProvider with a real Provider once the pipeline is proven (RFC-0002 Rollout).","references":[{"path":"README.md","score":0.9},{"path":"nonexistent/DOES_NOT_EXIST.md","score":0.5}]}]}`

// Complete implements engine.Provider.
func (p *Provider) Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error) {
	return domain.Completion{
		Text:  fixedCompletion,
		Usage: domain.Usage{InputTokens: len(prompt.Text) / 4, OutputTokens: len(fixedCompletion) / 4},
	}, nil
}
