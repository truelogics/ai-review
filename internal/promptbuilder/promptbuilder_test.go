package promptbuilder

import (
	"context"
	"strings"
	"testing"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/domain"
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

// TestFlattenDropsContextForChangedFiles guards the fix for a Sprint 6
// Milestone 3 dogfooding failure: retrieval returned the change under
// review as its own grounding. Reviewing engineering@3ebf16d, the six
// highest-scoring context chunks were all KERNEL_POLICY.md — the file
// the diff adds. The model already has every changed file in the Diff
// section; re-showing them as context spends budget and invites a
// finding to cite the very text under review as prior art.
func TestFlattenDropsContextForChangedFiles(t *testing.T) {
	pkg := memory.ContextPackage{RelevantFiles: []memory.FileContext{
		{Path: "KERNEL_POLICY.md", Score: 0.80, Snippet: "the file this diff adds"},
		{Path: "CONTRIBUTING.md", Score: 0.27, Snippet: "an actual pre-existing document"},
	}}
	diff := domain.Diff{Files: []domain.FileChange{{Path: "KERNEL_POLICY.md", Status: "added"}}}

	got := flatten(pkg, diff)
	if len(got) != 1 {
		t.Fatalf("flatten(...) returned %d items, want 1 (the changed file dropped)", len(got))
	}
	if got[0].Path != "CONTRIBUTING.md" {
		t.Errorf("flatten(...) kept %q, want the unchanged document CONTRIBUTING.md", got[0].Path)
	}
}

// TestBuildOmitsChangedFilesFromContextSections checks the same fix
// end to end: a changed file must not reappear in a context section,
// even though it still appears (once) in the Diff section.
func TestBuildOmitsChangedFilesFromContextSections(t *testing.T) {
	pkg := memory.ContextPackage{RelevantFiles: []memory.FileContext{
		{Path: "KERNEL_POLICY.md", Score: 0.80, Snippet: "SELFCITEDSNIPPET"},
	}}
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "KERNEL_POLICY.md", Status: "added"}},
		Patch: "+the real diff body",
	}
	prompt, err := New().Build(context.Background(), pkg, diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if strings.Contains(prompt.Text, "SELFCITEDSNIPPET") {
		t.Errorf("prompt still grounds the review in the changed file itself:\n%s", prompt.Text)
	}
	if !strings.Contains(prompt.Text, labelArchitecture+":") {
		return // section correctly omitted entirely once its only item is dropped
	}
	t.Errorf("prompt kept an empty %q section, want it omitted:\n%s", labelArchitecture, prompt.Text)
}

// TestTrimEvictsByScoreWithinAPriorityTier guards the fix for the
// Sprint 6 Milestone 3 ranking failure: trim sorted on Priority alone,
// so within the single tier flatten collapses RelevantFiles into, the
// stable sort preserved AI Memory's arrival order — and the budget cut
// fell on arrival order, keeping a low-scoring chunk that merely came
// first over the most relevant one.
func TestTrimEvictsByScoreWithinAPriorityTier(t *testing.T) {
	items := []item{
		{Label: labelArchitecture, Path: "low.md", Snippet: strings.Repeat("x", 60), Score: 0.19, Priority: 60},
		{Label: labelArchitecture, Path: "high.md", Snippet: strings.Repeat("y", 60), Score: 0.80, Priority: 60},
	}
	// Budget fits exactly one of the two items.
	kept := trim(items, 70)
	if len(kept) != 1 {
		t.Fatalf("trim(...) kept %d items, want exactly 1 at this budget", len(kept))
	}
	if kept[0].Path != "high.md" {
		t.Errorf("trim(...) kept %q (score %.2f), want the higher-scored high.md", kept[0].Path, kept[0].Score)
	}
}

// TestTrimOrdersByScoreWithinAPriorityTier covers the visible half of
// the same defect: even when nothing is dropped, context must be
// presented most-relevant-first, not in retrieval's grouping order.
func TestTrimOrdersByScoreWithinAPriorityTier(t *testing.T) {
	items := []item{
		{Path: "mid.md", Score: 0.33, Priority: 60},
		{Path: "low.md", Score: 0.19, Priority: 60},
		{Path: "high.md", Score: 0.80, Priority: 60},
		{Path: "rule.md", Score: 0.05, Priority: 95},
	}
	kept := trim(items, 100000)
	want := []string{"rule.md", "high.md", "mid.md", "low.md"}
	if len(kept) != len(want) {
		t.Fatalf("trim(...) kept %d items, want %d", len(kept), len(want))
	}
	for i, w := range want {
		if kept[i].Path != w {
			t.Errorf("trim(...)[%d] = %q, want %q (priority first, then score)", i, kept[i].Path, w)
		}
	}
}
