package reviewer

import (
	"context"
	"testing"

	"github.com/truelogics/ai-memory/pkg/memory"
	"github.com/truelogics/ai-review/internal/domain"
)

type fakeTargetProvider struct {
	diff domain.Diff
}

func (f fakeTargetProvider) Resolve(ctx context.Context, target domain.ReviewTarget) (domain.Diff, error) {
	return f.diff, nil
}

type fakeTaskBuilder struct{}

func (fakeTaskBuilder) Build(ctx context.Context, diff domain.Diff) (domain.ReviewTask, error) {
	return domain.ReviewTask{Diff: diff, Description: "fake task"}, nil
}

type fakeContextProvider struct{}

func (fakeContextProvider) Context(ctx context.Context, task string) (memory.ContextPackage, error) {
	return memory.ContextPackage{}, nil
}

type fakePromptBuilder struct{}

func (fakePromptBuilder) Build(ctx context.Context, pkg memory.ContextPackage, diff domain.Diff) (domain.Prompt, error) {
	return domain.Prompt{}, nil
}

type fakeProvider struct{}

func (fakeProvider) Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error) {
	return domain.Completion{}, nil
}

type fakeValidator struct {
	review domain.Review
}

func (f fakeValidator) Validate(ctx context.Context, raw domain.Completion, pkg memory.ContextPackage, diff domain.Diff) (domain.Review, error) {
	return f.review, nil
}

type fakeFormatter struct{}

func (fakeFormatter) Format(ctx context.Context, review domain.Review) ([]byte, error) {
	return []byte("formatted"), nil
}

func newTestReviewer(t *testing.T, findings []domain.Finding) *Reviewer {
	t.Helper()
	return &Reviewer{
		TargetProvider: fakeTargetProvider{diff: domain.Diff{Files: []domain.FileChange{{Path: "a.go", Status: "modified"}}}},
		TaskBuilder:    fakeTaskBuilder{},
		Memory:         fakeContextProvider{},
		PromptBuilder:  fakePromptBuilder{},
		Provider:       fakeProvider{},
		Validator:      fakeValidator{review: domain.Review{Findings: findings}},
		Formatter:      fakeFormatter{},
	}
}

// TestReviewNoMinSeverityKeepsAllFindings proves the zero-value
// MinSeverity ("") applies no filtering — the pre-existing behavior
// before .eng.yaml's review.severity_threshold existed (Sprint 6
// Milestone 1).
func TestReviewNoMinSeverityKeepsAllFindings(t *testing.T) {
	findings := []domain.Finding{
		{Severity: domain.SeverityError, Message: "e"},
		{Severity: domain.SeverityWarning, Message: "w"},
		{Severity: domain.SeverityInfo, Message: "i"},
	}
	r := newTestReviewer(t, findings)

	session, err := r.Review(context.Background(), domain.WorkingTreeTarget{})
	if err != nil {
		t.Fatalf("Review() error = %v, want nil", err)
	}
	if len(session.Review.Findings) != 3 {
		t.Errorf("Findings = %d, want 3 (no filtering)", len(session.Review.Findings))
	}
}

// TestReviewMinSeverityFiltersLessSevereFindings proves MinSeverity
// drops Findings below the threshold before Format runs.
func TestReviewMinSeverityFiltersLessSevereFindings(t *testing.T) {
	findings := []domain.Finding{
		{Severity: domain.SeverityError, Message: "e"},
		{Severity: domain.SeverityWarning, Message: "w"},
		{Severity: domain.SeverityInfo, Message: "i"},
	}
	r := newTestReviewer(t, findings)
	r.MinSeverity = domain.SeverityWarning

	session, err := r.Review(context.Background(), domain.WorkingTreeTarget{})
	if err != nil {
		t.Fatalf("Review() error = %v, want nil", err)
	}
	if len(session.Review.Findings) != 2 {
		t.Fatalf("Findings = %d, want 2 (error + warning)", len(session.Review.Findings))
	}
	for _, f := range session.Review.Findings {
		if f.Severity == domain.SeverityInfo {
			t.Errorf("Findings contains an info Finding, want it filtered out by MinSeverity=warning")
		}
	}
}

// TestReviewNothingToReviewShortCircuits proves an empty Diff returns
// ErrNothingToReview before any downstream stage runs.
func TestReviewNothingToReviewShortCircuits(t *testing.T) {
	r := newTestReviewer(t, nil)
	r.TargetProvider = fakeTargetProvider{diff: domain.Diff{}}

	_, err := r.Review(context.Background(), domain.WorkingTreeTarget{})
	if err != ErrNothingToReview {
		t.Fatalf("Review() error = %v, want ErrNothingToReview", err)
	}
}
