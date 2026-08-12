// Package signals computes Engineering Signals for retrieved rules —
// facts about candidate knowledge, derived from the artifacts and the
// diff, deterministically.
//
// It is the Sprint 10 experimental stage: the only thing that changes
// between the experiment's arms is whether these signals reach the
// prompt. Everything else in the pipeline is identical.
//
// Per engineering/KERNEL_POLICY.md Rule #7 and ENGINEERING_SIGNALS.md,
// this package annotates and scores. It never selects or discards. A
// caller could order rules by any of these signals, or ignore them
// entirely, and reach a different answer from the same output — which
// is the test that what is produced here is facts rather than a
// decision.
//
// It lives in ai-review, not in the kernel, deliberately: nothing has
// yet proven these signals improve anything, and KERNEL_POLICY Rule #6
// requires a validated consumer capability before promotion. If Sprint
// 10 shows they help, the computation moves to pkg/memory and the
// policy stays here.
package signals

import (
	"sort"
	"strings"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/domain"
)

// RuleSignal is what is known about one candidate rule, beyond its text.
type RuleSignal struct {
	Path       string
	Repository string
	// RetrievalScore is AI Memory's own score. Zero for a rule selected
	// purely because its scope matched, which is the common case
	// (ai-memory RFC-0005) and is exactly why more signals are needed.
	RetrievalScore float64
	// TermOverlap is the fraction of the rule's distinctive terms that
	// appear in the diff's changed lines, in [0,1].
	TermOverlap float64
	// MatchedTerms are the rule terms actually found in the diff — the
	// checkable part of TermOverlap, so a reader can see why a rule
	// scored what it did rather than trusting the number.
	MatchedTerms []string
	// TouchesChangedPath reports whether the rule names one of the
	// changed files or directories in its own text.
	TouchesChangedPath bool
}

// ForRules computes a signal per rule. Order is preserved: sorting is a
// policy decision and belongs to the caller (Rule #7).
func ForRules(rules []memory.FileContext, diff domain.Diff) []RuleSignal {
	changed := changedLineText(diff.Patch)
	changedTokens := tokenSet(changed)
	paths := diff.Paths()

	out := make([]RuleSignal, 0, len(rules))
	for _, rule := range rules {
		terms := distinctiveTerms(rule.Snippet)

		var matched []string
		for _, t := range terms {
			if changedTokens[t] {
				matched = append(matched, t)
			}
		}
		sort.Strings(matched)

		overlap := 0.0
		if len(terms) > 0 {
			overlap = float64(len(matched)) / float64(len(terms))
		}

		out = append(out, RuleSignal{
			Path:               rule.Path,
			Repository:         rule.Repository,
			RetrievalScore:     rule.Score,
			TermOverlap:        overlap,
			MatchedTerms:       matched,
			TouchesChangedPath: mentionsAnyPath(rule.Snippet, paths),
		})
	}
	return out
}

// changedLineText returns only the added and removed lines of a patch —
// the change itself, not its surrounding context, which would dilute
// every overlap measurement with code nobody touched.
func changedLineText(patch string) string {
	var b strings.Builder
	for _, line := range strings.Split(patch, "\n") {
		if len(line) == 0 || (line[0] != '+' && line[0] != '-') {
			continue
		}
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		b.WriteString(line[1:])
		b.WriteByte('\n')
	}
	return b.String()
}

// commonWords are dropped before measuring overlap. A rule and a diff
// both containing "the" says nothing; both containing "fallback" says a
// great deal. Kept deliberately short — an aggressive list would start
// encoding judgements about which words matter, which is the caller's
// business.
var commonWords = map[string]bool{
	"the": true, "and": true, "for": true, "that": true, "this": true,
	"with": true, "not": true, "are": true, "its": true, "from": true,
	"has": true, "have": true, "was": true, "were": true, "any": true,
	"all": true, "can": true, "must": true, "never": true, "always": true,
	"which": true, "when": true, "what": true, "than": true, "then": true,
	"there": true, "their": true, "them": true, "they": true, "you": true,
	"one": true, "two": true, "own": true, "out": true, "into": true,
	"every": true, "each": true, "how": true, "why": true, "because": true,
	"a": true, "an": true, "is": true, "it": true, "to": true, "of": true,
	"in": true, "on": true, "or": true, "as": true, "at": true, "by": true,
	"be": true, "so": true, "if": true, "no": true, "do": true, "does": true,
}

// distinctiveTerms extracts the words of a rule worth matching against a
// diff: at least four characters, not a common word, deduplicated.
func distinctiveTerms(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, tok := range tokenize(text) {
		if len(tok) < 4 || commonWords[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	sort.Strings(out)
	return out
}

func tokenSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, tok := range tokenize(text) {
		set[tok] = true
	}
	return set
}

// tokenize lowercases and splits on anything that isn't a letter or
// digit, so `fmt.Errorf("memory: %w"` yields fmt, errorf, memory, w.
func tokenize(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9')
	})
}

// mentionsAnyPath reports whether text names one of the changed paths,
// or a directory containing one. A rule that names `internal/store` is
// more likely to bear on a change to `internal/store/user.go` than one
// that names nothing in the change at all.
func mentionsAnyPath(text string, paths []string) bool {
	lower := strings.ToLower(text)
	for _, p := range paths {
		p = strings.ToLower(p)
		if strings.Contains(lower, p) {
			return true
		}
		if dir := parentDir(p); dir != "" && strings.Contains(lower, dir) {
			return true
		}
	}
	return false
}

func parentDir(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return ""
	}
	return path[:i]
}
