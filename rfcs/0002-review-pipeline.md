---
rfc: 0002
title: "Review Pipeline"
status: draft
author: founding-team
created: 2026-08-03
supersedes:
superseded_by:
resulting_adr:
---

# RFC 0002 — Review Pipeline

> Implementation RFC — companion to [RFC-0001](0001-engineering-review-engine.md)
> (the Product RFC: contracts, non-goals, success criteria) and
> [`docs/PIPELINE.md`](../docs/PIPELINE.md) (the stage list). This RFC
> pins down the runtime behavior behind each stage and each interface in
> RFC-0001 Section 8 — what actually happens, in what order, with what
> defaults, and what happens when something fails. No package layout, no
> Go files, no folder names: that's a later, purely mechanical step once
> this behavior is settled. This document is what implementation is
> written *against*.

## Summary

Defines the concrete runtime behavior of the Engineering Review Engine
for its one v1 entry point, `review .`: what `ReviewTarget` it resolves
to by default and how `ReviewTargetProvider` turns that into a `Diff`,
how a `ReviewTask` gets built from that diff without a second LLM call,
what Engineering Kernel is assumed to already have indexed, how `PromptBuilder`
allocates a fixed token budget across prioritized context objects and
the diff, what determinism guarantees the `Provider` call makes and
doesn't, how `Validator` checks a `Finding`'s `Reference`s against what
Engineering Kernel actually returned, and what the engine does on every failure
path (no diff, no index, provider timeout) — down to specific exit
codes — instead of leaving each an unstated implementation choice.

## Motivation

RFC-0001 defined *what* the engine is — its contracts, its data model,
its non-goals. It deliberately left *how it behaves at runtime*
unspecified, because that's a different kind of decision and changes on
a different timescale. Without this RFC, "build `review .`" leaves an
implementer to invent defaults for a dozen behaviors independently
(what does an empty diff do? does a missing index fail loudly or
silently reindex? is the LLM asked for JSON or does something parse
prose?) — each a real design decision, not a coding detail, and each one
an implementer would otherwise make alone, inconsistently, under time
pressure. Pinning them down here means implementation has one contract
to build against, and a future contributor has one document to read to
understand why the engine behaves the way it does.

## Proposal

### Runtime lifecycle

Every review is one `ReviewSession` (RFC-0001 Section 9), built up stage
by stage. This is the runtime this RFC specifies — the rest of this
section fills in each arrow:

```
ReviewSession
   │
   ▼
Resolve Target      ReviewTargetProvider.Resolve(target) -> Diff
   │
   ▼
Collect Diff         (the Diff is now part of the session)
   │
   ▼
Build Task           TaskBuilder.Build(diff) -> ReviewTask
   │
   ▼
Load Context          pkg/memory.Context(task) -> ContextPackage
   │
   ▼
Build Prompt          PromptBuilder.Build(pkg, diff) -> Prompt
   │
   ▼
Call Provider          Provider.Complete(prompt) -> Completion
   │
   ▼
Validate              Validator.Validate(completion, pkg, diff) -> Review
   │
   ▼
Format                Formatter.Format(review) -> Output
```

`Reviewer.Review` is what runs this whole lifecycle; a frontend calls it
once and receives the finished `ReviewSession`, with every intermediate
artifact above still attached to it for tracing, logging, or replay.

### ReviewTargetProvider: how `review .`'s default target resolves

`review .` constructs a `WorkingTreeTarget{}` (RFC-0001 Section 9) and
hands it to a git-backed `ReviewTargetProvider`. That provider resolves
it by diffing the working tree against the merge-base of `HEAD` and the
repository's default branch (detected via
`git symbolic-ref refs/remotes/origin/HEAD`, falling back to `main` then
`master` if no remote is configured) — not `HEAD` itself. This
intentionally includes uncommitted changes: a developer runs `review .`
*before* committing, not after, so the diff a developer is actually
looking at is exactly what gets reviewed. If the default branch can't be
determined at all, `Resolve` fails with a clear error naming what it
tried, rather than guessing.

Other `ReviewTarget` kinds resolve differently but through the same
interface: a `CommitTarget` diffs one commit against its parent; a
`RangeTarget` diffs `Base` against `Head` directly; a `PullRequestTarget`
needs a host-backed `ReviewTargetProvider` (GitHub, etc. — Section 12,
RFC-0001) that isn't built in v1. None of this is `Reviewer`'s concern —
it depends on `ReviewTargetProvider` and never inspects which kind of
target it was given.

An empty `Diff` (nothing changed) short-circuits the entire pipeline
right after Resolve Target: the engine prints "nothing to review" and
exits `0`, without calling Engineering Kernel or a Provider. No cost or latency
is spent on a no-op review.

