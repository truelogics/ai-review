package domain

// Severity mirrors AI Memory's Rule severity concept
// (KERNEL_REQUIREMENTS.md #7), not yet queryable there, but the shape
// this engine's own Findings already carry regardless.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

var severityRank = map[Severity]int{
	SeverityError:   0,
	SeverityWarning: 1,
	SeverityInfo:    2,
}

// AtLeastAsSevereAs reports whether s is at least as severe as other
// (lower or equal rank) — e.g. SeverityError.AtLeastAsSevereAs(SeverityWarning)
// is true. An unrecognized Severity ranks below every known one, so it
// never satisfies a threshold — never silently treated as more severe
// than intended.
func (s Severity) AtLeastAsSevereAs(other Severity) bool {
	sRank, sKnown := severityRank[s]
	otherRank, otherKnown := severityRank[other]
	if !sKnown || !otherKnown {
		return false
	}
	return sRank <= otherRank
}

// Category groups a Finding. Open which categories v1 actually needs
// (RFC-0001 Section 9) — the type exists so Findings are groupable
// without inventing an enum that implementation will immediately
// outgrow.
type Category string

const (
	CategoryArchitecture Category = "architecture"
	CategorySecurity     Category = "security"
	CategoryStyle        Category = "style"
	CategoryCorrectness  Category = "correctness"
)

// Confidence is how sure a Provider is that a specific Finding is real
// and actionable (RFC-0001 Version 0.3). Empty when a Provider doesn't
// report one, or reports something Validator doesn't recognize —
// Formatter omits the line rather than fabricating a default.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// Reference points a Finding back at whatever AI Memory result or diff
// file justified it — Validator's anti-hallucination check keeps only
// References that match a real path.
type Reference struct {
	Path  string
	Score float64
}

// Evidence grounds a Finding in a specific, checkable passage — the
// difference between "the reviewer says so" and "here is the exact text
// that says so" (Sprint 6 Milestone 2, the Evidence Engine). Validator
// only keeps an Evidence entry once it has verified Excerpt actually
// appears in the content AI Memory returned for Document; it never
// passes a Provider's claim through unverified.
type Evidence struct {
	// Document is the path Excerpt was found in — always a real
	// memory.ContextPackage path, never a diff-only path (the diff
	// itself needs no separate evidence layer; Evidence exists to prove
	// a claim about retrieved knowledge, not about the change itself).
	Document string
	// Section names the heading Excerpt falls under. Always empty
	// today: memory.ContextPackage exposes no heading/section data for
	// Validator to verify this against, so no implementation here
	// invents one — see KERNEL_REQUIREMENTS.md's Evidence Engine
	// section. The field stays so a future ContextPackage that does
	// expose it needs no shape change here.
	Section string
	// Excerpt is the exact text Validator confirmed is present in
	// Document's retrieved content — never a paraphrase.
	Excerpt string
	// Confidence reflects how strong Validator's match was (High: exact
	// containment; Medium: a looser but still verified containment) —
	// Validator's own judgment, not a Provider's self-report, since a
	// Provider has no way to know whether its excerpt is genuinely
	// present versus merely plausible.
	Confidence Confidence
}

// Finding is one reviewer comment — always typed, never bare prose.
type Finding struct {
	Severity   Severity
	Category   Category
	File       string
	Line       int
	Message    string
	Confidence Confidence
	Suggestion string
	References []Reference
	Evidence   []Evidence
}

// ReviewTask is TaskBuilder's output — a diff plus enough identity to
// build an AI Memory task string from it.
type ReviewTask struct {
	Diff        Diff
	Description string
}

// Review is what Validator produces and Formatter renders — Findings
// plus a holistic layer they don't capture on their own (RFC-0001
// Version 0.3).
type Review struct {
	Task ReviewTask
	// Summary is one or two sentences on the change and this review's
	// overall take — a human's first read, not a restatement of
	// Findings.
	Summary  string
	Findings []Finding
	// Suggestions are holistic recommendations not anchored to one
	// file/line — distinct from a Finding, which is always located.
	Suggestions []string
	// Questions are things the reviewer isn't certain enough about to
	// state as a Finding — open questions for the change's author.
	Questions []string
}
