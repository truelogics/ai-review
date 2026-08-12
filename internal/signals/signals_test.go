package signals

import (
	"testing"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/domain"
)

// The Sprint 9 case: a change to the Claude provider, and the seven
// rules that govern Go files. Only one of them bears on the change, and
// nothing in the pipeline could tell which.
func sprint9Diff() domain.Diff {
	return domain.Diff{
		Files: []domain.FileChange{{Path: "internal/provider/claude/claude.go", Status: "modified"}},
		Patch: "--- a/internal/provider/claude/claude.go\n" +
			"+++ b/internal/provider/claude/claude.go\n" +
			"@@ -1,3 +1,8 @@\n" +
			" func selectProvider() (engine.Provider, error) {\n" +
			"+\tif os.Getenv(\"ANTHROPIC_API_KEY\") == \"\" {\n" +
			"+\t\t// No credential configured; use the fake provider instead.\n" +
			"+\t\treturn fake.New(), nil\n" +
			"+\t}\n" +
			" \treturn claude.New(claude.Config{})\n",
	}
}

func TestForRulesScoresTheGoverningRuleHighest(t *testing.T) {
	rules := []memory.FileContext{
		{Path: "rules/no-silent-fallback.md", Repository: "engineering",
			Snippet: "Never silently fall back to a fake or stub implementation. When a real dependency is unavailable — no credential, no network — fail loudly. A silent fallback produces output that looks exactly like the real thing."},
		{Path: "rules/go-wrap-errors.md", Repository: "engineering",
			Snippet: "Errors are wrapped with a package prefix so a failure is legible when it surfaces three layers up in a CLI."},
		{Path: "rules/pr-single-purpose.md", Repository: "engineering",
			Snippet: "A pull request should represent one logical change. Focused pull requests are faster to review and safer to revert."},
	}

	got := ForRules(rules, sprint9Diff())
	if len(got) != 3 {
		t.Fatalf("got %d signals, want 3", len(got))
	}

	byPath := map[string]RuleSignal{}
	for _, s := range got {
		byPath[s.Path] = s
	}
	fallback := byPath["rules/no-silent-fallback.md"]
	unrelated := byPath["rules/pr-single-purpose.md"]

	if fallback.TermOverlap <= unrelated.TermOverlap {
		t.Errorf("the governing rule scored %.3f and an unrelated rule %.3f — the signal must separate them",
			fallback.TermOverlap, unrelated.TermOverlap)
	}
	if len(fallback.MatchedTerms) == 0 {
		t.Error("MatchedTerms must show why the rule scored, so a reader can check the number")
	}
}

func TestForRulesPreservesInputOrder(t *testing.T) {
	rules := []memory.FileContext{
		{Path: "b.md", Snippet: "fallback credential"},
		{Path: "a.md", Snippet: "unrelated text"},
	}
	got := ForRules(rules, sprint9Diff())
	if got[0].Path != "b.md" || got[1].Path != "a.md" {
		t.Errorf("order = %q, %q — sorting is a policy decision and belongs to the caller (Rule #7)", got[0].Path, got[1].Path)
	}
}

// TestForRulesNeverDiscards is Rule #7 as a test: this package annotates
// and scores; selecting is the consumer's job, and a signal stage that
// dropped a rule would have hidden it from every downstream decision.
func TestForRulesNeverDiscards(t *testing.T) {
	rules := []memory.FileContext{
		{Path: "a.md", Snippet: "completely unrelated prose about gardening"},
		{Path: "b.md", Snippet: "more unrelated prose about baking"},
	}
	if got := ForRules(rules, sprint9Diff()); len(got) != len(rules) {
		t.Fatalf("got %d signals for %d rules — nothing may be discarded", len(got), len(rules))
	}
}

func TestForRulesIgnoresUnchangedContextLines(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "a.go", Status: "modified"}},
		Patch: "--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n unchangedword\n+addedword\n",
	}
	rules := []memory.FileContext{{Path: "r.md", Snippet: "unchangedword"}}
	got := ForRules(rules, diff)
	if got[0].TermOverlap != 0 {
		t.Errorf("TermOverlap = %.2f — a term only in unchanged context is not evidence the rule bears on the change", got[0].TermOverlap)
	}
}

func TestForRulesDetectsPathMentions(t *testing.T) {
	diff := domain.Diff{
		Files: []domain.FileChange{{Path: "internal/store/user.go", Status: "modified"}},
		Patch: "--- a/internal/store/user.go\n+++ b/internal/store/user.go\n@@ -1 +1 @@\n+query\n",
	}
	rules := []memory.FileContext{
		{Path: "r1.md", Snippet: "Every database read goes through internal/store."},
		{Path: "r2.md", Snippet: "Pull requests should be focused."},
	}
	got := ForRules(rules, diff)
	if !got[0].TouchesChangedPath {
		t.Error("a rule naming internal/store must be marked as touching a change to internal/store/user.go")
	}
	if got[1].TouchesChangedPath {
		t.Error("a rule naming nothing in the change must not be marked as touching it")
	}
}

func TestForRulesIsDeterministic(t *testing.T) {
	rules := []memory.FileContext{{Path: "r.md", Snippet: "fallback credential fake provider"}}
	first := ForRules(rules, sprint9Diff())
	for i := 0; i < 5; i++ {
		next := ForRules(rules, sprint9Diff())
		if next[0].TermOverlap != first[0].TermOverlap || len(next[0].MatchedTerms) != len(first[0].MatchedTerms) {
			t.Fatal("signals must be deterministic — they are facts, not estimates")
		}
	}
}

func TestForRulesHandlesEmptyInput(t *testing.T) {
	if got := ForRules(nil, sprint9Diff()); len(got) != 0 {
		t.Errorf("got %d signals for no rules", len(got))
	}
	got := ForRules([]memory.FileContext{{Path: "r.md", Snippet: ""}}, domain.Diff{})
	if len(got) != 1 || got[0].TermOverlap != 0 {
		t.Errorf("an empty rule against an empty diff must score zero, not divide by zero: %+v", got)
	}
}