### TaskBuilder: no second LLM call to build a task

`TaskBuilder.Build` produces `ReviewTask.Description` deterministically
from the diff's file list — e.g. "Modified: internal/auth/token.go;
Added: internal/auth/refresh.go" — not a model-generated summary.
`PIPELINE.md`'s open question ("PR description vs. generated summary")
is resolved this way for v1: a generated summary is a second Provider
call before the real one, adds latency and cost, and makes the same diff
potentially produce a different `ReviewTask` on every run — directly
against RFC-0001's reproducibility success criterion. If a PR
description is available in a later frontend (Section 12, RFC-0001),
`TaskBuilder` can be handed it and use it verbatim — still no synthesis
step, just a different, still-deterministic input.

**Amended (Sprint 4 Milestone 5, dogfooding):** a file-list-only
`Description` was confirmed too weak a retrieval query in practice (see
Trade-offs & risks). `TaskBuilder` now appends a second, still fully
deterministic signal: distinctive identifiers extracted from the diff's
own added/removed lines (not context lines, not file-header lines),
deduplicated and sorted alphabetically so the same patch always yields
the same tokens, capped at 40 to bound query size on a large diff. Still
no Provider call, still the same output for the same input — the fix
adds a second deterministic source, it doesn't relax reproducibility.

### Engineering Kernel: assumed already indexed, not indexed on demand

`review .` calls `pkg/memory.Context(ctx, task)` against a workspace
that must already exist and be synced. It does **not** call `Index` or
`Sync` itself. If no workspace is found, the engine fails with:

```
Repository is not indexed.

Run:
    eng index .

Then retry.
```

not a bare "index missing" — the error names the exact command that
fixes it (`KERNEL_REQUIREMENTS.md` #12's "index if stale" convenience is
still explicitly deferred — see Alternatives — but the failure itself
should never leave a developer guessing what to do next). This keeps a
review's latency predictable too: every `review .` run does exactly one
Engineering Kernel call and one Provider call, never a variable-length reindex
first.

### PromptBuilder: prioritized context objects, not sections

`PromptBuilder` does not think in terms of `ContextPackage`'s fixed
fields (`RelevantFiles`, `ADRs`, `Rules`, ...). It first flattens every
entry from every `ContextPackage` field, plus the diff itself, into a
single list of context objects, each carrying a fixed priority:

| Context object      | Priority   |
|----------------------|-----------|
| Diff                 | Required (never trimmed) |
| Architecture (`RelevantFiles` entries tagged architecture) | 100 |
| Rules                | 95 |
| Related ADRs         | 90 |
| Related PRs/Issues   | 75 |
| Documentation (remaining `RelevantFiles`) | 60 |
| README               | 20 |

Sorted descending by priority, the list is added to the prompt in order
until the active `Provider`'s token budget is spent. When the budget
runs out mid-list, the remaining lowest-priority objects are dropped
individually — never a whole `ContextPackage` field at once, and never
the diff, which is not part of this list's trimming at all. This is a
finer-grained version of the same idea `internal/retriever.Priority`
already uses in Engineering Kernel, but at the level of individual context
objects rather than whole labeled groups, so losing the token budget by
one item doesn't cost an entire category of context. The priority table
is deliberately a flat, ordered list rather than a `ContextPackage`-field
switch statement — the same object shape and the same trimming rule
apply regardless of which product assembles a prompt from ranked
context, not just Review (see RFC-0001 Future / this RFC's own framing:
useful beyond this one engine, not designed further than that here).

### Provider: one call, deterministic settings, structured output

Exactly one `Provider.Complete` call per review. The prompt requests
structured output (each `Provider` implementation uses that backend's
native structured-output/tool-calling mode where one exists, falling
back to an instruction to emit JSON matching the `Finding[]` schema and
parsing the response). Temperature (or the equivalent sampling
parameter) is set to its lowest value in every `Provider` implementation
— RFC-0001's "reproducible" success criterion is a best-effort claim
under this setting, not a guarantee across model versions or provider
updates. On a transient failure (timeout, rate limit, malformed
response that fails schema validation), the engine retries exactly once
before failing the whole review — v1 has no partial-result path; a
failed review produces no report, not a degraded one.

### Validator: a dedicated stage, not inline logic

