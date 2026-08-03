// Package validator implements engine.Validator: the first
// anti-hallucination layer (RFC-0002) — every Finding.Reference must
// point at a path AI Memory or the diff actually returned, or it's
// dropped.
package validator

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/truelogics/ai-memory/pkg/memory"
	"github.com/truelogics/ai-review/internal/domain"
)

// Validator implements engine.Validator.
type Validator struct{}

// New returns a Validator.
func New() *Validator {
	return &Validator{}
}

type rawReference struct {
	Path  string  `json:"path"`
	Score float64 `json:"score"`
}

type rawFinding struct {
	Severity   string         `json:"severity"`
	Category   string         `json:"category"`
	File       string         `json:"file"`
	Line       int            `json:"line"`
	Message    string         `json:"message"`
	Suggestion string         `json:"suggestion"`
	References []rawReference `json:"references"`
}

type rawPayload struct {
	Findings []rawFinding `json:"findings"`
}

// Validate implements engine.Validator.
func (v *Validator) Validate(ctx context.Context, raw domain.Completion, pkg memory.ContextPackage, diff domain.Diff) (domain.Review, error) {
	var payload rawPayload
	if err := json.Unmarshal([]byte(raw.Text), &payload); err != nil {
		return domain.Review{}, fmt.Errorf("validator: parse provider output: %w", err)
	}

	valid := realPaths(pkg, diff)

	findings := make([]domain.Finding, 0, len(payload.Findings))
	for _, rf := range payload.Findings {
		var refs []domain.Reference
		for _, rr := range rf.References {
			if valid[rr.Path] {
				refs = append(refs, domain.Reference{Path: rr.Path, Score: rr.Score})
			}
		}
		findings = append(findings, domain.Finding{
			Severity:   domain.Severity(rf.Severity),
			Category:   domain.Category(rf.Category),
			File:       rf.File,
			Line:       rf.Line,
			Message:    rf.Message,
			Suggestion: rf.Suggestion,
			References: refs,
		})
	}

	return domain.Review{Findings: findings}, nil
}

func realPaths(pkg memory.ContextPackage, diff domain.Diff) map[string]bool {
	paths := map[string]bool{}
	for _, p := range diff.Paths() {
		paths[p] = true
	}
	add := func(files []memory.FileContext) {
		for _, f := range files {
			paths[f.Path] = true
		}
	}
	add(pkg.RelevantFiles)
	add(pkg.ADRs)
	add(pkg.Rules)
	add(pkg.RelatedIssues)
	add(pkg.RelatedPRs)
	return paths
}
