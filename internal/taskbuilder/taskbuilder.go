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

	"github.com/truelogics/ai-review/internal/domain"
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
// derived, unlike a file path. Sorted alphabetically so the same patch
// always yields the same token order, regardless of scan order.
func extractMentions(patch string) []string {
	seen := map[string]bool{}
	var words []string
	for _, line := range strings.Split(patch, "\n") {
		if len(line) == 0 || (line[0] != '+' && line[0] != '-') {
			continue // only changed lines carry signal beyond the file path
		}
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue // file-header lines, not content
		}
		for _, word := range identifierPattern.FindAllString(line, -1) {
			w := strings.ToLower(word)
			if seen[w] {
				continue
			}
			seen[w] = true
			words = append(words, w)
		}
	}
	sort.Strings(words)
	if len(words) > maxMentions {
		words = words[:maxMentions]
	}
	return words
}
