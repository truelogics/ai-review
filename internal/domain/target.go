// Package domain holds the Engineering Review Engine's data model
// (RFC-0001 Section 9) — types only, no behavior. Interfaces live in
// internal/engine.
package domain

// ReviewTarget describes what to review. A marker interface; each
// concrete kind below implements it. v1's Reviewer only ever receives a
// WorkingTreeTarget (review .'s default — RFC-0002); the rest exist so
// the ReviewTargetProvider seam (RFC-0001 Section 8) is real, not
// speculative, without committing to building them in v1.
type ReviewTarget interface{}

// WorkingTreeTarget reviews the working tree against the merge-base with
// the repository's default branch — review .'s only target in v1.
type WorkingTreeTarget struct{}

// CommitTarget reviews one commit against its parent. Not resolved by
// any ReviewTargetProvider in v1.
type CommitTarget struct{ Ref string }

// BranchTarget reviews a branch against the default branch. Not
// resolved by any ReviewTargetProvider in v1.
type BranchTarget struct{ Name string }

// PullRequestTarget reviews a hosted pull request. Needs a host-backed
// ReviewTargetProvider (GitHub, etc.) that doesn't exist in v1.
type PullRequestTarget struct{ ID string }

// RangeTarget reviews an arbitrary ref range. Not resolved by any
// ReviewTargetProvider in v1.
type RangeTarget struct{ Base, Head string }
