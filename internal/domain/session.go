package domain

import "github.com/truelogics/engineering-kernel/pkg/memory"

// ReviewSession is one review run end to end — every intermediate
// artifact Reviewer produces, attached to one object: what was asked
// for, what was found, and everything in between (RFC-0001 Section 9,
// Version 0.2). Exists so a run can be traced, logged, measured, and
// replayed, not just handed back as a final answer.
type ReviewSession struct {
	Target           ReviewTarget
	Diff             Diff
	Task             ReviewTask
	Context          memory.ContextPackage
	Prompt           Prompt
	ProviderResponse Completion
	Review           Review
	Output           []byte
}
