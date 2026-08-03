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

// Reference points a Finding back at whatever AI Memory result or diff
// file justified it — Validator's anti-hallucination check keeps only
// References that match a real path.
type Reference struct {
	Path  string
	Score float64
}

// Finding is one reviewer comment — always typed, never bare prose.
type Finding struct {
	Severity   Severity
	Category   Category
	File       string
	Line       int
	Message    string
	Suggestion string
	References []Reference
}

// ReviewTask is TaskBuilder's output — a diff plus enough identity to
// build an AI Memory task string from it.
type ReviewTask struct {
	Diff        Diff
	Description string
}

// Review is what Validator produces and Formatter renders.
type Review struct {
	Task     ReviewTask
	Findings []Finding
}
