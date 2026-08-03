package taskbuilder

import (
	"context"
	"strings"
	"testing"

	"github.com/truelogics/ai-review/internal/domain"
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
