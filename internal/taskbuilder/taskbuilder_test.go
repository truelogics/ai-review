package taskbuilder

import (
	"context"
	"strings"
	"testing"

	"github.com/truelogics/engineering-review/internal/domain"
)

func TestBuildGroupsFilesByStatus(t *testing.T) {
	diff := domain.Diff{Files: []domain.FileChange{
		{Path: "b.go", Status: "modified"},
		{Path: "a.go", Status: "modified"},
		{Path: "new.go", Status: "added"},
	}}
	task, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !strings.Contains(task.Description, "Added: new.go") {
		t.Errorf("Description = %q, want it to mention Added: new.go", task.Description)
	}
	if !strings.Contains(task.Description, "Modified: a.go, b.go") {
		t.Errorf("Description = %q, want files sorted within a status", task.Description)
	}
}

func TestBuildErrorsOnEmptyDiff(t *testing.T) {
	_, err := New().Build(context.Background(), domain.Diff{})
	if err == nil {
		t.Fatal("Build: want an error for an empty diff")
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "internal/auth/token.go", Status: "modified"}},
		Patch: "--- a/internal/auth/token.go\n+++ b/internal/auth/token.go\n@@ -1,3 +1,4 @@\n func Sign(token string) string {\n+\tlog.Printf(\"signing %s\", token)\n \treturn hash(token)\n }\n",
	}
	first, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	second, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if first.Description != second.Description {
		t.Fatalf("Description differs across identical runs: %q vs %q — RFC-0002 requires determinism", first.Description, second.Description)
	}
}

// TestBuildExtractsMentionsFromChangedLines guards the fix for the real
// retrieval gap dogfooding found (Sprint 4 Milestone 5): a file-path-only
// Description missed the exact rule/RFC a grounded review needed,
// three-for-three across real repositories. Mentions pulled from the
// diff's own content give AI Memory something to actually match against.
func TestBuildExtractsMentionsFromChangedLines(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "internal/auth/token.go", Status: "modified"}},
		Patch: "--- a/internal/auth/token.go\n+++ b/internal/auth/token.go\n@@ -1,3 +1,4 @@\n func Sign(token string) string {\n+\tlog.Printf(\"signing %s\", token)\n \treturn hash(token)\n }\n",
	}
	task, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !strings.Contains(task.Description, "Mentions:") {
		t.Fatalf("Description = %q, want a Mentions section", task.Description)
	}
	if !strings.Contains(task.Description, "log") || !strings.Contains(task.Description, "token") {
		t.Errorf("Description = %q, want it to mention identifiers from the added line", task.Description)
	}
}

func TestBuildIgnoresContextAndFileHeaderLines(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "a.go", Status: "modified"}},
		Patch: "--- a/unrelatedcontextword.go\n+++ b/unrelatedcontextword.go\n@@ -1,2 +1,2 @@\n unchangedcontextline\n+addedline\n",
	}
	task, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if strings.Contains(task.Description, "unrelatedcontextword") {
		t.Errorf("Description = %q, want file-header text excluded from Mentions", task.Description)
	}
	if strings.Contains(task.Description, "unchangedcontextline") {
		t.Errorf("Description = %q, want unchanged context lines excluded from Mentions", task.Description)
	}
	if !strings.Contains(task.Description, "addedline") {
		t.Errorf("Description = %q, want the actually-added line's identifier included", task.Description)
	}
}

// TestBuildRanksDistinctiveMentionsAboveProse guards the fix for the
// Sprint 6 Milestone 3 dogfooding failure: mentions were sorted
// alphabetically and *then* capped, so the cap kept whichever terms
// sorted early rather than whichever terms said most about the change.
// Reviewing engineering@3ebf16d, every one of the 40 surviving terms
// began with a-c and the change's actual subject never reached AI
// Memory. This patch has more than maxMentions prose words that sort
// before "KERNEL_POLICY" and "TaskBuilder" alphabetically — under the
// old ordering the identifiers were dropped.
func TestBuildRanksDistinctiveMentionsAboveProse(t *testing.T) {
	var patch strings.Builder
	patch.WriteString("--- a/doc.md\n+++ b/doc.md\n@@ -0,0 +1,60 @@\n")
	for i := 0; i < 60; i++ {
		// Prose words that all sort before "kernel_policy" and
		// "taskbuilder", one per line, all distinct.
		patch.WriteString("+about aaa" + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26)) + "\n")
	}
	patch.WriteString("+KERNEL_POLICY governs TaskBuilder and fts5 lookups\n")

	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "doc.md", Status: "modified"}},
		Patch: patch.String(),
	}
	task, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{"kernel", "policy", "task", "builder", "fts5"} {
		if !strings.Contains(task.Description, want) {
			t.Errorf("Description = %q\nwant distinctive term %q to survive the cap", task.Description, want)
		}
	}
}

