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
> kind in the Engineering OS. Engineering Kernel's RFCs (0001-0004) answered "how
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
> produces findings. **Engineering Review** (`review .`, a CLI) is its first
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
runs `review .`                 (a WorkingTreeTarget, by default)
   │
   ▼
ReviewTargetProvider resolves it (ReviewTarget -> Diff — see Section 8)
   │
   ▼
TaskBuilder normalizes it       (Diff -> ReviewTask — see Section 8)
   │
   ▼
Engineering Kernel builds context       (pkg/memory.Context — one call)
   │
   ▼
Prompt created                 (Context Package -> structured prompt)
   │
   ▼
Provider called                (the one network call in the pipeline)
   │
   ▼
Findings validated              (Validator checks References — Section 8)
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
   Engineering Kernel SDK              (pkg/memory — the only import)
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
  `engineering-kernel/internal/*` (`engineering/KERNEL_POLICY.md`, Rule #3).
- The engine depends on an LLM Provider at exactly one point (Section
  7) — everything upstream of that call is local and deterministic.
- The engine does **not** depend on GitHub, CI, or any hosted service.
  It depends on a local git repository and a local (or already-synced)
  Engineering Kernel workspace.
- Git (or, later, a hosted version-control API) is only ever touched
  behind `ReviewTargetProvider` (Section 8) — `Reviewer` itself never
  imports a git library or calls a host API directly. The engine should
  never need to "know Git" to review a change.

## 7. Review Pipeline

The stage-by-stage flow — Resolve Target, Diff Reader, Task Builder, AI
Memory, Context Package, Prompt Builder, Provider, Validate, Formatter —
is specified in [`docs/PIPELINE.md`](../docs/PIPELINE.md) and not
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
// ReviewTarget describes *what* to review — not how to get its diff.
// TaskBuilder and everything downstream only ever sees the Diff a
// ReviewTargetProvider resolves it into; nothing past that point knows
// which kind of target produced it, or which version-control system (if
// any) was involved. Concrete kinds are in Section 9.
type ReviewTarget interface{}

// ReviewTargetProvider resolves a ReviewTarget into a Diff. Git is one
// implementation; a GitHub/GitLab/Bitbucket-backed provider (needed once
// PullRequestTarget means more than a marker type) is another. This is
// the one seam where the engine could depend on a specific
// version-control system — and the reason it never has to: Reviewer
// depends on this interface, never on git or a host API directly.
type ReviewTargetProvider interface {
    Resolve(ctx context.Context, target ReviewTarget) (Diff, error)
}

// TaskBuilder normalizes a Diff into a ReviewTask — the one shape every
// stage downstream depends on, regardless of which ReviewTarget or
// ReviewTargetProvider produced the Diff.
type TaskBuilder interface {
    Build(ctx context.Context, diff Diff) (ReviewTask, error)
}

// Reviewer runs one review end to end, from a ReviewTarget to a
// finished ReviewSession: resolving it, building the task, loading
// context, building the prompt, calling the Provider, validating the
// result, and formatting it. The engine's single entry point — a
// frontend calls this and nothing beneath it.
type Reviewer interface {
    Review(ctx context.Context, target ReviewTarget) (ReviewSession, error)
}

// Provider is one LLM backend. Claude, GPT, Gemini, and Ollama are all
// implementations of this same shape — see Section 10.
type Provider interface {
    Complete(ctx context.Context, prompt Prompt) (Completion, error)
}

// PromptBuilder turns a Context Package into a Provider-ready Prompt —
// owns section structure and token-budget trimming (RFC-0002). Swappable
// independently of Provider: changing how a prompt is built shouldn't
// require changing which model answers it, or vice versa.
type PromptBuilder interface {
    Build(ctx context.Context, pkg ContextPackage, diff Diff) (Prompt, error)
}

// Validator checks a Provider's raw Completion against what Engineering Kernel
// and the diff actually contained, before it becomes a trusted Review —
// today, that every Finding.Reference points at a real path (RFC-0002's
// anti-hallucination layer). Later checks (line numbers, rule ids) are
// new logic inside a Validator implementation, not changes to Provider
// or Formatter.
type Validator interface {
    Validate(ctx context.Context, raw Completion, pkg ContextPackage, diff Diff) (Review, error)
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
or a `ReviewTarget` by hand either, and does not know how `Reviewer`
gets its `ContextPackage` — exactly the discipline `pkg/memory`
established for Engineering Kernel itself (`engineering/KERNEL_POLICY.md`).

## 9. Data Model

Structures only — no methods, no logic, no persistence:

```go
// ReviewTarget describes what to review. A marker interface; each
// concrete kind below implements it. v1's Reviewer only ever receives a
// WorkingTreeTarget (review .'s default — RFC-0002); the rest are
// defined now so the seam in Section 8 is real, not speculative, without
// committing to building them in v1.
type WorkingTreeTarget struct{}              // review .
type CommitTarget struct{ Ref string }       // review --commit HEAD~1
type BranchTarget struct{ Name string }      // review --branch feature/auth
type PullRequestTarget struct{ ID string }   // review --pr 123
type RangeTarget struct{ Base, Head string } // review --range main...HEAD

// ReviewSession is one review run end to end — every intermediate
// artifact Reviewer produces, attached to one object: what was asked
// for, what was found, and everything in between. Exists so a run can be
// traced, logged, measured, and replayed, not just handed back as a
// final answer.
type ReviewSession struct {
    Target           ReviewTarget
    Diff             Diff
    Task             ReviewTask
    Context          ContextPackage
    Prompt           Prompt
    ProviderResponse Completion
    Review           Review
    Output           []byte
}

// ReviewTask is TaskBuilder's output — a diff plus enough identity to
// build an Engineering Kernel task string from it. The one shape Engineering Kernel and
// PromptBuilder depend on, regardless of which ReviewTarget produced
// the underlying Diff.
type ReviewTask struct {
    Diff        Diff
    Description string // optional — a PR title/body, if one exists
}

// Review is what Validator produces and Formatter renders: every
// Finding, plus a holistic view of the change Findings alone don't
// capture (Version 0.3) — what was actually reviewed and
// reproducibility metadata (so re-running the same task against the
// same indexed knowledge is checkable, not just claimed).
type Review struct {
    Task     ReviewTask
    // Summary is one or two sentences on the change and this review's
    // overall take — not a restatement of the Findings list, a human's
    // first read before the details.
    Summary     string
    Findings    []Finding
    // Suggestions are holistic recommendations not anchored to one
    // file/line (e.g. "consider adding integration tests for this
    // area") — distinct from a Finding, which is always located.
    Suggestions []string
    // Questions are things the reviewer isn't certain enough about to
    // state as a Finding — open questions for the change's author, not
    // a claim of a problem.
    Questions   []string
}

// Finding is one reviewer comment — always typed, never bare prose.
type Finding struct {
    Severity   Severity
    Category   Category
    File       string
    Line       int
    Message    string
    // Confidence is how sure the Provider is that this specific Finding
    // is real and actionable (Version 0.3) — lives on Finding, not
    // Review, because confidence varies per claim, not per review.
    Confidence Confidence
    Suggestion string    // optional
    References []Reference
    // Evidence backs a Finding with a Validator-checked excerpt, not
    // just a path (Version 0.4, the Evidence Engine) — additive to
    // References, not a replacement: References is still the plain
    // anti-hallucination path check; Evidence is the stricter, checked
    // quote layered on top, present only when Validator could verify one.
    Evidence []Evidence
}

type Severity string
// error | warning | info — mirrors Engineering Kernel's Rule severity concept
// (KERNEL_REQUIREMENTS.md #7), not yet queryable there, but the shape
// this engine's own Findings should already carry regardless.

type Category string
// e.g. architecture, security, style, correctness — open which
// categories v1 actually needs; the type exists so Findings are
// groupable without inventing an enum here that implementation will
// immediately outgrow.

type Confidence string
// high | medium | low. Empty when a Provider doesn't report one, or
// reports something Validator doesn't recognize — Formatter omits the
// line entirely rather than fabricating a default (Version 0.3, same
// discipline as Reference validation: don't state something wasn't
// actually given).

// Suggestion is not a separate type in v1 — Finding.Suggestion is a
// plain string. A structured suggestion (a proposed diff, applicable
// automatically) is explicitly out of scope (Section 4) until a
// version that isn't this one.

// Reference points a Finding back at whatever Engineering Kernel result
// justified it — the "citable structure" PIPELINE.md's Structured
// Findings stage names.
type Reference struct {
    Path  string  // the ADR, rule, or doc this finding cites
    Score float64 // Engineering Kernel's own relevance score, carried through
}

// Evidence grounds a Finding in a specific, checkable passage (Version
// 0.4, the Evidence Engine) — the difference between "the reviewer says
// so" and "here is the exact text that says so." Validator only ever
// keeps an Evidence entry once it has verified Excerpt is actually
// present in what Engineering Kernel returned for Document — never a Provider's
// unverified claim.
type Evidence struct {
    Document   string     // a real memory.ContextPackage path, never a diff-only path
    // Section names the heading Excerpt falls under. Always empty in
    // v1: memory.ContextPackage exposes no heading data to verify this
    // against (KERNEL_REQUIREMENTS.md #14) — the field exists so a
    // richer ContextPackage needs no shape change here, not because
    // anything populates it today.
    Section    string
    Excerpt    string     // verified verbatim text, never a paraphrase
    Confidence Confidence // Validator's own judgment of match strength, not the Provider's self-report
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

The same discipline applies to review sources and validation. Adding a
new one — a GitHub-hosted PR, a GitLab merge request, a Bitbucket pull
request — means writing one new `ReviewTargetProvider` implementation
(and, where the source is genuinely new, a new `ReviewTarget` kind,
Section 9). `Reviewer` and `TaskBuilder` depend on `Diff`, never on git
or a host API directly, so neither changes. Likewise, a new anti-
hallucination check (line numbers, rule ids) is new logic inside one
`Validator` implementation, not a change to `Provider` or `Formatter`.

## 11. Risks

- **Prompt quality.** A poorly structured prompt degrades every
  downstream Finding regardless of which Provider answers it —
  `PromptBuilder`'s design (Section 8) carries most of this risk.
- **Hallucination.** A Provider can assert a Reference that doesn't
  actually support a Finding. Requiring `Reference.Path` to point at a
  real Engineering Kernel result (not a free-text citation the model invents)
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
- **Performance.** Engineering Kernel's retrieval is local and fast; the
  Provider call is the pipeline's one unbounded-latency step. A review
  command's perceived speed is almost entirely the Provider's, not this
  engine's.
- **Context staleness.** If Engineering Kernel's index doesn't reflect the
  branch actually being reviewed, findings can cite architecture that's
  already been superseded by the very PR under review —
  `PIPELINE.md`'s open question #13, unresolved here.

## 12. Future

Later versions, not implementation tasks for this one:

- Additional `ReviewTarget` kinds already named in Section 9
  (`CommitTarget`, `BranchTarget`, `PullRequestTarget`, `RangeTarget`)
  and the `ReviewTargetProvider` implementations that resolve them
  (starting with a GitHub-backed one, once `PullRequestTarget` needs
  more than a host-agnostic diff) — Section 8's seam exists specifically
  so none of these require a change to `Reviewer` or `TaskBuilder`.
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
  ingestion exists as an Engineering Kernel Source (`KERNEL_REQUIREMENTS.md` #8)
  — explicitly not before then.
- A versioning/compatibility policy for this engine's own public
  contracts (Section 8), mirroring the open question Engineering Kernel still
  has for `pkg/memory` (RFC-0004) — deferred for the same reason: no
  second consumer of this engine exists yet to need it.

## 13. Decision Log

Not ADRs — the major architectural commitments this RFC makes, so
someone reading it in a year gets the shape of the decision without
reading every section:

**Version 0.1**

- Engineering Kernel is the only context provider — no other knowledge source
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
  `review commit`, or `review github` — those are future `ReviewTarget`
  kinds (see Version 0.2), not v1 requirements.

**Version 0.2 (amended during RFC-0002 review)**

- Diff collection is no longer hardcoded to one strategy: `ReviewTarget`
  describes what to review, `ReviewTargetProvider` resolves it into a
  `Diff`. `Reviewer` never touches git (or any host API) directly —
  Git is the first `ReviewTargetProvider` implementation, not a
  dependency of the engine itself.
- `ReviewSession` is the runtime's unit of tracing, logging, metrics,
  and replay — every artifact a review produces (target, diff, task,
  context, prompt, provider response, validated review, output) attached
  to one object, not scattered across function returns.
- `Validator` is a dedicated stage between `Provider` and `Formatter`,
  not inline logic inside either — the anti-hallucination check
  (`Reference.Path` must exist) lives here, and so will every check
  added after it.

**Version 0.3 (amended for Sprint 4 Milestone 3, "Review Schema")**

- `Review` grows a holistic layer beyond its `Findings` list:
  `Summary` (one/two sentences, the human's first read), `Suggestions`
  (holistic recommendations not anchored to a file/line — distinct from
  a `Finding`, which is always located), and `Questions` (things the
  reviewer isn't certain enough about to state as a `Finding`).
- `Finding` gains `Confidence` (high/medium/low). Placed on `Finding`,
  not `Review`, deliberately: confidence is a property of one claim, not
  of the review as a whole — a review can be highly confident about one
  finding and speculative about another in the same run.
- `Validator` now normalizes `Confidence` the same way it already
  validates `Reference`: an unrecognized or missing value becomes empty,
  never a fabricated default — `Formatter` omits the line rather than
  inventing a confidence the Provider didn't actually state.
- None of this changes `Formatter`, `Validator`, `PromptBuilder`, or
  `Reviewer`'s signatures (Section 8, still frozen) — `Review` and
  `Finding` are Section 9 supporting types, richer now, not a new
  contract.

**Version 0.4 (amended for Sprint 6 Milestone 2, "Evidence Engine")**

- `Finding` gains `Evidence` — a list of Validator-verified excerpts,
  additive to `References`, not a replacement for it. `References`
  remains the plain "does this path exist" check; `Evidence` is a
  stricter layer that also verifies the *quoted text* is genuinely
  present in what Engineering Kernel returned.
- Verification, and the confidence assigned to a kept `Evidence` entry,
  is entirely `Validator`'s judgment — never the Provider's self-report.
  A Provider has no way to know whether its own quote is genuinely
  present versus merely plausible; only `Validator`, checking against
  the actual retrieved content, can say that.
- `Evidence.Section` is defined but never populated in v1: the current
  `memory.ContextPackage` (RFC-0004) exposes no heading/section data for
  `Validator` to verify one against. Recorded as a candidate kernel
  capability, not built around — see `engineering-review/KERNEL_REQUIREMENTS.md`
  #14-15.
- No change to `Formatter`, `Validator`, `PromptBuilder`, or `Reviewer`'s
  signatures (Section 8, still frozen) — same discipline as Version 0.3.
