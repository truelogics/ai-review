// Package fake implements engine.Provider deterministically — no LLM,
// no network call. RFC-0002 Rollout step 0: prove the full pipeline
// (every contract, every data flow, every API boundary) before any real
// Provider's variability enters the picture.
package fake

import (
	"context"

	"github.com/truelogics/engineering-review/internal/domain"
)

// Provider always returns the same fixed, structured Completion,
// regardless of Prompt content. Its one Finding cites two References:
// one path ("README.md") realistic end-to-end tests keep real, and one
// deliberately fake path — proving Validator actually drops references
// that don't match real AI Memory/diff paths, not just ones that happen
// to be well-formed. Also exercises every RFC-0001 Version 0.3 field
// (Summary, Confidence, Suggestions, Questions), not just Findings.
type Provider struct{}

// New returns a Provider.
func New() *Provider {
	return &Provider{}
}

const fixedCompletion = `{"summary":"One warning found: a logging concern in the reviewed change.","findings":[{"severity":"warning","category":"style","file":"README.md","line":1,"message":"Fake finding for pipeline validation — FakeProvider is deterministic, not a real reviewer.","confidence":"high","suggestion":"Replace FakeProvider with a real Provider once the pipeline is proven (RFC-0002 Rollout).","references":[{"path":"README.md","score":0.9},{"path":"nonexistent/DOES_NOT_EXIST.md","score":0.5}]}],"suggestions":["Consider adding a benchmark case for this scenario once review-benchmarks exists."],"questions":["Is FakeProvider meant to stay in the codebase permanently as a test fixture?"]}`

// Complete implements engine.Provider.
func (p *Provider) Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error) {
	return domain.Completion{
		Text:  fixedCompletion,
		Usage: domain.Usage{InputTokens: len(prompt.Text) / 4, OutputTokens: len(fixedCompletion) / 4},
	}, nil
}
