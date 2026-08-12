---
doc: ARCHITECTURE
audience: [human, agent]
status: draft
owner: engineering-review
last_reviewed: 2026-08-02
---

# Architecture

> Design only — nothing in this document is implemented. See
> [`KERNEL_REQUIREMENTS.md`](KERNEL_REQUIREMENTS.md) for what each stage
> needs from Engineering Kernel that doesn't exist yet.

## Pipeline

```
Repository (git diff)
      │
      ▼
  Diff Reader        which files changed, and how
      │
      ▼
Context Requester    turns the diff into Engineering Kernel queries
      │
      ▼
   Engineering Kernel          the kernel — search, retrieve, assemble
      │
      ▼
Context Package       diff + Engineering Kernel's bundle, one payload
      │
      ▼
 Prompt Builder        Context Package -> an LLM prompt
      │
      ▼
      LLM              Claude, GPT, Gemini, Ollama — swappable
      │
      ▼
    Review             structured comments, not free text
```

Everything left of the LLM is deterministic and local — no network call
until the actual LLM request. Everything left of "Engineering Kernel" doesn't need
GitHub's API at all: a diff range (`git diff main...HEAD`) is enough to
know what changed, without ever calling out to GitHub.

## Components

### Diff Reader

Takes a git ref range (e.g. `main...HEAD`) and returns the changed files
and their diffs. Pure git — `git diff --name-status`, the same primitive
Engineering Kernel's own `internal/collector/filesystem` already uses for `eng
sync`. Does not call GitHub's API; a PR is "the diff between two refs,"
not "a GitHub object," for this stage.

### Context Requester

Turns the diff into one or more Engineering Kernel queries. This is the seam with
the most open questions (see `KERNEL_REQUIREMENTS.md`) — the naive version
is "search Engineering Kernel for each changed file's path and content," but that's
almost certainly too literal (searching for the exact text of a diff hunk
won't match an ADR discussing the *concept* the diff implements). Likely
needs: the changed file paths (to scope search to relevant repositories/
directories), plus some derived description of *what* changed (a
generated one-line summary? the PR description, if one exists yet at this
stage? see Open questions).

### Engineering Kernel

Not part of this repo — the kernel being consumed. What's called here
(`Index`/`Sync`, `Search`, `Retriever`, `ContextBuilder`) and how, is
exactly `KERNEL_REQUIREMENTS.md`'s subject.

### Context Package

The diff plus Engineering Kernel's `AssembledContext`, combined into one payload a
Prompt Builder can consume. Not yet designed in detail — does it keep the
diff and the context as separate fields, or interleave them (context
inline near the file it's relevant to)? Open question.

### Prompt Builder

Turns a Context Package into an LLM prompt. Owns token-budget management
(a large diff plus a large context bundle can exceed a model's context
window — something has to decide what gets trimmed, and in what order of
priority). This is likely where `Retriever.Priority`/`Search.Weights`
(Engineering Kernel, Milestone 7) get tuned specifically for review usage, as
opposed to whatever's good for interactive `eng ask`.

### LLM

Swappable per Engineering Kernel's own stated direction (Claude, GPT, Gemini,
Ollama) — this repo's own architecture should not hard-code a provider
any more than Engineering Kernel hard-codes an embedding provider. Not designed in
detail yet; out of scope until the Context Package shape is settled,
since the prompt is downstream of that.

### Review

The LLM's output, shaped as structured comments (file + line + comment),
not a single blob of prose — but rendering those as actual PR comments
means talking to GitHub's API, which is explicitly out of scope for this
first version (no GitHub Source/Collector exists — see
`KERNEL_REQUIREMENTS.md`). First version's Review output is plain text or
a local file; wiring it to post real PR comments is later work, gated on
a GitHub integration that doesn't exist yet either.

## Why a library, not a server

Engineering Review calls Engineering Kernel as a Go function call (`memory.Search(...)`,
`memory.Context(...)`), not an HTTP request — there's exactly one process,
one consumer, and no reason to pay for a network hop and a serialization
boundary that buys nothing yet. If a second consumer shows up that
genuinely needs process isolation (a separately-deployed service, a
different language), HTTP becomes an adapter *in front of* the same Go
API, not a replacement for it — consistent with Engineering Kernel's own
Storage/Search interface discipline (a new caller shouldn't force the
callee's contract to change shape).

## Open questions

- Does Context Requester need the PR *description* (title, body — if this
  runs pre-merge with an open PR, that text exists) or only the diff
  itself? A description ("adds OAuth support") is a much better search
  query than a diff's raw content.
- Should Context Package interleave context with the diff (context next
  to the file it's about) or keep them as separate sections? Affects
  Prompt Builder's design directly.
- Where does "which rules apply to *these specific changed files*" live —
  is that an Engineering Kernel capability (metadata-filtered search scoped to a
  path glob) or an Engineering Review-side filter over a broader Engineering Kernel result
  set? See `KERNEL_REQUIREMENTS.md`.
