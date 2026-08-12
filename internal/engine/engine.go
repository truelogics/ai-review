// Package engine holds the Engineering Review Engine's public
// contracts — interfaces only (RFC-0001 Section 8), mirroring AI
// Memory's internal/kernel convention: domain is data, engine is
// behavior. Implementations live in sibling internal/ packages
// (internal/target, internal/taskbuilder, internal/promptbuilder,
// internal/provider/fake, internal/validator, internal/formatter/
// markdown, internal/reviewer).
package engine

import (
	"context"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/domain"
)

// ReviewTargetProvider resolves a ReviewTarget into a Diff. Git is one
// implementation; a GitHub/GitLab/Bitbucket-backed provider (needed
// once PullRequestTarget means more than a marker type) is another.
// This is the one seam where the engine could depend on a specific
// version-control system — and the reason it never has to: Reviewer
// depends on this interface, never on git or a host API directly.
type ReviewTargetProvider interface {
	Resolve(ctx context.Context, target domain.ReviewTarget) (domain.Diff, error)
}

// TaskBuilder normalizes a Diff into a ReviewTask — the one shape every
// stage downstream depends on, regardless of which ReviewTarget or
// ReviewTargetProvider produced the Diff. v1's implementation is
// deterministic (RFC-0002): no second LLM call to build a task.
type TaskBuilder interface {
	Build(ctx context.Context, diff domain.Diff) (domain.ReviewTask, error)
}

// ContextProvider is the one AI Memory operation the engine needs — the
// subset of *memory.Memory's method set Reviewer depends on, kept
// narrow so Reviewer never needs the rest of pkg/memory (Index, Sync,
// AddRepository, Search are not this engine's concern; RFC-0002 assumes
// the workspace is already indexed).
//
// ContextFor rather than Context: the diff's changed paths let AI Memory
// scope the Rules section to the rules that actually govern those files
// (ai-memory RFC-0005). Without them, a review of Go files can be handed
// a TypeScript rule — which is exactly what the first review that ever
// retrieved an engineering rule was handed.
type ContextProvider interface {
	ContextFor(ctx context.Context, task string, opts memory.ContextOptions) (memory.ContextPackage, error)
}

// PromptBuilder turns a Context Package into a Provider-ready Prompt —
// owns section structure and token-budget trimming (RFC-0002).
// Swappable independently of Provider: changing how a prompt is built
// shouldn't require changing which model answers it, or vice versa.
type PromptBuilder interface {
	Build(ctx context.Context, pkg memory.ContextPackage, diff domain.Diff) (domain.Prompt, error)
}

// Provider is one LLM backend. Claude, GPT, Gemini, Ollama, and
// FakeProvider (the Architecture Validation milestone, RFC-0002
// Rollout step 0) are all implementations of this same shape.
type Provider interface {
	Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error)
}

// Validator checks a Provider's raw Completion against what AI Memory
// and the diff actually contained, before it becomes a trusted Review —
// today, that every Finding.Reference points at a real path (RFC-0002's
// anti-hallucination layer). Later checks (line numbers, rule ids) are
// new logic inside a Validator implementation, not changes to Provider
// or Formatter.
type Validator interface {
	Validate(ctx context.Context, raw domain.Completion, pkg memory.ContextPackage, diff domain.Diff) (domain.Review, error)
}

// Formatter renders a Review into one output shape. v1 ships exactly
// one implementation (Markdown); a second (GitHub comments, SARIF,
// JSON) is a new Formatter, not a change to Reviewer, Provider, or
// PromptBuilder.
type Formatter interface {
	Format(ctx context.Context, review domain.Review) ([]byte, error)
}

// Reviewer runs one review end to end, from a ReviewTarget to a
// finished ReviewSession. The engine's single entry point — a frontend
// calls this and nothing beneath it.
type Reviewer interface {
	Review(ctx context.Context, target domain.ReviewTarget) (domain.ReviewSession, error)
}
