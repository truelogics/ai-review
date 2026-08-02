---
rfc: 0001
title: "Engineering Review Engine"
status: draft
author: founding-team
created: 2026-08-03
supersedes:
superseded_by:
resulting_adr:
---

# RFC 0001 — Engineering Review Engine

> This is a **Product RFC**, not an implementation RFC — the first of its
> kind in the Engineering OS. AI Memory's RFCs (0001-0004) answered "how
> should the kernel work?" This one answers "what does an Engineering AI
> application need from the kernel, and what should it feel like to use
> one?" Package layout, file structure, and Go implementation details are
> deliberately absent — those belong to RFC-0002 ("Review Pipeline"),
> which follows this one and is expected to change independently of it.
> `VISION.md` already captures this project's problem/solution at a
> product level; this RFC is the layer beneath it — how that vision
> becomes a system, before any code does.
>
> Naming: this document designs the **Engineering Review Engine** — the
> reusable core that reasons about a diff plus engineering context and
> produces findings. **AI Review** (`review .`, a CLI) is its first
> frontend, not the thing itself. A GitHub App, a VS Code extension, or a
> CI check are all future frontends over the same engine; none of them
> should require this RFC to change.

## 1. Problem Statement

Today's AI PR reviewers primarily analyze code diffs in isolation. They
lack engineering context: architecture decisions, coding standards,
historical rationale, and business rules that shaped the code being
changed. The result is reviews that are syntactically plausible but
contextually weak — they can flag a missing null check but not "this
duplicates the auth flow ADR-0003 already rejected," because nothing
told them ADR-0003 exists. A senior engineer reviewing the same diff
carries that context automatically; an automated reviewer without it
is guessing with better grammar.

## 2. Vision

The Engineering Review Engine reviews a code change the way a senior
engineer would: by combining the diff itself with the engineering
knowledge — architecture, decisions, rules, related history — that AI
Memory already makes retrievable, so a review explains not just what
changed but whether it should have, and why.

## 3. Success Criteria

Outcomes, not features:

- Reviews cite architecture documentation when a change touches
  documented components.
- Reviews reference relevant ADRs when a change intersects a past
  decision, and say so explicitly (a citable reference, not an
  unattributed claim).
- Reviews explain **why** a finding matters, not only **what** was
  found — a comment traces back to a rule, a decision, or a stated
  architectural constraint, not to the model's unstated judgment alone.
- Reviews are **reproducible** — the same diff against the same indexed
  knowledge produces materially the same findings, not something that
  reshuffles on every run.
- Reviews are **model-independent** — switching the underlying LLM
  provider changes phrasing, not the engine's contract, its inputs, or
  its output shape.
- A review runs and completes without any network dependency besides
  the one LLM call — no GitHub API, no CI system, no external service
  required to produce a result.

## 4. Non-Goals

Explicitly excluded from this engine, not deferred quietly:

- **Auto-merge or auto-approval.** A human decides; the engine informs.
- **Auto-commit or autonomous fixes.** Findings are suggestions, not
  patches applied on the developer's behalf.
- **GitHub Actions / CI integration.** A future frontend, not this
  engine's concern — see Section 12.
- **Code generation.** The engine finds problems; it does not write
  replacement code.
- **GitHub PR comments, Checks API, or any GitHub-specific surface.**
  The engine takes a diff and produces findings; posting them anywhere
  is a frontend's job, and no such frontend exists yet (`VISION.md`'s
  non-goals, unchanged).
- **A web UI or an MCP server.** Not this version, not implied by
  anything in this RFC.

Naming these explicitly is the point: every one of them is a plausible
"obviously we'll need this eventually" addition, and each one, added
now, would pull the engine's contract toward a specific frontend instead
of staying frontend-agnostic.

## 5. User Journey

```
Developer
   │
   ▼
runs `review .`
   │
   ▼
Git diff collected            (local, no network)
   │
   ▼
TaskBuilder normalizes it       (Diff -> ReviewTask — see Section 8)
   │
   ▼
AI Memory builds context       (pkg/memory.Context — one call)
   │
   ▼
Prompt created                 (Context Package -> structured prompt)
   │
   ▼
Provider called                (the one network call in the pipeline)
   │
   ▼
Structured findings            (typed, not prose)
   │
   ▼
Markdown report                 (rendered, shown to the developer)
```

The developer's experience is one command and one artifact: run
`review .`, read a Markdown report. Everything between those two moments
is this RFC's subject.

## 6. System Context

```
Engineering Review Engine
        │
        ▼
   AI Memory SDK              (pkg/memory — the only import)
        │
        ▼
  Engineering Memory           (the kernel: search, retrieve, assemble)
        │
        ▼
     Repository(ies)           (the target repo, plus engineering/'s
                                 knowledge base in the same workspace —
                                 KERNEL_REQUIREMENTS.md #3)
```

