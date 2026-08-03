package domain

// Prompt is PromptBuilder's output and Provider's input — a supporting
// type RFC-0001 assumed but left undefined (Section 9), same as Diff and
// Completion.
type Prompt struct {
	Text string // fully assembled, provider-agnostic prompt text
}

// Completion is a Provider's raw output — expected to contain JSON
// matching Validator's Finding[] schema, but not yet trusted until
// Validator checks it.
type Completion struct {
	Text  string
	Usage Usage
}

// Usage is token accounting for one Provider.Complete call —
// observational only (RFC-0003): no budget enforcement, just enough to
// answer "what did this review cost" from a ReviewSession later. Zero
// value for a Provider implementation that doesn't report usage.
type Usage struct {
	InputTokens  int
	OutputTokens int
}
