---
doc: PIPELINE
audience: [human, agent]
status: draft
owner: engineering-review
last_reviewed: 2026-08-04
---

# Pipeline

> Design only — nothing here is implemented. Answers one question: how
> does a review flow through the system, end to end? Companion to
> [`ARCHITECTURE.md`](../ARCHITECTURE.md), [`KERNEL_REQUIREMENTS.md`](../KERNEL_REQUIREMENTS.md),
> and [`rfcs/0001-engineering-review-engine.md`](../rfcs/0001-engineering-review-engine.md) /
> [`rfcs/0002-review-pipeline.md`](../rfcs/0002-review-pipeline.md), which
> this document is kept in sync with. Updated for RFC-0001's Version 0.2
> amendment (`ReviewTarget`/`ReviewTargetProvider` replace a hardcoded
> diff strategy; `Validator` becomes its own stage).

## The flow

```
Developer
   │
   ▼
ReviewTarget            what to review — WorkingTree, Commit, Branch, PR, Range (RFC-0001 §9)
   │
   ▼
ReviewTargetProvider     resolves the target into a Diff — git today, a host API later
   │
   ▼
Task Builder            diff -> one Engineering Kernel query (or several)
   │
   ▼
Engineering Kernel              pkg/memory.Context(ctx, task) — the kernel
   │
   ▼
Context Package        diff + ContextPackage, one payload
   │
   ▼
Prompt Builder          Context Package -> a structured LLM prompt
   │
   ▼
Provider                Claude, GPT, Gemini, Ollama — swappable
   │
   ▼
Structured Findings     typed data: severity, file, line, message — not prose
   │
   ▼
Validator                checks each Reference against a real ContextPackage/diff path,
                         and each Evidence excerpt against what ContextPackage returned
   │
   ▼
Formatter               Findings -> Markdown (v1's only output shape)
   │
   ▼
Developer
```

Twelve stages, but only one of them talks to a network before the LLM
call: none. `ReviewTargetProvider`, Task Builder, Validator, and
Formatter are pure, local, and deterministic; Engineering Kernel is a Go function
call in-process (`ARCHITECTURE.md`'s "why a library, not a server" still
holds); Provider is the only stage that leaves the machine.

## Naming, reconciled with `ARCHITECTURE.md`

`ARCHITECTURE.md` (written before Sprint 3, when `pkg/memory` was still a
gap) used slightly different names for the same stages. This document is
the current source of truth for naming; `ARCHITECTURE.md` should be
updated to match in a follow-up pass rather than read as contradicting
this one:

| This document      | `ARCHITECTURE.md`   | Same stage? |
|---------------------|----------------------|-------------|
| ReviewTarget + ReviewTargetProvider | Diff Reader | yes — split in two and named as public contracts (RFC-0001 §8, Version 0.2): `ARCHITECTURE.md`'s single "Diff Reader" hardcoded one strategy; this replaces it with a resolvable target plus the component that resolves it |
| Task Builder         | Context Requester    | yes — renamed: it builds a `task` string, Engineering Kernel's actual input shape (`pkg/memory.Context(ctx, task string)`), not an abstract "request" |
| Engineering Kernel            | Engineering Kernel            | yes — now a real call, `pkg/memory.Context`, not a placeholder |
| Context Package      | Context Package      | yes — now has a concrete shape: `memory.ContextPackage`, plus the diff |
| Prompt Builder       | Prompt Builder       | yes |
| Provider             | LLM                  | yes — renamed to name the abstraction, not one implementation |
| Structured Findings + Validator + Formatter | Review | split in three — see below |

## Stages

### ReviewTarget & ReviewTargetProvider

`ReviewTarget` describes *what* to review (`WorkingTree`, `Commit`,
`Branch`, `PullRequest`, `Range` — RFC-0001 §9); `ReviewTargetProvider`
resolves one into a `Diff` (RFC-0001 §8). v1's only target is
`WorkingTreeTarget`, resolved by a git-backed provider that diffs the
working tree against the merge-base with the default branch (RFC-0002)
— pure git, `git diff --name-status` plus `git diff` for hunks, no
GitHub API call. The point of splitting this into two contracts instead
of one hardcoded "Diff Reader" stage: reviewing a PR, a commit, or a
branch later means a new `ReviewTarget` kind and/or a new
`ReviewTargetProvider` implementation (a GitHub-backed one, eventually),
never a change to anything downstream — including `Reviewer` itself,
which never imports a git library or calls a host API directly.

### Task Builder

Turns the diff into the `task` string `pkg/memory.Context` actually takes
— not the diff's raw text (searching for a hunk's exact wording won't
match an ADR discussing the *concept* the diff implements), but a derived
description of *what changed*: the changed file paths (to scope which
repositories/directories matter) plus a short natural-language summary of
the change. Whether that summary comes from a PR description (if one
exists at this stage) or gets generated from the diff itself is open —
same open question `KERNEL_REQUIREMENTS.md` #5 and `ARCHITECTURE.md`'s
Context Requester section already named; not resolved by this document.

### Engineering Kernel