`Validator.Validate` runs once, right after `Provider.Complete` and
before `Formatter.Format` — its own stage (RFC-0001 Section 8), not
logic folded into either neighbor. v1 implements exactly one check:
every `Finding.Reference.Path` the `Provider` returns is checked against
the union of paths actually present in the `ContextPackage` and the
diff. A `Reference` that doesn't match a real path is dropped from that
`Finding` (the `Finding` itself is still kept and shown) rather than
trusting an unverifiable citation — a direct, concrete answer to
RFC-0001's hallucination risk. This is a validation step in the engine,
not an Engineering Kernel change: Engineering Kernel already returned real paths; the
engine just refuses to repeat back a path the model invented instead.

Keeping this as its own stage (rather than, say, checking references
inside `Formatter`) is what lets later checks — a `Finding.Line` that
doesn't exist in the diff's hunks, a `Category` outside the known set, a
cited rule id that isn't real — get added as more logic inside
`Validator`, without `Provider` or `Formatter` ever needing to change.
Sprint 6 Milestone 2 (the Evidence Engine) is the first of these:
`Validator` now also checks each `Finding.Evidence.Excerpt` against the
`Snippet` text `ContextPackage` actually returned for `Evidence.Document`
— an excerpt that doesn't match is dropped, exactly like an unverifiable
`Reference` (see RFC-0001 Version 0.4). No change to `Validator`'s
signature; the exact matching logic lives in `internal/validator`, not
in this RFC.

### Formatter: the v1 Markdown shape

Findings are grouped by file, sorted within each file by line number,
and files are ordered by the highest-severity `Finding` they contain
(error-containing files first). Each `Finding` renders its severity as a
leading label (`[error]`, `[warning]`, `[info]`), its message, its
suggestion if present, and its (validated) references as a trailing
list. No un-cited claims are visually distinguished from cited ones in
v1 — that's a future formatting refinement, not a v1 requirement.

### Command behavior: structured exit codes and output

`review .` uses distinct exit codes for distinct failure classes,
instead of a bare "zero or nonzero," so scripting against it doesn't
have to guess which kind of failure occurred:

| Code | Meaning |
|------|---------|
| 0    | Review completed (regardless of what severities the findings contain) |
| 1    | System error (unexpected/internal failure) |
| 2    | Invalid usage (bad flags/arguments) |
| 3    | Repository not indexed (see Engineering Kernel, above) |
| 4    | Provider failure (after its one retry) |

Findings gating a build (e.g. "fail CI on any error-severity finding")
is explicitly a future frontend's concern (RFC-0001 Non-Goals: no CI
integration in v1) — exit code `0` says only "did a review happen,"
never "did the review like what it found." Output renders to stdout by
default; a file-output flag is a future, minor addition, not decided
here.

## Alternatives considered

- **Hardcode diff collection to one strategy (working tree vs.
  merge-base) directly inside a "Diff Reader" stage.** Rejected: the
  Review Engine would have to be redesigned to review a PR, a commit, or
  a branch instead of adding a new implementation. `ReviewTarget` +
  `ReviewTargetProvider` (RFC-0001 Section 8) makes the choice of
  strategy a resolvable input instead of a hardcoded stage, at
  essentially no cost for v1 (`review .` still only ever constructs a
  `WorkingTreeTarget`).
- **Generate `ReviewTask.Description` via an LLM summarization pass.**
  Rejected for v1: a second Provider call before the real one adds cost,
  latency, and non-determinism for a description that a deterministic
  file list already conveys adequately. Revisit if real reviews show
  the file-list description under-retrieves relevant context.
- **Index-on-demand (reindex if stale before reviewing).** Rejected for
  v1, matching `KERNEL_REQUIREMENTS.md` #12's own framing as a real but
  non-blocking gap: makes a review's latency unpredictable (a stale
  large repo silently becomes a multi-minute command) and hides a
  failure mode a developer should probably notice. A clear, fast failure
  telling the developer to sync first is simpler to reason about.
- **Trust `Provider`-returned references without validation.** Rejected:
  directly reintroduces the hallucination risk RFC-0001 named, for no
  benefit — validating a reference against paths Engineering Kernel already
  returned is cheap and entirely local.
- **Retry indefinitely (or with backoff) on Provider failure.** Rejected
  for v1: a single retry keeps failure behavior predictable and fast;
  sophisticated retry policy is worth designing once real Provider
  failure rates are observed, not before.

## Trade-offs & risks

