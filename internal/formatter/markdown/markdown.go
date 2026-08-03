// Package markdown implements engine.Formatter: v1's only output shape
// (RFC-0001 Non-Goals; RFC-0002's Formatter section).
package markdown

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/truelogics/ai-review/internal/domain"
)

// Formatter implements engine.Formatter.
type Formatter struct{}

// New returns a Formatter.
func New() *Formatter {
	return &Formatter{}
}

var severityRank = map[domain.Severity]int{
	domain.SeverityError:   0,
	domain.SeverityWarning: 1,
	domain.SeverityInfo:    2,
}

var severityTitle = map[domain.Severity]string{
	domain.SeverityError:   "Error",
	domain.SeverityWarning: "Warning",
	domain.SeverityInfo:    "Info",
}

// Format implements engine.Formatter: findings grouped by file, sorted
// within each file by line, files ordered by their highest-severity
// finding first (RFC-0002).
func (f *Formatter) Format(ctx context.Context, review domain.Review) ([]byte, error) {
	var b strings.Builder
	b.WriteString("# Review\n\n")

	counts := map[domain.Severity]int{}
	for _, finding := range review.Findings {
		counts[finding.Severity]++
	}
	fmt.Fprintf(&b, "## Summary\n\n%d finding(s): %d error, %d warning, %d info.\n\n",
		len(review.Findings), counts[domain.SeverityError], counts[domain.SeverityWarning], counts[domain.SeverityInfo])

	b.WriteString("## Findings\n\n")
	if len(review.Findings) == 0 {
		b.WriteString("No findings.\n")
		return []byte(b.String()), nil
	}

	for _, file := range orderedFiles(review.Findings) {
		findings := byFile(review.Findings, file)
		for _, finding := range findings {
			fmt.Fprintf(&b, "### %s: %s:%d\n\n", severityTitle[finding.Severity], finding.File, finding.Line)
			fmt.Fprintf(&b, "**Message:** %s\n\n", finding.Message)
			if finding.Suggestion != "" {
				fmt.Fprintf(&b, "**Suggestion:** %s\n\n", finding.Suggestion)
			}
			if len(finding.References) > 0 {
				b.WriteString("**References:**\n")
				for _, ref := range finding.References {
					fmt.Fprintf(&b, "- %s (score %.2f)\n", ref.Path, ref.Score)
				}
				b.WriteString("\n")
			}
		}
	}

	return []byte(b.String()), nil
}

// orderedFiles returns each finding's File, deduplicated, ordered by
// the highest-severity finding it contains (errors first).
func orderedFiles(findings []domain.Finding) []string {
	best := map[string]int{}
	var files []string
	for _, finding := range findings {
		if _, seen := best[finding.File]; !seen {
			files = append(files, finding.File)
			best[finding.File] = severityRank[finding.Severity]
		} else if r := severityRank[finding.Severity]; r < best[finding.File] {
			best[finding.File] = r
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return best[files[i]] < best[files[j]] })
	return files
}

// byFile returns file's findings, sorted by line number.
func byFile(findings []domain.Finding, file string) []domain.Finding {
	var out []domain.Finding
	for _, finding := range findings {
		if finding.File == file {
			out = append(out, finding)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}