Dependencies, explicitly:

- The engine depends on `pkg/memory` only — never on anything under
  `ai-memory/internal/*` (`engineering/KERNEL_POLICY.md`, Rule #3).
- The engine depends on an LLM Provider at exactly one point (Section
  7) — everything upstream of that call is local and deterministic.
- The engine does **not** depend on GitHub, CI, or any hosted service.
  It depends on a local git repository and a local (or already-synced)
  AI Memory workspace.

## 7. Review Pipeline

The stage-by-stage flow — Diff Reader, Task Builder, AI Memory, Context
Package, Prompt Builder, Provider, Structured Findings, Formatter — is
specified in [`docs/PIPELINE.md`](../docs/PIPELINE.md) and not
duplicated here. This RFC constrains what that pipeline is allowed to
depend on (Section 6) and what it must produce (Sections 8-9); how it's
staged internally is `PIPELINE.md`'s subject, and is expected to evolve
independently of this document.

## 8. Public Contracts

The engine's reusable core, expressed as interfaces only — no
implementations, no package names, no file layout. Any frontend (CLI,
GitHub App, VS Code extension, CI check) is built entirely in terms of
these:

```go
// TaskBuilder normalizes a review source into a ReviewTask — the one
// shape every stage downstream depends on. v1's only source is a local
// git diff; a PR, a commit, a branch, a release, or an architecture-
// level review (Section 12) each become a new TaskBuilder
// implementation feeding the same ReviewTask, not a new pipeline stage
// or a change to Reviewer.
type TaskBuilder interface {
    Build(ctx context.Context, diff Diff) (ReviewTask, error)
}

// Reviewer runs one review end to end: takes a task describing what
// changed, returns a Review. The engine's single entry point — a
// frontend calls this and nothing beneath it.
type Reviewer interface {
    Review(ctx context.Context, task ReviewTask) (Review, error)
}

// Provider is one LLM backend. Claude, GPT, Gemini, and Ollama are all
// implementations of this same shape — see Section 10.
type Provider interface {
    Complete(ctx context.Context, prompt Prompt) (Completion, error)
}

// PromptBuilder turns a Context Package into a Provider-ready Prompt —
// owns section structure and token-budget trimming (PIPELINE.md,
// Prompt Builder stage). Swappable independently of Provider: changing
// how a prompt is built shouldn't require changing which model answers
// it, or vice versa.
type PromptBuilder interface {
    Build(ctx context.Context, pkg ContextPackage, diff Diff) (Prompt, error)
}

// Formatter renders a Review into one output shape. v1 ships exactly
// one implementation (Markdown); a second (GitHub comments, SARIF,
// JSON) is a new Formatter, not a change to Reviewer, Provider, or
// PromptBuilder.
type Formatter interface {
    Format(ctx context.Context, review Review) ([]byte, error)
}
```

Nothing else is public. A frontend does not construct a `Prompt` by
hand, does not call a `Provider` directly, does not build a `ReviewTask`
by hand either, and does not know how `Reviewer` gets its
`ContextPackage` — exactly the discipline `pkg/memory` established for
AI Memory itself (`engineering/KERNEL_POLICY.md`).

## 9. Data Model

Structures only — no methods, no logic, no persistence:

```go
// ReviewTask is TaskBuilder's output and Reviewer's input — a diff plus
// enough identity to build an AI Memory task string from it. The one
// shape every future review source (PR, commit, branch, release,
// architecture review) normalizes into.
type ReviewTask struct {
    Diff        Diff
    Description string // optional — a PR title/body, if one exists
}

// Review is Reviewer's output: every Finding, plus what was actually
// reviewed and reproducibility metadata (so re-running the same task
// against the same indexed knowledge is checkable, not just claimed).
type Review struct {
    Task     ReviewTask
    Findings []Finding
}

// Finding is one reviewer comment — always typed, never bare prose.
type Finding struct {
    Severity   Severity
    Category   Category
    File       string
    Line       int
    Message    string
    Suggestion string    // optional
    References []Reference
}

type Severity string
// error | warning | info — mirrors AI Memory's Rule severity concept
// (KERNEL_REQUIREMENTS.md #7), not yet queryable there, but the shape
// this engine's own Findings should already carry regardless.

type Category string
// e.g. architecture, security, style, correctness — open which
// categories v1 actually needs; the type exists so Findings are
// groupable without inventing an enum here that implementation will
// immediately outgrow.

// Suggestion is not a separate type in v1 — Finding.Suggestion is a
// plain string. A structured suggestion (a proposed diff, applicable
// automatically) is explicitly out of scope (Section 4) until a
// version that isn't this one.

// Reference points a Finding back at whatever AI Memory result
// justified it — the "citable structure" PIPELINE.md's Structured
// Findings stage names.
type Reference struct {
    Path  string  // the ADR, rule, or doc this finding cites
    Score float64 // AI Memory's own relevance score, carried through
}
```

## 10. Extensibility

Adding a new LLM backend — Claude, GPT, Gemini, Ollama, or whatever
comes after — means writing one new `Provider` implementation. Nothing
about `Reviewer`, `PromptBuilder`, or `Formatter` changes: `Reviewer`
holds a `Provider` by interface, never by concrete type, and
`PromptBuilder`'s output (`Prompt`) is provider-agnostic by construction
— it doesn't know or encode which backend will consume it. Which
`Provider` is active is a configuration concern (which one gets
constructed and handed to `Reviewer`), not a code change to the engine
itself. The same reasoning extends to `Formatter`: a second output
shape is a second implementation, not a modification to the first.

## 11. Risks

- **Prompt quality.** A poorly structured prompt degrades every
  downstream Finding regardless of which Provider answers it —
  `PromptBuilder`'s design (Section 8) carries most of this risk.
- **Hallucination.** A Provider can assert a Reference that doesn't
  actually support a Finding. Requiring `Reference.Path` to point at a
  real AI Memory result (not a free-text citation the model invents)
  bounds this, but doesn't eliminate it — a model can still misread
  a real document.
- **Token limits / context size.** A large diff plus a large
  `ContextPackage` can exceed a Provider's context window before
  `PromptBuilder` even gets to trim it well. Directly tied to
  `KERNEL_REQUIREMENTS.md` #4 — no token-budget estimation exists in AI
  Memory today.
- **Cost.** Every review is at least one LLM call against a
  context-heavy prompt; a large `ContextPackage` is a more expensive
  call, not just a better one. Not solved by this RFC — a real
  constraint on how aggressively `PromptBuilder` should include context.
- **Performance.** AI Memory's retrieval is local and fast; the
  Provider call is the pipeline's one unbounded-latency step. A review
  command's perceived speed is almost entirely the Provider's, not this
  engine's.
- **Context staleness.** If AI Memory's index doesn't reflect the
  branch actually being reviewed, findings can cite architecture that's
  already been superseded by the very PR under review —
  `PIPELINE.md`'s open question #13, unresolved here.

## 12. Future

Later versions, not implementation tasks for this one:

- Additional `TaskBuilder` implementations: reviewing a PR, a commit, a
  branch, a release, or an architecture document each become a new
  source feeding the same `ReviewTask` — Section 8's seam exists
  specifically so none of these require a change to `Reviewer`.
- Additional frontends over the same `Reviewer`: a GitHub App (posting
  Findings as PR comments), a CI check, a VS Code/Cursor extension —
  each a new caller of `Reviewer`, none requiring this RFC to change.
- Additional `Formatter`s: GitHub-comment shaped output, SARIF (for
  tooling that consumes it), structured JSON for programmatic
  consumers of a review.
- Path-glob-scoped rule lookup and queryable rule severity
  (`KERNEL_REQUIREMENTS.md` #6-7), once a real review is limited by
  their absence rather than anticipating it.
- "Similar past PRs" as a `Reference` source, once GitHub Issue/PR
  ingestion exists as an AI Memory Source (`KERNEL_REQUIREMENTS.md` #8)
  — explicitly not before then.
- A versioning/compatibility policy for this engine's own public
  contracts (Section 8), mirroring the open question AI Memory still
  has for `pkg/memory` (RFC-0004) — deferred for the same reason: no
  second consumer of this engine exists yet to need it.

## 13. Decision Log

Not ADRs — the major architectural commitments this RFC makes, so
someone reading it in a year gets the shape of the decision without
reading every section:

**Version 0.1**

- AI Memory is the only context provider — no other knowledge source
  feeds a review.
- The Review Engine is provider-agnostic — `Reviewer` depends on
  `Provider` by interface, never on a specific LLM.
- A review source is normalized through `TaskBuilder` into one
  `ReviewTask` shape — a git diff today, other sources (PR, commit,
  branch, release, architecture review) later, without changing
  anything downstream.
- Output is structured `Finding`s, not Markdown — the Provider is asked
  for typed data; Markdown is one `Formatter`'s rendering of it, not
  the engine's native output.
- `Formatter` is separate from `Reviewer` — rendering is a frontend-ish
  concern the engine owns an interface for, not a hard-coded step.
- No GitHub integration in v1 — no PR/Issue ingestion, no PR comments,
  no Checks API. The engine takes a diff, produces findings; nothing
  about posting them anywhere exists yet.
- Exactly one frontend command in v1: `review .`. No `review pr`,
  `review commit`, or `review github` — those are `TaskBuilder`
  extensions for a version that isn't this one.
