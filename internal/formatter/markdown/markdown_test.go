package markdown

import (
	"context"
	"strings"
	"testing"

	"github.com/truelogics/engineering-review/internal/domain"
)

func TestFormatRendersSummaryConfidenceSuggestionsQuestions(t *testing.T) {
	review := domain.Review{
		Summary: "Overall this looks reasonable, one concern below.",
		Findings: []domain.Finding{
			{Severity: domain.SeverityWarning, File: "a.go", Line: 3, Message: "watch out", Confidence: domain.ConfidenceHigh},
		},
		Suggestions: []string{"add an integration test"},
		Questions:   []string{"was this rename intentional?"},
	}

	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	got := string(out)

	for _, want := range []string{
		"# Review",
		"Overall this looks reasonable, one concern below.",
		"## Findings",
		"Warning: a.go:3",
		"**Confidence:** High",
		"## Suggestions",
		"- add an integration test",
		"## Questions",
		"- was this rename intentional?",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Format output missing %q; full output:\n%s", want, got)
		}
	}
}

func TestFormatRendersCategory(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{
		{Severity: domain.SeverityError, Category: domain.CategorySecurity, File: "a.go", Line: 1, Message: "m"},
	}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if !strings.Contains(string(out), "**Category:** security") {
		t.Errorf("Format output = %q, want a Category line", out)
	}
}

func TestFormatOmitsCategoryWhenNotReported(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{{Severity: domain.SeverityInfo, File: "a.go", Line: 1, Message: "m"}}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if strings.Contains(string(out), "Category") {
		t.Errorf("Format output = %q, want no Category line when the Provider didn't report one", out)
	}
}

func TestFormatRendersEvidence(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{
		{
			Severity: domain.SeverityWarning, File: "a.go", Line: 1, Message: "m",
			Evidence: []domain.Evidence{
				{Document: "ARCHITECTURE.md", Excerpt: "cmd packages must never import internal packages.", Confidence: domain.ConfidenceHigh},
			},
		},
	}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	got := string(out)
	for _, want := range []string{
		"**Evidence:**",
		"Document: ARCHITECTURE.md",
		`Excerpt: "cmd packages must never import internal packages."`,
		"Confidence: High",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Format output missing %q; full output:\n%s", want, got)
		}
	}
}

func TestFormatRendersEvidenceSectionWhenPresent(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{
		{
			Severity: domain.SeverityWarning, File: "a.go", Line: 1, Message: "m",
			Evidence: []domain.Evidence{{Document: "ARCHITECTURE.md", Section: "Layering", Excerpt: "e"}},
		},
	}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if !strings.Contains(string(out), "Section: Layering") {
		t.Errorf("Format output = %q, want a Section line when present", out)
	}
}

func TestFormatOmitsEvidenceWhenNotReported(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{{Severity: domain.SeverityInfo, File: "a.go", Line: 1, Message: "m"}}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if strings.Contains(string(out), "Evidence") {
		t.Errorf("Format output = %q, want no Evidence section when the Provider reported none", out)
	}
}

func TestFormatOmitsConfidenceWhenNotReported(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{{Severity: domain.SeverityInfo, File: "a.go", Line: 1, Message: "m"}}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if strings.Contains(string(out), "Confidence") {
		t.Errorf("Format output = %q, want no Confidence line when the Provider didn't report one", out)
	}
}

func TestFormatOmitsSuggestionsAndQuestionsSectionsWhenEmpty(t *testing.T) {
	review := domain.Review{Findings: []domain.Finding{{Severity: domain.SeverityInfo, File: "a.go", Line: 1, Message: "m"}}}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	got := string(out)
	if strings.Contains(got, "## Suggestions") || strings.Contains(got, "## Questions") {
		t.Errorf("Format output = %q, want no Suggestions/Questions headings when both are empty", got)
	}
}

func TestFormatNoFindings(t *testing.T) {
	out, err := New().Format(context.Background(), domain.Review{})
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if !strings.Contains(string(out), "No findings.") {
		t.Errorf("Format output = %q, want 'No findings.'", out)
	}
}

func TestFormatOrdersFilesByHighestSeverityAndLinesWithinFile(t *testing.T) {
	review := domain.Review{
		Findings: []domain.Finding{
			{Severity: domain.SeverityInfo, File: "b.go", Line: 1, Message: "info in b"},
			{Severity: domain.SeverityError, File: "a.go", Line: 10, Message: "error in a, line 10"},
			{Severity: domain.SeverityWarning, File: "a.go", Line: 2, Message: "warning in a, line 2"},
		},
	}
	out, err := New().Format(context.Background(), review)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	got := string(out)

	aIdx := strings.Index(got, "a.go")
	bIdx := strings.Index(got, "b.go")
	if aIdx == -1 || bIdx == -1 || aIdx > bIdx {
		t.Fatalf("want a.go (has an error) before b.go (only info); output:\n%s", got)
	}
	line2Idx := strings.Index(got, "warning in a, line 2")
	line10Idx := strings.Index(got, "error in a, line 10")
	if line2Idx == -1 || line10Idx == -1 || line2Idx > line10Idx {
		t.Fatalf("want a.go's line 2 finding before its line 10 finding; output:\n%s", got)
	}
}
