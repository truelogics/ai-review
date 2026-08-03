// Package promptbuilder implements engine.PromptBuilder: flattens a
// memory.ContextPackage plus a Diff into priority-ordered context
// objects (RFC-0002), then assembles a provider-agnostic Prompt asking
// for structured JSON output.
package promptbuilder

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/truelogics/ai-memory/pkg/memory"
	"github.com/truelogics/ai-review/internal/domain"
)

// DefaultBudget is the approximate context-object character budget
// (a proxy for tokens — no tokenizer is wired up yet; RFC-0001 risk
// "token limits / context size" is only partially addressed by this
// approximation). The diff itself is never counted against this
// budget (RFC-0002: "the diff is never trimmed").
const DefaultBudget = 8000

// item is one flattened, priority-ranked piece of context.
type item struct {
	Label   string
	Path    string
	Snippet string
	Score   float64
	// Priority: higher trims later. Sourced from RFC-0002's table,
	// collapsed to what memory.ContextPackage actually exposes — see
	// Build's doc comment for the discovered gap this reflects.
	Priority int
}

// Builder implements engine.PromptBuilder.
type Builder struct {
	// Budget overrides DefaultBudget when non-zero. Exported for tests.
	Budget int
}

// New returns a Builder using DefaultBudget.
func New() *Builder {
	return &Builder{}
}

// Build implements engine.PromptBuilder.
//
// RFC-0002's priority table names six tiers (Architecture 100, Rules
// 95, Related ADRs 90, Related PRs 75, Documentation 60, README 20).
// memory.ContextPackage (RFC-0004) only exposes five fields, and
// RelevantFiles already merges what AI Memory's Retriever separately
// labels Architecture/Documentation/RFCs/Roadmap/Other (RFC-0004's own
// documented trade-off). There is no way to tell an architecture doc
// from a README from here without AI Memory preserving those labels —
// RFC-0004's own Open Questions already asked this exact question.
// Rather than guess from a file's path (a heuristic no RFC sanctioned),
// this implementation collapses RelevantFiles to one tier (60) and
// leaves the Architecture/README distinction as a gap for a future
// pkg/memory RFC amendment, not something faked here.
func (b *Builder) Build(ctx context.Context, pkg memory.ContextPackage, diff domain.Diff) (domain.Prompt, error) {
	items := flatten(pkg)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Priority > items[j].Priority })

	budget := b.Budget
	if budget <= 0 {
		budget = DefaultBudget
	}

	var kept []item
	spent := 0
	for _, it := range items {
		cost := len(it.Snippet) + len(it.Path)
		if spent+cost > budget {
			continue // drop this item; lower-priority items are already sorted after it
		}
		kept = append(kept, it)
		spent += cost
	}

	var b2 strings.Builder
	b2.WriteString("You are reviewing a code change. Use the context below to ground your findings in this repository's real architecture, decisions, and rules. Do not invent file paths or citations.\n\n")
	b2.WriteString("Respond with JSON only, matching this schema:\n")
	b2.WriteString(`{"findings":[{"severity":"error|warning|info","category":"architecture|security|style|correctness","file":"...","line":0,"message":"...","suggestion":"...","references":[{"path":"...","score":0.0}]}]}`)
	b2.WriteString("\n\n")

	byLabel := map[string][]item{}
	var labelOrder []string
	for _, it := range kept {
		if _, seen := byLabel[it.Label]; !seen {
			labelOrder = append(labelOrder, it.Label)
		}
		byLabel[it.Label] = append(byLabel[it.Label], it)
	}
	for _, label := range labelOrder {
		fmt.Fprintf(&b2, "%s:\n", label)
		for _, it := range byLabel[label] {
			fmt.Fprintf(&b2, "  %s (score %.2f): %s\n", it.Path, it.Score, it.Snippet)
		}
		b2.WriteString("\n")
	}

	b2.WriteString("Diff:\n")
	b2.WriteString(diff.Patch)

	return domain.Prompt{Text: b2.String()}, nil
}

func flatten(pkg memory.ContextPackage) []item {
	var items []item
	add := func(label string, priority int, files []memory.FileContext) {
		for _, f := range files {
			items = append(items, item{Label: label, Path: f.Path, Snippet: f.Snippet, Score: f.Score, Priority: priority})
		}
	}
	add("Rules", 95, pkg.Rules)
	add("Related ADRs", 90, pkg.ADRs)
	add("Related PRs", 75, pkg.RelatedPRs)
	add("Related Issues", 75, pkg.RelatedIssues)
	add("Relevant Files", 60, pkg.RelevantFiles)
	return items
}