- **A deterministic file-list description was a weaker Engineering Kernel query
  than a well-written natural-language summary would be — confirmed, not
  just theorized.** Dogfooding (Sprint 4 Milestone 5) ran the exact
  file-path-only `Description` this RFC originally specified against
  three real repositories (`engineering-kernel`, `engineering-review`, `engineering`), each
  with a real diff that contradicted a real, indexed decision. Three for
  three, the file-path query missed the document a grounded review
  needed; a natural-language query about the same change found it
  immediately (`rfcs/0004-public-sdk.md` at 0.80, `rfcs/0003-provider-
  abstraction.md` at 0.80, `KERNEL_POLICY.md` present at all vs. not).
  Resolved without giving up reproducibility or adding a second Provider
  call: `TaskBuilder` now also extracts distinctive identifiers from the
  diff's own changed lines (deterministic — same patch, same tokens,
  every time) and appends them to `Description`. Re-running the same
  three cases with the fix reproduced the natural-language query's
  results. See `internal/taskbuilder`'s `extractMentions`.
- **No index-on-demand means a forgotten `eng sync` is a hard failure,
  not a slower-but-correct review.** Accepted: legible failure over
  silent, variable-latency correctness.
- **Temperature-zero determinism is best-effort, not guaranteed** across
  a Provider's own model updates — RFC-0001's "reproducible" success
  criterion should be read with this caveat, not as an absolute claim.
- **Dropping individual lowest-priority context objects under token
  pressure** can still remove a real, relevant item (e.g. the one
  matching ADR, if it happened to score just below the cutoff) rather
  than degrading gracefully. Smaller-grained than dropping a whole
  `ContextPackage` field, but not eliminated — a real trade-off of a
  fixed priority table over something budget-aware per item.
- **`ReviewSession` holds every intermediate artifact of a review,
  including the full `Prompt` and raw `ProviderResponse`.** These can be
  large and may contain sensitive repository content; a session that
  gets logged or persisted for replay needs the same handling care as
  the review's actual output. Not solved here — an implementation detail
  of whatever eventually logs or stores a `ReviewSession`, but worth
  flagging now rather than after something logs one carelessly.

## Rollout

0. **The full lifecycle end to end against a deterministic
   `FakeProvider`** — a `Provider` implementation that returns
   fixed, structured `Finding`s instead of calling a real LLM. Proves
   `ReviewTargetProvider` -> `TaskBuilder` -> Engineering Kernel -> `PromptBuilder`
   -> `Provider` -> `Validator` -> `Formatter` end to end, and validates
   every contract in RFC-0001 Section 8, before any real-provider
   variability (rate limits, malformed output, cost, latency) enters the
   picture. If the pipeline is clean with a fake provider, a real one is
   an adapter, not a redesign — the architecture isn't considered stable
   enough for real-provider work until this milestone is clean.
1. Git-backed `ReviewTargetProvider` (`WorkingTreeTarget` resolution)
   and `TaskBuilder` (deterministic, diff-based).
2. `PromptBuilder`'s context-object flattening, priority table, and
   token-budget trimming policy.
3. One real `Provider` implementation (whichever backend is easiest to
   validate structured-output support against) — proving the contract
   before a second one is added (RFC-0001 Section 10 already guarantees
   a second is additive, not a rewrite).
4. `Validator`'s reference-checking logic.
5. `Formatter`'s Markdown rendering.
6. Wire all of the above into the single `review .` command behavior
   described above (structured exit codes, stdout output, empty-diff
   short-circuit).

No package layout, module structure, or file naming is specified by this
RFC or this rollout — that's a mechanical step once the behavior above
is agreed, not a design decision this document owns.

## Open questions

- Should `WorkingTreeTarget`'s ref-range (merge-base with the default
  branch) be overridable via a flag or environment variable in v1, or is
  hard-coding it acceptable until a real need says otherwise?
- How is the active `Provider` selected — a flag, an environment
  variable, a config file? RFC-0001 Section 10 calls this "a
  configuration concern," but doesn't pick one; this RFC doesn't either.
- What is the exact wire format/schema instruction given to a `Provider`
  that lacks native structured-output support — a fully specified JSON
  Schema, or a looser prompted format with lenient parsing? Left to
  actual prompt-engineering work, not this RFC.
- Should `Finding`s whose only difference is which `Reference` they cite
  (multiple citations of the same underlying issue) be deduplicated or
  merged? Not decided — no evidence yet of whether this actually happens
  in practice.
- The context-object priority table (PromptBuilder section) is currently
  fixed and Review-specific. Should it become configurable, or shared
  with other future products (Planning, Debugging) that assemble a
  prompt from ranked context, before there's a second consumer to prove
  it needs to be? Leaning no — same reasoning as everything else in this
  RFC deferred until a real second use exists.
- Should `ReviewSession` be persisted anywhere in v1 (for replay/
  debugging), or does it only exist as an in-memory object for the
  duration of one `Reviewer.Review` call? Persisting it raises the
  sensitive-content question in Trade-offs & risks; not persisting it
  means "replay" is aspirational until a real need forces the question.