Not part of this repo. Exactly one call: `pkg/memory.Context(ctx, task)`,
returning a `ContextPackage` (`RelevantFiles`, `ADRs`, `Rules`,
`RelatedIssues`, `RelatedPRs`). Everything upstream of this stage exists
to produce a good `task` string; everything downstream exists to consume
`ContextPackage` well. Engineering Review does not call `Search`, `Index`, or
`Sync` mid-review — indexing the target repo (and `engineering/`
alongside it, per `KERNEL_REQUIREMENTS.md` #3) is a precondition this
pipeline assumes is already satisfied, not a stage of a single review run.

### Context Package

The diff plus Engineering Kernel's `ContextPackage`, combined into one payload for
Prompt Builder. Whether the diff and context stay separate fields or get
interleaved (context placed next to the file it's relevant to) is still
open — `KERNEL_REQUIREMENTS.md`'s open question, unchanged by Sprint 3.

### Prompt Builder

Turns a Context Package into an LLM prompt. Not string concatenation —
built from independent sections (context, instructions, rules, diff,
output schema) that can each change without the others shifting. Owns
token-budget management: a large diff plus a large `ContextPackage` can
exceed a model's context window, so something here decides what gets
trimmed and in what priority order (`KERNEL_REQUIREMENTS.md` #4 — nothing
in Engineering Kernel estimates token size today; that responsibility lives here,
not in the kernel, unless a real need later says otherwise).

### Provider

The LLM, behind an abstraction — Claude, GPT, Gemini, Ollama are
implementations of the same shape, not hard-coded. Consistent with AI
Memory's own `EmbeddingProvider` discipline: this repo's architecture
shouldn't hard-code a provider any more than the kernel hard-codes an
embedding one.

### Structured Findings

The Provider is asked for typed data, not Markdown: each finding carries
at minimum a severity, a category, a file and line, a message, and
(optionally) a suggestion and the source document it cites (so "per
ADR-0003" is checkable against `ContextPackage`, not prose the reviewer
has to trust — `KERNEL_REQUIREMENTS.md` #4's "citable structure" gap,
answered on this repo's side rather than the kernel's). This is the split
`ARCHITECTURE.md`'s single "Review" stage didn't make explicit: the model
never outputs the final rendering directly.

### Validator

Runs once, right after the Provider and before Formatter — its own
stage, not logic folded into either neighbor (RFC-0001 §8, Version 0.2).
v1's checks: every `Finding.Reference.Path` must match a real path in
`ContextPackage` or the diff, or it's dropped from that `Finding` (the
`Finding` itself is kept); and (Version 0.4, the Evidence Engine, Sprint
6 Milestone 2) every `Finding.Evidence.Excerpt` must actually appear in
the `Snippet` `ContextPackage` returned for its `Document`, verified by
normalizing away the FTS5 highlight markup (`**`, `...`) both sides
carry — an excerpt that doesn't match is dropped the same way an
unverifiable `Reference` is. `Evidence.Confidence` is Validator's own
judgment of match strength (exact containment vs. looser containment),
never the Provider's self-report — a Provider can't know whether its
own quote is genuine, only Validator, checking against what was actually
retrieved, can say that. `Evidence.Section` is never populated: nothing
in `ContextPackage` gives Validator heading data to verify one against
(`KERNEL_REQUIREMENTS.md` #14). These are the first concrete
anti-hallucination layers; later checks (line numbers, rule ids) are new
logic inside Validator, not changes to Provider or Formatter (RFC-0002).

### Formatter

Structured Findings, now validated, rendered into one shape. v1 renders Markdown only —
a local file or stdout, per the CTO's own scoping (no GitHub PR
comments, no Checks API, no auto-fixes in v1). The point of keeping
Findings structured upstream is that a second renderer (GitHub PR
comments, JSON, SARIF) is a new Formatter, not a pipeline change — not
building one now, just not painting this stage into a corner that
prevents it later.

## What this pipeline explicitly does not do (v1)

No GitHub API calls, no PR comments, no Checks API, no auto-fixes, no
auto-merge, no CI wiring, no web UI, no MCP server. One command
(`review .`), one pass through this pipeline, one Markdown file out.
Everything past that is a later version's problem, not this document's.

## Open questions carried over from `KERNEL_REQUIREMENTS.md`

Unresolved by Sprint 3, still relevant to specific stages above:

- **#4 — token-budget awareness & citable structure**: lives in Prompt
  Builder and Structured Findings respectively, as noted above, until a
  real need pushes some of it into Engineering Kernel instead.
- **#5 — diff-range input**: now addressed by `ReviewTarget`/
  `ReviewTargetProvider` (RFC-0001 §8-9, RFC-0002) rather than left open
  — a `RangeTarget` covers an arbitrary ref range once a
  `ReviewTargetProvider` implementation resolves it; still not built in
  v1 (`WorkingTreeTarget` is the only one that is), and still open
  whether `internal/collector/filesystem` should expose range-diffing
  generically for Engineering Kernel's own use once a second consumer wants it.
- **#6 — path-glob-scoped rule lookup**: Task Builder can only ask AI
  Memory to keyword-search Rules today, not "rules whose `applies_to`
  matches these changed paths." Real gap, not blocking a first version.
- **#13 — branch semantics for context**: whether `ContextPackage`
  reflects `main`'s indexed state or the PR branch's is still undecided;
  matters once this pipeline runs against a real, moving repository
  instead of a fixed local diff.
