// Package reviewer implements engine.Reviewer: runs the runtime
// lifecycle RFC-0002 specifies — Resolve Target -> Collect Diff ->
// Build Task -> Load Context -> Build Prompt -> Call Provider ->
// Validate -> Format — building up one domain.ReviewSession.
package reviewer

import (
	"context"
	"errors"
	"fmt"

	"github.com/truelogics/ai-review/internal/domain"
	"github.com/truelogics/ai-review/internal/engine"
)

// ErrNothingToReview is returned when the resolved Diff is empty —
// RFC-0002's empty-diff short-circuit. Callers should treat this as
// success (exit 0), not a failure.
var ErrNothingToReview = errors.New("reviewer: nothing to review")

// Reviewer implements engine.Reviewer by wiring the engine's contracts
// together — no logic of its own beyond sequencing and ReviewSession
// bookkeeping.
type Reviewer struct {
	TargetProvider engine.ReviewTargetProvider
	TaskBuilder    engine.TaskBuilder
	Memory         engine.ContextProvider
	PromptBuilder  engine.PromptBuilder
	Provider       engine.Provider
	Validator      engine.Validator
	Formatter      engine.Formatter
}

var _ engine.Reviewer = (*Reviewer)(nil)

// Review implements engine.Reviewer.
func (r *Reviewer) Review(ctx context.Context, target domain.ReviewTarget) (domain.ReviewSession, error) {
	session := domain.ReviewSession{Target: target}

	diff, err := r.TargetProvider.Resolve(ctx, target)
	if err != nil {
		return session, fmt.Errorf("reviewer: resolve target: %w", err)
	}
	session.Diff = diff

	if len(diff.Files) == 0 {
		return session, ErrNothingToReview
	}

	task, err := r.TaskBuilder.Build(ctx, diff)
	if err != nil {
		return session, fmt.Errorf("reviewer: build task: %w", err)
	}
	session.Task = task

	pkg, err := r.Memory.Context(ctx, task.Description)
	if err != nil {
		return session, fmt.Errorf("reviewer: load context: %w", err)
	}
	session.Context = pkg

	prompt, err := r.PromptBuilder.Build(ctx, pkg, diff)
	if err != nil {
		return session, fmt.Errorf("reviewer: build prompt: %w", err)
	}
	session.Prompt = prompt

	completion, err := r.Provider.Complete(ctx, prompt)
	if err != nil {
		return session, fmt.Errorf("reviewer: call provider: %w", err)
	}
	session.ProviderResponse = completion

	review, err := r.Validator.Validate(ctx, completion, pkg, diff)
	if err != nil {
		return session, fmt.Errorf("reviewer: validate: %w", err)
	}
	review.Task = task
	session.Review = review

	output, err := r.Formatter.Format(ctx, review)
	if err != nil {
		return session, fmt.Errorf("reviewer: format: %w", err)
	}
	session.Output = output

	return session, nil
}
