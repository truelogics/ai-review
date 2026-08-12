// Package taskbuilder implements engine.TaskBuilder deterministically —
// no second LLM call, per RFC-0002: the same Diff always produces the
// same ReviewTask.Description.
package taskbuilder

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/truelogics/engineering-review/internal/domain"
)

// Builder implements engine.TaskBuilder.
type Builder struct{}

// New returns a deterministic Builder.
func New() *Builder {
	return &Builder{}
}

var statusOrder = []string{"added", "modified", "deleted"}
var statusLabel = map[string]string{"added": "Added", "modified": "Modified", "deleted": "Deleted"}

// maxMentions bounds how many extracted identifiers feed the task
// string — a large diff shouldn't produce an unbounded query.
const maxMentions = 40

var identifierPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]{2,}`)

// Build implements engine.TaskBuilder.
//
// Description was originally just a file-status list ("Modified:
// path.go") — RFC-0002's own Trade-offs section flagged this as
// possibly "a weaker AI Memory query than a well-written natural-
// language summary," to revisit once real reviews showed whether it
// actually mattered. Dogfooding (Sprint 4 Milestone 5) confirmed it did,
// decisively: across three real repositories, a file-path-only query
// missed the exact RFC/rule a grounded review needed, three-for-three,
// while a natural-language query about the actual change found it
// immediately. This adds a second, still fully deterministic signal —
// distinctive identifiers pulled from the diff's own changed lines — so
// the same Diff always produces the same, richer Description, with no
// LLM call and no loss of reproducibility.
func (b *Builder) Build(ctx context.Context, diff domain.Diff) (domain.ReviewTask, error) {
	if len(diff.Files) == 0 {
		return domain.ReviewTask{}, fmt.Errorf("taskbuilder: empty diff")
	}

	byStatus := map[string][]string{}
	for _, f := range diff.Files {
		byStatus[f.Status] = append(byStatus[f.Status], f.Path)
	}

	var parts []string
	for _, status := range statusOrder {
		paths := byStatus[status]
		if len(paths) == 0 {
			continue
		}
		sort.Strings(paths)
		parts = append(parts, fmt.Sprintf("%s: %s", statusLabel[status], strings.Join(paths, ", ")))
	}

	if mentions := extractMentions(diff.Patch); len(mentions) > 0 {
		parts = append(parts, "Mentions: "+strings.Join(mentions, " "))
	}

	return domain.ReviewTask{
		Diff:        diff,
		Description: strings.Join(parts, "; "),
	}, nil
}

// extractMentions pulls distinctive identifiers out of a diff's changed
// lines (added or removed, not context) — deterministic and content-
// derived, unlike a file path.
//
// Terms are ranked by distinctiveness before the maxMentions cap is
// applied, not sorted alphabetically. Sprint 6 Milestone 3 dogfooding
// found the alphabetical-then-cap ordering silently destroyed the query:
// reviewing engineering@3ebf16d (adding KERNEL_POLICY.md), all 40
// surviving terms began with a-c ("about acceptable accumulates ...
// code compatibility") and not one distinctive word from the change
// ("kernel", "policy", "consumer", "driven") reached AI Memory at all;
// reviewing ai-memory@0484b87 the cap fell at "keywords", losing
// "retriever", "stopword", "tokenizer". The sort key was alphabetical —
// chosen for determinism — but alphabetical order is unrelated to
// relevance, so the cap kept whichever terms happened to sort early.
//
// Compound identifiers are split into their component words rather than
// queried whole. AI Memory indexes markdown prose, so a compound token
// like "TestAddRepositoryIsIdempotent" cannot match anything in the
// index no matter how distinctive it looks — an earlier revision of
// this fix ranked such tokens highest (they are the longest identifiers
// in any Go diff) and measurably *narrowed* retrieval: reviewing
// ai-memory@658dcbf, unique documents retrieved fell from 11 to 8 and
// the top score from 0.37 to 0.14. Splitting it into "add", "repository",
// "idempotent" contributes words the index actually contains, and the
// components of a compound identifier are exactly this repository's
// domain vocabulary.
//
// distinctiveness then scores a term the way a reader would: a word
// lifted out of a code identifier is domain vocabulary and says more
// than a word that only ever appeared as prose, and a long word says
// more than a short one. This preserves determinism completely — the
// same patch still always yields the same terms in the same order —
// while making the cap drop the least informative terms instead of the
// alphabetically unlucky ones.
func extractMentions(patch string) []string {
	fromIdentifier := map[string]bool{}
	var words []string
	for _, line := range strings.Split(patch, "\n") {
		if len(line) == 0 || (line[0] != '+' && line[0] != '-') {
			continue // only changed lines carry signal beyond the file path
		}
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue // file-header lines, not content
		}
		for _, token := range identifierPattern.FindAllString(line, -1) {
			// Split on the original form: lowercasing first would erase
			// the CamelCase boundaries that separate "TaskBuilder" into
			// "task" and "builder".
			parts := splitIdentifier(token)
			compound := len(parts) > 1
			for _, part := range parts {
				if len(part) < 3 {
					continue // too short to narrow anything down
				}
				if _, seen := fromIdentifier[part]; !seen {
					words = append(words, part)
				}
				// A word is domain vocabulary if it was ever lifted out
				// of a compound identifier, even if it also appears as
				// bare prose elsewhere in the diff.
				fromIdentifier[part] = fromIdentifier[part] || compound
			}
		}
	}

	sort.SliceStable(words, func(i, j int) bool {
		si := distinctiveness(words[i], fromIdentifier[words[i]])
		sj := distinctiveness(words[j], fromIdentifier[words[j]])
		if si != sj {
			return si > sj
		}
		if len(words[i]) != len(words[j]) {
			return len(words[i]) > len(words[j])
		}
		return words[i] < words[j]
	})

	if len(words) > maxMentions {
		words = words[:maxMentions]
	}
	return words
}

// distinctiveness ranks how much a term narrows down what a diff is
// about. Deterministic and purely lexical — no corpus, no stopword list
// (AI Memory's Retriever already drops stopwords), and no LLM call, so
// TaskBuilder stays the deterministic stage RFC-0002 requires.
func distinctiveness(word string, domainVocabulary bool) int {
	score := 0
	// A digit inside a word is itself proof of domain vocabulary —
	// ordinary prose doesn't contain "fts5", "sha256" or "utf8", and
	// such a term survives splitIdentifier whole, so it would otherwise
	// be scored as though it were prose.
	if domainVocabulary || containsDigit(word) {
		score += 4
	}
	switch {
	case len(word) >= 10:
		score += 2
	case len(word) >= 7:
		score += 1
	}
	return score
}

func containsDigit(word string) bool {
	for _, r := range word {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// splitIdentifier breaks a token into the lowercase words it is built
// from, splitting on underscores and CamelCase boundaries and keeping
// digits attached to the letters they follow ("fts5", "sha256" are real
// terms, "fts"+"5" are not). A token that is already a single plain
// word comes back as itself, so ordinary prose passes through
// unchanged. Consecutive capitals are treated as one acronym, with the
// last capital starting a new word when a lowercase run follows it
// ("SDKConfig" -> "sdk", "config").
func splitIdentifier(token string) []string {
	var parts []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}

	runes := []rune(token)
	for i, r := range runes {
		switch {
		case r == '_':
			flush()
		case r >= 'A' && r <= 'Z':
			prev := rune(0)
			if i > 0 {
				prev = runes[i-1]
			}
			next := rune(0)
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			// Start a new word at a lower->upper boundary ("taskBuilder")
			// or at the tail of an acronym run ("SDKConfig").
			if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') ||
				(prev >= 'A' && prev <= 'Z' && next >= 'a' && next <= 'z') {
				flush()
			}
			cur.WriteRune(r)
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return parts
}
