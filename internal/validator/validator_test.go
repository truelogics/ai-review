package validator

import (
	"context"
	"strings"
	"testing"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/domain"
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

func TestValidateKeepsEvidenceWhenExcerptIsContainedInSnippet(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m",
		"evidence":[{"document":"ARCHITECTURE.md","excerpt":"must never import internal packages"}]}]}`}
	pkg := memory.ContextPackage{RelevantFiles: []memory.FileContext{
		{Path: "ARCHITECTURE.md", Snippet: "...cmd packages **must never import internal** packages, full stop..."},
	}}

	review, err := New().Validate(context.Background(), raw, pkg, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	ev := review.Findings[0].Evidence
	if len(ev) != 1 {
		t.Fatalf("Evidence = %+v, want exactly 1 kept", ev)
	}
	if ev[0].Document != "ARCHITECTURE.md" {
		t.Errorf("Evidence[0].Document = %q, want %q", ev[0].Document, "ARCHITECTURE.md")
	}
	if ev[0].Excerpt != "must never import internal packages" {
		t.Errorf("Evidence[0].Excerpt = %q, want the Provider's verbatim excerpt preserved", ev[0].Excerpt)
	}
	if ev[0].Confidence != domain.ConfidenceHigh {
		t.Errorf("Evidence[0].Confidence = %q, want %q (excerpt contained in the longer snippet)", ev[0].Confidence, domain.ConfidenceHigh)
	}
	if ev[0].Section != "" {
		t.Errorf("Evidence[0].Section = %q, want empty — ContextPackage exposes no heading data to verify a Section against", ev[0].Section)
	}
}

// TestValidateStripsFTS5MarkupFromDisplayedExcerpt exercises a real
// pattern found while dogfooding against the live Anthropic API: a
// Provider quotes PromptBuilder's Snippet verbatim, including FTS5's own
// "**highlight**" markup — Validator still verifies the match (which
// normalizes markup away) but must not surface raw asterisks in the
// Excerpt a human reads.
func TestValidateStripsFTS5MarkupFromDisplayedExcerpt(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"error","file":"a.go","line":1,"message":"m",
		"evidence":[{"document":"ARCHITECTURE.md","excerpt":"This **module** is layered as cmd -> pkg -> **internal**."}]}]}`}
	pkg := memory.ContextPackage{RelevantFiles: []memory.FileContext{
		{Path: "ARCHITECTURE.md", Snippet: "This **module** is layered as cmd -> pkg -> **internal**."},
	}}

	review, err := New().Validate(context.Background(), raw, pkg, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings[0].Evidence) != 1 {
		t.Fatalf("Evidence = %+v, want exactly 1 kept", review.Findings[0].Evidence)
	}
	got := review.Findings[0].Evidence[0].Excerpt
	if strings.Contains(got, "**") {
		t.Errorf("Excerpt = %q, want FTS5's \"**\" highlight markup stripped for display", got)
	}
	if want := "This module is layered as cmd -> pkg -> internal."; got != want {
		t.Errorf("Excerpt = %q, want %q", got, want)
	}
}

func TestValidateKeepsEvidenceAsMediumWhenSnippetIsContainedInExcerpt(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m",
		"evidence":[{"document":"ARCHITECTURE.md","excerpt":"the full sentence around must never import internal is longer than the snippet"}]}]}`}
	pkg := memory.ContextPackage{RelevantFiles: []memory.FileContext{
		{Path: "ARCHITECTURE.md", Snippet: "must never import internal"},
	}}

	review, err := New().Validate(context.Background(), raw, pkg, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings[0].Evidence) != 1 {
		t.Fatalf("Evidence = %+v, want exactly 1 kept", review.Findings[0].Evidence)
	}
	if got := review.Findings[0].Evidence[0].Confidence; got != domain.ConfidenceMedium {
		t.Errorf("Confidence = %q, want %q (snippet contained in the broader excerpt)", got, domain.ConfidenceMedium)
	}
}

func TestValidateDropsEvidenceForUnknownDocument(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m",
		"evidence":[{"document":"nonexistent.md","excerpt":"anything"}]}]}`}

	review, err := New().Validate(context.Background(), raw, memory.ContextPackage{}, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings[0].Evidence) != 0 {
		t.Errorf("Evidence = %+v, want dropped — nonexistent.md was never retrieved", review.Findings[0].Evidence)
	}
}

func TestValidateDropsEvidenceWhenExcerptDoesNotMatchSnippet(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m",
		"evidence":[{"document":"ARCHITECTURE.md","excerpt":"this sentence was never actually in the document"}]}]}`}
	pkg := memory.ContextPackage{RelevantFiles: []memory.FileContext{
		{Path: "ARCHITECTURE.md", Snippet: "completely unrelated content about something else"},
	}}

	review, err := New().Validate(context.Background(), raw, pkg, domain.Diff{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings[0].Evidence) != 0 {
		t.Errorf("Evidence = %+v, want dropped — excerpt doesn't appear in the retrieved snippet", review.Findings[0].Evidence)
	}
}

func TestValidateDropsEvidenceForDiffOnlyPath(t *testing.T) {
	raw := domain.Completion{Text: `{"findings":[{"severity":"warning","file":"a.go","line":1,"message":"m",
		"evidence":[{"document":"a.go","excerpt":"anything"}]}]}`}
	diff := domain.Diff{Files: []domain.FileChange{{Path: "a.go", Status: "modified"}}}

	review, err := New().Validate(context.Background(), raw, memory.ContextPackage{}, diff)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(review.Findings[0].Evidence) != 0 {
		t.Errorf("Evidence = %+v, want dropped — diff-only paths carry no retrieved Snippet to verify against", review.Findings[0].Evidence)
	}
}

func TestValidateRejectsUnparseableOutput(t *testing.T) {
	_, err := New().Validate(context.Background(), domain.Completion{Text: "not json"}, memory.ContextPackage{}, domain.Diff{})
	if err == nil {
		t.Fatal("Validate: want an error for unparseable Provider output")
	}
}
