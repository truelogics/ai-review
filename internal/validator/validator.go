// Package validator implements engine.Validator: the first
// anti-hallucination layer (RFC-0002) — every Finding.Reference must
// point at a path AI Memory or the diff actually returned, or it's
// dropped. Also normalizes Finding.Confidence (RFC-0001 Version 0.3):
// an unrecognized or missing value becomes empty, never a fabricated
// default.
package validator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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

type rawEvidence struct {
	Document string `json:"document"`
	Excerpt  string `json:"excerpt"`
}

type rawFinding struct {
	Severity   string         `json:"severity"`
	Category   string         `json:"category"`
	File       string         `json:"file"`
	Line       int            `json:"line"`
	Message    string         `json:"message"`
	Confidence string         `json:"confidence"`
	Suggestion string         `json:"suggestion"`
	References []rawReference `json:"references"`
	Evidence   []rawEvidence  `json:"evidence"`
}

type rawPayload struct {
	Summary     string       `json:"summary"`
	Findings    []rawFinding `json:"findings"`
	Suggestions []string     `json:"suggestions"`
	Questions   []string     `json:"questions"`
}

var validConfidence = map[string]domain.Confidence{
	"high":   domain.ConfidenceHigh,
	"medium": domain.ConfidenceMedium,
	"low":    domain.ConfidenceLow,
}

// Validate implements engine.Validator.
func (v *Validator) Validate(ctx context.Context, raw domain.Completion, pkg memory.ContextPackage, diff domain.Diff) (domain.Review, error) {
	var payload rawPayload
	if err := json.Unmarshal([]byte(raw.Text), &payload); err != nil {
		return domain.Review{}, fmt.Errorf("validator: parse provider output: %w", err)
	}

	valid := realPaths(pkg, diff)
	snippets := snippetsByPath(pkg)

	findings := make([]domain.Finding, 0, len(payload.Findings))
	for _, rf := range payload.Findings {
		var refs []domain.Reference
		for _, rr := range rf.References {
			if valid[rr.Path] {
				refs = append(refs, domain.Reference{Path: rr.Path, Score: rr.Score})
			}
		}
		var evidence []domain.Evidence
		for _, re := range rf.Evidence {
			snippet, ok := snippets[re.Document]
			if !ok {
				continue // not a real memory.ContextPackage path — dropped, same as an unverifiable Reference
			}
			confidence, ok := matchEvidence(re.Excerpt, snippet)
			if !ok {
				continue // Excerpt doesn't actually appear in what AI Memory returned for Document
			}
			evidence = append(evidence, domain.Evidence{Document: re.Document, Excerpt: cleanExcerpt(re.Excerpt), Confidence: confidence})
		}
		findings = append(findings, domain.Finding{
			Severity:   domain.Severity(rf.Severity),
			Category:   domain.Category(rf.Category),
			File:       rf.File,
			Line:       rf.Line,
			Message:    rf.Message,
			Confidence: validConfidence[rf.Confidence], // zero value ("") if unrecognized/missing
			Suggestion: rf.Suggestion,
			References: refs,
			Evidence:   evidence,
		})
	}

	return domain.Review{
		Summary:     payload.Summary,
		Findings:    findings,
		Suggestions: payload.Suggestions,
		Questions:   payload.Questions,
	}, nil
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

// snippetsByPath maps each ContextPackage path to the Snippet text
// PromptBuilder actually showed the Provider for it — the only content
// Evidence can be verified against (RFC-0004's ContextPackage exposes no
// fuller document/chunk content; see KERNEL_REQUIREMENTS.md). Diff paths
// are deliberately excluded: they carry no Snippet, so they can never
// back an Evidence claim, only a Reference. A path appearing in more
// than one group keeps its first Snippet.
func snippetsByPath(pkg memory.ContextPackage) map[string]string {
	snippets := map[string]string{}
	add := func(files []memory.FileContext) {
		for _, f := range files {
			if _, ok := snippets[f.Path]; !ok {
				snippets[f.Path] = f.Snippet
			}
		}
	}
	add(pkg.RelevantFiles)
	add(pkg.ADRs)
	add(pkg.Rules)
	add(pkg.RelatedIssues)
	add(pkg.RelatedPRs)
	return snippets
}

// matchEvidence reports whether excerpt is genuinely present in snippet
// — the only verification Validator can do, since snippet (an FTS5
// highlight, "**term**"-wrapped and "..."-truncated) is itself the only
// content available (see snippetsByPath). Confidence reflects which
// direction the containment ran: High when excerpt is found inside the
// (usually longer) snippet, Medium when snippet is found inside a
// broader excerpt the Provider quoted. Neither direction matching means
// the claim is unverifiable and the caller drops it — never shown as
// low-confidence evidence, since "evidence we couldn't verify" is not
// evidence at all.
func matchEvidence(excerpt, snippet string) (domain.Confidence, bool) {
	normExcerpt := normalizeForMatch(excerpt)
	normSnippet := normalizeForMatch(snippet)
	if normExcerpt == "" || normSnippet == "" {
		return "", false
	}
	if strings.Contains(normSnippet, normExcerpt) {
		return domain.ConfidenceHigh, true
	}
	if strings.Contains(normExcerpt, normSnippet) {
		return domain.ConfidenceMedium, true
	}
	return "", false
}

// cleanExcerpt strips FTS5 snippet markup a verbatim-quoting Provider
// naturally copies along with the real text it's echoing (PromptBuilder
// shows Snippet, "**"-highlighted, exactly as FTS5 produced it — see
// KERNEL_REQUIREMENTS.md's Evidence Engine section) — a real reviewer
// reading Formatter's output should see a clean quote, not raw markdown
// asterisks the retrieval layer added for a terminal's benefit. Also
// collapses embedded newlines from a Snippet spanning a source line
// break, so Formatter's %q rendering shows one readable line, not a
// literal "\n" escape.
func cleanExcerpt(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	return strings.Join(strings.Fields(s), " ")
}

// normalizeForMatch strips FTS5 snippet markup ("**", "...") and
// collapses whitespace/case so a Provider's quoted excerpt can be
// compared against the raw snippet text without either side's
// formatting causing a spurious mismatch.
func normalizeForMatch(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "...", " ")
	return strings.Join(strings.Fields(s), " ")
}