// TestBuildSplitsCompoundIdentifiersIntoIndexableWords guards the
// second half of the same fix. AI Memory indexes markdown prose, so a
// whole compound token can never match the index; ranking such tokens
// highest (they are the longest identifiers in any Go diff) measurably
// narrowed retrieval on ai-memory@658dcbf — 11 unique documents down to
// 8. The component words are what the index actually contains.
func TestBuildSplitsCompoundIdentifiersIntoIndexableWords(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "pkg/memory/memory_test.go", Status: "added"}},
		Patch: "--- a/pkg/memory/memory_test.go\n+++ b/pkg/memory/memory_test.go\n@@ -0,0 +1,2 @@\n+func TestAddRepositoryIsIdempotent(t *testing.T) {}\n+const KERNEL_POLICY = \"SDKConfig\"\n",
	}
	task, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if strings.Contains(task.Description, "testaddrepositoryisidempotent") {
		t.Errorf("Description = %q\nwant the compound token split, not queried whole", task.Description)
	}
	for _, want := range []string{"repository", "idempotent", "kernel", "policy", "sdk", "config"} {
		if !strings.Contains(task.Description, want) {
			t.Errorf("Description = %q\nwant component word %q", task.Description, want)
		}
	}
}

func TestSplitIdentifier(t *testing.T) {
	cases := map[string][]string{
		"TaskBuilder":     {"task", "builder"},
		"KERNEL_POLICY":   {"kernel", "policy"},
		"SDKConfig":       {"sdk", "config"},
		"fts5":            {"fts5"},
		"about":           {"about"},
		"last_reviewed":   {"last", "reviewed"},
		"maxTokens":       {"max", "tokens"},
		"HTTPServerError": {"http", "server", "error"},
	}
	for in, want := range cases {
		got := splitIdentifier(in)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("splitIdentifier(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestBuildMentionsStayDeterministicUnderRanking pins the property the
// old alphabetical sort existed to provide (RFC-0002: the same Diff
// always produces the same Description) — distinctiveness ranking must
// not trade determinism for relevance.
func TestBuildMentionsStayDeterministicUnderRanking(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "internal/retriever/retriever.go", Status: "modified"}},
		Patch: "--- a/internal/retriever/retriever.go\n+++ b/internal/retriever/retriever.go\n@@ -1,2 +1,3 @@\n+// quoted every fts5 bareword before joining, per RFC_0002\n+func keywords(task string) string { return stopwordFilter(task) }\n",
	}
	first, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for i := 0; i < 5; i++ {
		next, err := New().Build(context.Background(), diff)
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		if next.Description != first.Description {
			t.Fatalf("Description differs across identical runs:\n%q\nvs\n%q", first.Description, next.Description)
		}
	}
}

func TestBuildCapsMentionsForLargeDiffs(t *testing.T) {
	var patch strings.Builder
	patch.WriteString("--- a/big.go\n+++ b/big.go\n@@ -0,0 +1,100 @@\n")
	for i := 0; i < 100; i++ {
		patch.WriteString("+uniqueidentifiernumber" + string(rune('a'+i%26)) + string(rune('0'+i%10)) + "\n")
	}
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "big.go", Status: "added"}},
		Patch: patch.String(),
	}
	task, err := New().Build(context.Background(), diff)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	mentionCount := strings.Count(task.Description, "uniqueidentifiernumber")
	if mentionCount > maxMentions {
		t.Errorf("Description contains %d mentions, want at most %d", mentionCount, maxMentions)
	}
	if mentionCount == 0 {
		t.Error("Description contains no mentions from a large diff, want at least some (up to the cap)")
	}
}
