package validator

import (
	"context"
	"testing"

	"github.com/truelogics/ai-memory/pkg/memory"
	"github.com/truelogics/ai-review/internal/domain"
)

func TestValidateDropsReferencesToUnknownPaths(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m","references":[{"path":"a.go","score":0.9},{"path":"nonexistent.md","score":0.5}]}]}`}
	diff := domain.Diff{Files: []domain.FileChange{{Path: "a.go", Status: "modified"}}}

	review, err := New().Validate(context.Background(), raw, memory.ContextPackage{}, diff)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings) != 1 {
		t.Fatalf("Findings = %+v, want exactly 1", review.Findings)
	}
	refs := review.Findings[0].References
	if len(refs) != 1 || refs[0].Path != "a.go" {
		t.Fatalf("References = %+v, want only a.go kept", refs)
	}
}

func TestValidateKeepsReferencesToContextPackagePaths(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m","references":[{"path":"engineering/ADR/0003.md","score":0.7}]}]}`}
	pkg := memory.ContextPackage{ADRs: []memory.FileContext{{Path: "engineering/ADR/0003.md"}}}

	review, err := New().Validate(context.Background(), raw, pkg, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings[0].References) != 1 {
		t.Fatalf("References = %+v, want the ADR reference kept", review.Findings[0].References)
	}
}

func TestValidateNormalizesConfidence(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[
		{"severity":"warning","file":"a.go","line":1,"message":"m1","confidence":"high"},
		{"severity":"warning","file":"a.go","line":2,"message":"m2","confidence":"nonsense"},
		{"severity":"warning","file":"a.go","line":3,"message":"m3"}
	]}`}

	review, err := New().Validate(context.Background(), raw, memory.ContextPackage{}, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings) != 3 {
		t.Fatalf("Findings = %+v, want 3", review.Findings)
	}
	if review.Findings[0].Confidence != domain.ConfidenceHigh {
		t.Errorf("Findings[0].Confidence = %q, want %q", review.Findings[0].Confidence, domain.ConfidenceHigh)
	}
	if review.Findings[1].Confidence != "" {
		t.Errorf("Findings[1].Confidence = %q, want empty for an unrecognized value, not a fabricated default", review.Findings[1].Confidence)
	}
	if review.Findings[2].Confidence != "" {
		t.Errorf("Findings[2].Confidence = %q, want empty when the Provider didn't report one", review.Findings[2].Confidence)
	}
}

func TestValidatePassesThroughSummarySuggestionsQuestions(t *testing.T) {
	raw := domain.Completion{Text: `{"summary":"Looks fine overall.","findings":[],"suggestions":["add a test"],"questions":["was this intentional?"]}`}

	review, err := New().Validate(context.Background(), raw, memory.ContextPackage{}, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if review.Summary != "Looks fine overall." {
		t.Errorf("Summary = %q, want it passed through unchanged", review.Summary)
	}
	if len(review.Suggestions) != 1 || review.Suggestions[0] != "add a test" {
		t.Errorf("Suggestions = %+v, want [\"add a test\"]", review.Suggestions)
	}
	if len(review.Questions) != 1 || review.Questions[0] != "was this intentional?" {
		t.Errorf("Questions = %+v, want [\"was this intentional?\"]", review.Questions)
	}
}

func TestValidateRejectsUnparseableOutput(t *testing.T) {
	_, err := New().Validate(context.Background(), domain.Completion{Text: "not json"}, memory.ContextPackage{}, domain.Diff{})
	if err == nil {
		t.Fatal("Validate: want an error for unparseable Provider output")
	}
}
