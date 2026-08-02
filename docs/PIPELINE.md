---
doc: PIPELINE
audience: [human, agent]
status: draft
owner: ai-review
last_reviewed: 2026-08-03
---

# Pipeline

> Design only — nothing here is implemented. Answers one question: how
> does a review flow through the system, end to end? Companion to
> [`ARCHITECTURE.md`](../ARCHITECTURE.md) and
> [`KERNEL_REQUIREMENTS.md`](../KERNEL_REQUIREMENTS.md), which this
> document refines now that AI Memory Sprint 3 shipped `pkg/memory` — the
> facade `ARCHITECTURE.md` wrote around as a gap is now real (see AI
> Memory's `docs/sdk/GO_SDK.md`, RFC-0004).

## The flow

```
Developer
   │
   ▼
Git Diff              which files changed, and how (git, not GitHub)
   │
   ▼
Task Builder           diff -> one AI Memory query (or several)
   │
   ▼
AI Memory              pkg/memory.Context(ctx, task) — the kernel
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
Formatter               Findings -> Markdown (v1's only output shape)
   │
   ▼
Developer
```

Ten stages, but only one of them talks to a network before the LLM call:
none. Diff Reader, Task Builder, and Formatter are pure, local, and
deterministic; AI Memory is a Go function call in-process
(`ARCHITECTURE.md`'s "why a library, not a server" still holds); Provider
is the only stage that leaves the machine.

## Naming, reconciled with `ARCHITECTURE.md`

`ARCHITECTURE.md` (written before Sprint 3, when `pkg/memory` was still a
gap) used slightly different names for the same stages. This document is
the current source of truth for naming; `ARCHITECTURE.md` should be
updated to match in a follow-up pass rather than read as contradicting
this one:

| This document      | `ARCHITECTURE.md`   | Same stage? |
|---------------------|----------------------|-------------|
| Diff Reader          | Diff Reader          | yes |
| Task Builder         | Context Requester    | yes — renamed: it builds a `task` string, AI Memory's actual input shape (`pkg/memory.Context(ctx, task string)`), not an abstract "request" |
| AI Memory            | AI Memory            | yes — now a real call, `pkg/memory.Context`, not a placeholder |
| Context Package      | Context Package      | yes — now has a concrete shape: `memory.ContextPackage`, plus the diff |
| Prompt Builder       | Prompt Builder       | yes |
| Provider             | LLM                  | yes — renamed to name the abstraction, not one implementation |
| Structured Findings + Formatter | Review    | split in two — see below |

## Stages

### Diff Reader

Takes a git ref range (`main...HEAD`, or a single commit for local,
uncommitted-diff review) and returns changed files and their diffs. Pure
git — `git diff --name-status` plus `git diff` for hunks. No GitHub API
call; a PR is "a diff between two refs" at this stage, matching
`VISION.md`'s non-goals and `ARCHITECTURE.md`'s original reasoning.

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

### AI Memory

Not part of this repo. Exactly one call: `pkg/memory.Context(ctx, task)`,
returning a `ContextPackage` (`RelevantFiles`, `ADRs`, `Rules`,
`RelatedIssues`, `RelatedPRs`). Everything upstream of this stage exists
to produce a good `task` string; everything downstream exists to consume
`ContextPackage` well. AI Review does not call `Search`, `Index`, or
`Sync` mid-review — indexing the target repo (and `engineering/`
alongside it, per `KERNEL_REQUIREMENTS.md` #3) is a precondition this
pipeline assumes is already satisfied, not a stage of a single review run.

### Context Package

The diff plus AI Memory's `ContextPackage`, combined into one payload for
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
in AI Memory estimates token size today; that responsibility lives here,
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

### Formatter

Structured Findings rendered into one shape. v1 renders Markdown only —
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
  real need pushes some of it into AI Memory instead.
- **#5 — diff-range input**: Diff Reader shells out to git directly for
  now; still open whether `internal/collector/filesystem` should expose
  this generically once a second consumer wants it too.
- **#6 — path-glob-scoped rule lookup**: Task Builder can only ask AI
  Memory to keyword-search Rules today, not "rules whose `applies_to`
  matches these changed paths." Real gap, not blocking a first version.
- **#13 — branch semantics for context**: whether `ContextPackage`
  reflects `main`'s indexed state or the PR branch's is still undecided;
  matters once this pipeline runs against a real, moving repository
  instead of a fixed local diff.
