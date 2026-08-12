// Package promptbuilder implements engine.PromptBuilder: flattens a
// memory.ContextPackage plus a Diff into priority-ordered context
// objects (RFC-0002), then assembles a provider-agnostic Prompt from
// independent, individually testable sections (Sprint 4 Milestone 2) —
// System, Role, Repository Context, Architecture & Documentation,
// Engineering Rules, Related ADRs/PRs/Issues, Diff, Output Schema —
// instead of one hand-assembled blob of string concatenation.
package promptbuilder

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/domain"
)

// DefaultBudget is the approximate context-object character budget
// (a proxy for tokens — no tokenizer is wired up yet; RFC-0001 risk
// "token limits / context size" is only partially addressed by this
// approximation). The diff itself is never counted against this
// budget (RFC-0002: "the diff is never trimmed").
const DefaultBudget = 8000

const (
	labelArchitecture = "Architecture & Documentation"
	labelRules        = "Engineering Rules"
	labelADRs         = "Related ADRs"
	labelPRs          = "Related PRs"
	labelIssues       = "Related Issues"
)

// item is one flattened, priority-ranked piece of context.
type item struct {
	Label   string
	Path    string
	Snippet string
	Score   float64
	// Priority: higher trims later. Sourced from RFC-0002's table,
	// collapsed to what memory.ContextPackage actually exposes — see
	// flatten's doc comment for the discovered gap this reflects.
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

// Build implements engine.PromptBuilder: trims flattened context to
// budget, then renders each section independently and joins the
// non-empty ones in a fixed order. Empty sections are omitted entirely
// — unlike Formatter's terminal output (which shows "(none indexed
// yet)" for a human's benefit, RFC-0002), a prompt has no reason to
// spend tokens telling a model a section is empty.
func (b *Builder) Build(ctx context.Context, pkg memory.ContextPackage, diff domain.Diff) (domain.Prompt, error) {
	kept := trim(flatten(pkg, diff), b.budget())
	byLabel := groupByLabel(kept)

	sections := []string{
		buildSystem(),
		buildRole(),
		buildRepositoryContext(diff),
		buildContextSection(labelArchitecture, byLabel[labelArchitecture]),
		buildContextSection(labelRules, byLabel[labelRules]),
		buildContextSection(labelADRs, byLabel[labelADRs]),
		buildContextSection(labelPRs, byLabel[labelPRs]),
		buildContextSection(labelIssues, byLabel[labelIssues]),
		buildDiffSection(diff),
		buildOutputSchema(),
	}

	var nonEmpty []string
	for _, s := range sections {
		if s != "" {
			nonEmpty = append(nonEmpty, s)
		}
	}

	return domain.Prompt{Text: strings.Join(nonEmpty, "\n\n")}, nil
}

func (b *Builder) budget() int {
	if b.Budget > 0 {
		return b.Budget
	}
	return DefaultBudget
}

// buildSystem is the non-negotiable behavioral contract: grounding and
// output format. Independent of Role (the persona) so either can change
// without the other.
func buildSystem() string {
	return "System:\n" +
		"You are an AI engineering reviewer. Ground every finding in the " +
		"context and diff provided below. Never invent a file path, a " +
		"reference, or a line number that isn't present in what you were " +
		"given. Respond only with JSON matching the Output Schema section " +
		"below — no prose outside it."
}

// buildRole is the persona, separate from System's behavioral rules so
// tone/emphasis can be tuned without touching the grounding contract.
func buildRole() string {
	return "Role:\n" +
		"You are acting as a senior software engineer performing a code " +
		"review. Prioritize correctness, architectural consistency, and " +
		"this repository's own documented rules over generic style " +
		"preferences."
}

// buildRepositoryContext gives the model a quick overview of what
// changed before the full diff — just the file list; no repo name or
// remote is available at this stage of the pipeline (PromptBuilder.Build
// only receives a ContextPackage and a Diff, not a memory.Repository).
func buildRepositoryContext(diff domain.Diff) string {
	paths := diff.Paths()
	if len(paths) == 0 {
		return ""
	}
	return "Repository Context:\nFiles changed in this review: " + strings.Join(paths, ", ")
}

// buildContextSection renders one labeled group of context items, or ""
// if the group is empty after trimming.
func buildContextSection(label string, items []item) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s:\n", label)
	for _, it := range items {
		fmt.Fprintf(&b, "- %s (score %.2f): %s\n", it.Path, it.Score, it.Snippet)
	}
	return strings.TrimRight(b.String(), "\n")
}

