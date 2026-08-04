package promptbuilder

import (
	"context"
	"strings"
	"testing"

	"github.com/truelogics/ai-memory/pkg/memory"
	"github.com/truelogics/ai-review/internal/domain"
)

func TestBuildSystemMentionsGroundingAndJSONOnly(t *testing.T) {
	got := buildSystem()
	for _, want := range []string{"System:", "Never invent", "JSON"} {
		if !strings.Contains(got, want) {
			t.Errorf("buildSystem() = %q, want it to contain %q", got, want)
		}
	}
}

func TestBuildRoleIsIndependentOfSystem(t *testing.T) {
	got := buildRole()
	if !strings.HasPrefix(got, "Role:") {
		t.Errorf("buildRole() = %q, want it to start with 'Role:'", got)
	}
	if strings.Contains(got, "JSON") {
		t.Error("buildRole() mentions JSON — that's System's concern, not Role's")
	}
}

func TestBuildRepositoryContextListsChangedFiles(t *testing.T) {
	diff := domain.Diff{Files: []domain.FileChange{{Path: "a.go", Status: "modified"}, {Path: "b.go", Status: "added"}}}
	got := buildRepositoryContext(diff)
	if !strings.Contains(got, "a.go") || !strings.Contains(got, "b.go") {
		t.Errorf("buildRepositoryContext(...) = %q, want both changed file paths", got)
	}
}

func TestBuildRepositoryContextEmptyForEmptyDiff(t *testing.T) {
	if got := buildRepositoryContext(domain.Diff{}); got != "" {
		t.Errorf("buildRepositoryContext(empty diff) = %q, want empty string", got)
	}
}

func TestBuildContextSectionOmitsEmptyGroups(t *testing.T) {
	if got := buildContextSection(labelRules, nil); got != "" {
		t.Errorf("buildContextSection(nil) = %q, want empty string (no token spent on an empty section)", got)
	}
}

func TestBuildContextSectionRendersItems(t *testing.T) {
	items := []item{{Path: "engineering/RULES.md", Snippet: "no secrets in logs", Score: 0.8}}
	got := buildContextSection(labelRules, items)
	if !strings.HasPrefix(got, labelRules+":") {
		t.Errorf("buildContextSection(...) = %q, want it to start with the label", got)
	}
	if !strings.Contains(got, "engineering/RULES.md") || !strings.Contains(got, "no secrets in logs") {
		t.Errorf("buildContextSection(...) = %q, want the item's path and snippet", got)
	}
}

func TestBuildDiffSectionIncludesFullPatch(t *testing.T) {
	diff := domain.Diff{Patch: "--- a/x\n+++ b/x\n@@ ...\n"}
	got := buildDiffSection(diff)
	if !strings.HasPrefix(got, "Diff:") || !strings.Contains(got, diff.Patch) {
		t.Errorf("buildDiffSection(...) = %q, want the full patch under a 'Diff:' header", got)
	}
}

func TestBuildOutputSchemaMatchesValidatorsExpectations(t *testing.T) {
	got := buildOutputSchema()
	for _, want := range []string{"findings", "severity", "references", "evidence"} {
		if !strings.Contains(got, want) {
			t.Errorf("buildOutputSchema() = %q, want it to mention %q", got, want)
		}
	}
}

func TestBuildOrdersSectionsAndOmitsEmptyOnes(t *testing.T) {
	pkg := memory.ContextPackage{
		Rules: []memory.FileContext{{Path: "engineering/RULES.md", Snippet: "rule text", Score: 0.9}},
		// ADRs, RelatedPRs, RelatedIssues, RelevantFiles all empty.
	}
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "a.go", Status: "modified"}},
		Patch: "--- a/a.go\n+++ b/a.go\n",
	}

	prompt, err := New().Build(context.Background(), pkg, diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	order := []string{"System:", "Role:", "Repository Context:", labelRules + ":", "Diff:", "Output Schema:"}
	last := -1
	for _, marker := range order {
		idx := strings.Index(prompt.Text, marker)
		if idx == -1 {
			t.Fatalf("Build output missing %q; full prompt:\n%s", marker, prompt.Text)
		}
		if idx <= last {
			t.Fatalf("section %q appeared out of order; full prompt:\n%s", marker, prompt.Text)
		}
		last = idx
	}

	for _, absent := range []string{labelArchitecture + ":", labelADRs + ":", labelPRs + ":", labelIssues + ":"} {
		if strings.Contains(prompt.Text, absent) {
			t.Errorf("Build output contains %q, want empty sections omitted entirely", absent)
		}
	}
}

func TestBuildNeverTrimsTheDiffEvenUnderTinyBudget(t *testing.T) {
	pkg := memory.ContextPackage{
		Rules: []memory.FileContext{{Path: "engineering/RULES.md", Snippet: strings.Repeat("x", 500), Score: 0.9}},
	}
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "a.go", Status: "modified"}},
		Patch: strings.Repeat("+line\n", 200),
	}

	b := &Builder{Budget: 1} // far too small for the Rules item
	prompt, err := b.Build(context.Background(), pkg, diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if !strings.Contains(prompt.Text, diff.Patch) {
		t.Error("Build dropped the diff under budget pressure — RFC-0002: the diff is never trimmed")
	}
	if strings.Contains(prompt.Text, labelRules+":") {
		t.Error("Build kept the Rules section despite a budget too small to afford it")
	}
}

func TestBuildDropsLowestPriorityItemsFirst(t *testing.T) {
	snippet := strings.Repeat("x", 50)
	pkg := memory.ContextPackage{
		Rules:         []memory.FileContext{{Path: "rule.md", Snippet: snippet, Score: 0.9}},
		RelevantFiles: []memory.FileContext{{Path: "docs.md", Snippet: snippet, Score: 0.5}},
	}
	diff := domain.Diff{Files: []domain.FileChange{{Path: "a.go", Status: "modified"}}, Patch: "diff"}

	// Budget for exactly one of the two items (~58 bytes each), not both.
	b := &Builder{Budget: 60}
	prompt, err := b.Build(context.Background(), pkg, diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if !strings.Contains(prompt.Text, "rule.md") {
		t.Error("Build dropped the higher-priority Rules item; want it kept over Architecture & Documentation")
	}
	if strings.Contains(prompt.Text, "docs.md") {
		t.Error("Build kept the lower-priority item despite the budget; want it dropped first")
	}
}
