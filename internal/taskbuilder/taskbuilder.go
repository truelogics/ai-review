// Package taskbuilder implements engine.TaskBuilder deterministically —
// no second LLM call, per RFC-0002: the same Diff always produces the
// same ReviewTask.Description.
package taskbuilder

import (
	"context"
	"fmt"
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

// Build implements engine.TaskBuilder.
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

	return domain.ReviewTask{
		Diff:        diff,
		Description: strings.Join(parts, "; "),
	}, nil
}