// buildDiffSection is never trimmed and never empty when Build is
// called at all (Reviewer short-circuits on an empty Diff — RFC-0002).
func buildDiffSection(diff domain.Diff) string {
	return "Diff:\n" + diff.Patch
}

// buildOutputSchema is independent of every other section: it defines
// the wire contract Validator parses, not anything about this review's
// content. Matches domain.Review (RFC-0001 Version 0.3): a top-level
// summary/suggestions/questions alongside findings, each finding
// carrying its own confidence — not fabricated by Validator if omitted.
func buildOutputSchema() string {
	return "Output Schema:\n" +
		"Respond with JSON only, matching this schema:\n" +
		`{"summary":"...","findings":[{"severity":"error|warning|info","category":"architecture|security|style|correctness","file":"...","line":0,"message":"...","confidence":"high|medium|low","suggestion":"...","references":[{"path":"...","score":0.0}],"evidence":[{"document":"...","excerpt":"..."}]}],"suggestions":["..."],"questions":["..."]}` +
		"\n\n" +
		"summary is one or two sentences on the change overall. suggestions are holistic recommendations not tied to a specific file/line. questions are things you are not certain enough about to state as a finding. Omit confidence, suggestions, or questions rather than guessing when you are not sure. " +
		"evidence backs a finding with an exact quote: document must be one of the paths shown above (in Architecture & Documentation, Engineering Rules, Related ADRs, Related PRs, or Related Issues), and excerpt must be copied verbatim from that path's text shown above — never paraphrased, never invented. Omit evidence (an empty array) when no shown text directly supports the finding."
}

// flatten turns a ContextPackage into priority-ranked items.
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
//
// Context items whose Path is one of the diff's own changed files are
// dropped. Sprint 6 Milestone 3 dogfooding found retrieval routinely
// returning the change under review as its own grounding: reviewing
// engineering@3ebf16d, the six highest-scoring context chunks (0.80,
// 0.72, 0.62, 0.52, 0.47, 0.18) were all KERNEL_POLICY.md — the file the
// diff adds — and ai-memory@658dcbf likewise got back its own new
// GO_SDK.md and rfcs/0004-public-sdk.md. That is circular grounding:
// the model already has every changed file in full in the Diff section,
// so re-showing them as "context" spends budget that documented
// decisions elsewhere in the repository should have had, and lets a
// finding cite the very text under review as though it were established
// prior art. Changed paths remain valid Reference targets (Validator
// accepts them from the diff) — they just can't be their own evidence.
func flatten(pkg memory.ContextPackage, diff domain.Diff) []item {
	changed := map[string]bool{}
	for _, p := range diff.Paths() {
		changed[p] = true
	}

	var items []item
	add := func(label string, priority int, files []memory.FileContext) {
		for _, f := range files {
			if changed[f.Path] {
				continue
			}
			items = append(items, item{Label: label, Path: f.Path, Snippet: f.Snippet, Score: f.Score, Priority: priority})
		}
	}
	add(labelRules, 95, pkg.Rules)
	add(labelADRs, 90, pkg.ADRs)
	add(labelPRs, 75, pkg.RelatedPRs)
	add(labelIssues, 75, pkg.RelatedIssues)
	add(labelArchitecture, 60, pkg.RelevantFiles)
	return items
}

// trim sorts items by descending priority and keeps items until budget
// is spent — lower-priority items are dropped individually, never a
// whole label's group at once (RFC-0002).
//
// Within one priority tier, items are ordered by descending relevance
// score. Sprint 6 Milestone 3 dogfooding found sorting on Priority
// alone left AI Memory's own grouping order intact inside the
// RelevantFiles tier (which flatten collapses to a single priority), so
// prompts listed context in an order relevance had nothing to do with —
// reviewing engineering@3ebf16d the emitted sequence ran 0.21, 0.19,
// 0.33, 0.27, 0.20, 0.80, ... putting the single most relevant chunk
// sixth. Presentation order is the visible half of the problem; the
// consequential half is that a stable sort makes the budget cut on
// arrival order, dropping a 0.80 chunk to keep a 0.19 one that merely
// came first.
func trim(items []item, budget int) []item {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Priority != items[j].Priority {
			return items[i].Priority > items[j].Priority
		}
		return items[i].Score > items[j].Score
	})

	var kept []item
	spent := 0
	for _, it := range items {
		cost := len(it.Snippet) + len(it.Path)
		if spent+cost > budget {
			continue
		}
		kept = append(kept, it)
		spent += cost
	}
	return kept
}

func groupByLabel(items []item) map[string][]item {
	byLabel := map[string][]item{}
	for _, it := range items {
		byLabel[it.Label] = append(byLabel[it.Label], it)
	}
	return byLabel
}
