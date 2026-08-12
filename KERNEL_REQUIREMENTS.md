---
doc: KERNEL_REQUIREMENTS
audience: [human, agent]
status: draft
owner: engineering-review
last_reviewed: 2026-08-04
---

# Kernel Requirements

> This is the actual point of this repo existing before any code does.
> Every item below comes from walking `ARCHITECTURE.md`'s pipeline stage
> by stage against Engineering Kernel's *real, current* implementation (Milestones
> 1-7) — not from imagining what a kernel might someday need. Where AI
> Memory already does exactly what's needed, that's stated too; the
> gaps are only interesting in contrast to what's already solid.

## What Engineering Kernel already provides

Worth stating plainly, since a gap list reads as more critical than it
is: the actual retrieval pipeline this repo needs — index a repo, search
it, gather grouped context for a task — already exists and works
(`internal/indexer`, `internal/search`, `internal/retriever`,
`internal/contextbuilder`, verified end-to-end through Milestone 6/7).
Nothing below says "rebuild retrieval." Everything below is either "make
it reachable from outside the module" or "extend it slightly for a
review-shaped task instead of a question-shaped one."

## Blocking — required before any Engineering Review code can exist at all

### 1. No public Go API — everything is under `internal/`

Every package this repo would need
(`internal/kernel`, `internal/search`, `internal/retriever`,
`internal/contextbuilder`, `internal/indexer`, `internal/storage/sqlite`,
`internal/collector/filesystem`, `internal/parser/markdown`) lives under
`internal/`. Go's own visibility rule means no code outside the
`github.com/truelogics/engineering-kernel` module — including this sibling
repo — can import any of it, full stop. This isn't a design gap so much
as a hard compiler wall.

**What's needed:** a `pkg/` surface (already reserved, empty, since Step
7) that re-exports whatever a library consumer actually needs. Not
"promote everything to `pkg/`" — a deliberate, narrow public API (see
#2), because whatever lands in `pkg/` immediately becomes something this
repo (and anything else that shows up later) can depend on and break
against.

### 2. No `memory.Index()` / `memory.Search()` / `memory.Context()` facade

Today, wiring `Collector` + `Parser` + `Normalizer` + `Chunker` +
`Indexer` + `Storage` + `Graph` + `Search` + `Retriever` +
`ContextBuilder` together happens once, ad hoc, inside `internal/cli`'s
functions (`Init`, `Index`, `Sync`, `Search`, `Context`) — and that
wiring is itself unexported. A library consumer shouldn't need to know
`Collector`/`Parser`/`Chunker` exist at all; it wants three verbs.

**What's needed:** a public type (`memory.Memory` or similar) whose
construction hides the wiring `internal/cli` currently duplicates, with
roughly the shape the original Step 8 prompt already sketched:

```go
m, err := memory.Open(workspaceDir)
result, err := m.Index(ctx, repoPath)       // or Sync
bundle, err := m.Context(ctx, task)
```

### 3. ~~No documented multi-repo workspace pattern~~ — RESOLVED (Sprint 7)

Engineering Review reviewing some application repo almost certainly also wants
`engineering/`'s rules and ADRs in the same search — a target repo's own
architecture *and* the org-wide rulebook, not one or the other. AI
Memory's Workspace already technically supports this (`eng add` registers
more repos into one workspace) — but there's no documented pattern for
"attach the standard engineering knowledge base to any arbitrary target
repo," and the facade in #2 needs to make this easy, not just possible.

**Correction (Sprint 6 Milestone 3):** "already technically supports
this" was wrong. `eng --help` lists `add` under "Planned, not yet
implemented", so there is no CLI way to attach a second repository.

**Correction to the correction (Sprint 7) — and this entry's real
lesson.** The paragraph above then overreached in the opposite
direction, claiming there was "no way at all — CLI or SDK." That was
also wrong: `pkg/memory.AddRepository` existed the whole time, and
`Memory.Context` already searched across every registered repository.
Attaching two repositories and retrieving from both was a dozen lines of
Go, and had been since Sprint 3.

This entry has now been wrong twice, in opposite directions, for the
same underlying reason both times: it was written from a *description*
of Engineering Kernel — first its design documents, then its CLI help text —
instead of from running it. The rule this earns: **a kernel requirement
is not recorded until the gap has been reproduced against the running
kernel.** Reading is how a gap is suspected; a failing run is how it is
known.

**What was actually blocking `Rules: 0`**, established by testing each
cause in isolation (Sprint 7):

1. **`engineering/` contained no rules.** Its `rules/` directory held one
   placeholder README and a registry of `.yaml` files — a format AI
   Memory does not index, so even the three that existed were invisible.
   The rulebook was empty, and unreadable where it was not empty.
2. **`rules/README.md` classified as a readme, not a rule.**
   `inferDocType` tested `base == "readme.md"` before the path segments.
3. **No CLI surface.** Multi-repository workspaces worked from Go and
   from nowhere else, so nobody built one.

All three are fixed. A review of `engineering-review`, against a workspace also
holding `engineering`, now retrieves rules from `engineering` — the
first time any Engineering Review run has retrieved an engineering rule.

**Resolved.** `eng workspace create/list/attach/detach` ships, `eng
index` indexes every attached repository, and `.eng.yaml`'s
`review.workspace` points a review at a workspace. A review of
`engineering-review` against a workspace holding `engineering-review` and `engineering`
retrieves `engineering`'s rules.

**What remains genuinely missing** is narrower than this entry claimed
and is tracked as its own work: a first-class `workspaces` table and
named workspaces, repository priority, "rules-only" repositories, and
duplicate-path resolution across repositories. Repository attribution
(the last of those) is now returned on every `FileContext`. The rest are
the subject of Engineering Kernel's Workspace Model RFC, and none of them blocks
Category B today.

## Needed to complete a first working pipeline (not to prototype retrieval alone)

### 4. `ContextBuilder`'s output is terminal-shaped, not prompt-shaped

`contextbuilder.ContextBuilder.Build()` returns
`AssembledContext{Task, Body string}` — `Body` is plain text formatted
for a terminal (`eng ask`'s actual use case). An LLM prompt needs more:

- **Token-budget awareness** — trimming lower-priority groups when the
  bundle plus the diff would exceed the model's context window. Nothing
  in the kernel today estimates size/token count for a `SearchResult` or
  a `RetrievalGroup`.
- **Citable structure** — so the LLM can say "per ADR-0003" and that's
  checkable, not prose the reviewer has to trust. A flat text blob
  doesn't preserve which fact came from which source document.

**Good news:** `kernel.ContextBuilder` is already an interface — AI
Review can supply its own implementation without changing Engineering Kernel,
*once #1 makes the interface and `RetrievalBundle` importable at all*.
This is really a corollary of #1, not a separate kernel change, but it's
worth naming so nobody assumes the existing text-formatting
`ContextBuilder` is what a prompt-building consumer should reuse as-is.

### 5. No git-diff-range input anywhere in the kernel

`internal/collector/filesystem`'s `IncrementalCollector` already knows
how to diff against a single commit (`CollectChanged`, for `eng sync`).
Nothing accepts an arbitrary *range* (`main...HEAD`) the way a PR review
needs. This may not need a kernel change at all — `ARCHITECTURE.md`'s
Diff Reader stage could shell out to `git diff` itself and only hand AI
Memory the resulting file list/description — but it's an open question
whether diff-range reading belongs in Engineering Review or is generically useful
enough that `internal/collector/filesystem` should expose it too.

## Real gaps, not blocking a first version

### 6. ~~No path-glob-scoped rule lookup~~ — RESOLVED (Sprint 7, engineering-kernel RFC-0005)

**Confirmed by measurement, then fixed (Sprint 7).** This entry was speculative when
written. It is not now: the first Engineering Review run that ever retrieved an
engineering rule retrieved `rules/ts-no-floating-promises.md` — a
TypeScript rule — for a diff touching only Go files. Every rule carries
an `applies_to` glob in its front matter; retrieval reads none of it, so
rule relevance is decided purely by text similarity. With a rulebook of
ten rules that is noise; with a hundred it is the difference between a
rule section worth reading and one worth ignoring.

**Resolved by engineering-kernel RFC-0005**, which also corrected the shape this
entry assumed. Scoping as a *filter* over search results — what "path-
glob-scoped rule lookup" implies — removed the wrong rule and surfaced
nothing in its place, because a violation rarely quotes the rule it
violates: the reviewed change's vocabulary and the governing rule's text
shared no words at all. Rules are now *selected* by declared scope and
merely ordered by text relevance. A Go change returns the Go rules; a
markdown change returns the markdown rule; neither returns the other's.

Engineering Review's part is `Reviewer` passing `diff.Paths()` to
`memory.ContextFor`.

`DOMAIN_MODEL.md`'s original Rule design included `applies_to: string[]`
(glob patterns) and `KNOWLEDGE_MODEL.md` names "what rules apply to this
path?" as a goal — but the schema and Search that actually got built
(Step 7/8) never wired glob-matching against a set of changed file paths.
Today, "which rules apply to this PR" can only mean "keyword-search the
Rules group and hope the terms overlap," not "give me every rule whose
`applies_to` glob matches `apps/auth/**`." For a PR review, this is the
difference between a useful answer and a lucky one.

### 7. Rule severity isn't a queryable field

Rules carry conceptual `severity` (error/warn/info) in the domain model,
but the markdown parser only extracts front-matter into generic
Metadata/Tags — nothing marks severity as special, so Engineering Review can't
ask for "error-severity violations first."

### 8. No "similar past PRs" — no PR/Issue ingestion exists

Confirmed non-goal since RFC-0001, still true today. This repo's own
`VISION.md` explicitly excludes it from a first version for exactly this
reason. Recorded here so it isn't forgotten once a GitHub Source
eventually gets built (deferred, per the current decision not to build
M9 yet) — "similar previous PRs" is *this* requirement, specifically,
not a vague future nice-to-have.

### 9. No ownership/"who should review this" signal

`Person` is still a DOMAIN_MODEL.md concept, not a real entity (Milestone
3+, unimplemented). Not needed for context-quality review comments; would
matter for auto-assigning reviewers, which is out of scope per
`VISION.md`'s non-goals anyway.

### 10. No Document-to-code mapping (which files does this ADR actually describe)

Relationships today are Document↔Document only (Milestone 1's scope).
"Does ADR-0003 actually relate to `apps/auth/*.go`" isn't answerable —
that would need Component/Service as real entities (still deferred per
`KNOWLEDGE_MODEL.md`'s own open questions), not just documents.

### 11. No versioning/compatibility contract

The moment this repo imports Engineering Kernel as a Go module, someone needs a
policy for what "breaking change" means and how it's communicated (semver
tags? a documented deprecation window?). Doesn't exist yet because
nothing has needed it yet — this repo existing is what makes it needed.

### 12. No "ensure this is indexed" convenience for CI

Running in CI, Engineering Review needs the target repo indexed before it can
request context. Today that's a separate `eng sync` step a CI job would
have to know to run first. Workable, but the facade in #2 should probably
make "index if stale, then get context" one call, not two steps a caller
can forget to sequence correctly.

### 13. Branch semantics for context are undecided

If Engineering Kernel indexed `main` before this PR's branch diverged, does its
context reflect `main`'s architecture docs, or does `eng sync` see the PR
branch's checked-out state (including any docs *this PR* changed)? Not a
missing capability so much as an undecided semantic worth deciding
deliberately rather than by accident of whatever happens to be checked
out when indexing runs.

## Discovered building the Evidence Engine (Sprint 6 Milestone 2)

Milestone 2 upgraded Findings from bare file-path References to
verified Evidence — a Finding can now cite an exact excerpt Validator
confirmed is actually present in what Engineering Kernel returned, not just a
path that happens to exist (see `internal/validator/validator.go`'s
`matchEvidence`/`snippetsByPath`). Building this against the *current*
`pkg/memory` SDK, with no kernel changes, surfaced two real limitations
— not assumed, felt directly while implementing and then confirmed
against the live Anthropic API (`review-benchmarks/repository-knowledge/
architecture/bypassing-layering`, 2026-08-04).

### 14. `ContextPackage` exposes no section/heading data, so Evidence can never cite one

**What Engineering Review attempted:** populate `domain.Evidence.Section` (e.g.
"Layering") alongside each verified excerpt, so a citation reads
"ARCHITECTURE.md, Layering section" instead of just "ARCHITECTURE.md."

**Why the current SDK can't support it:** `internal/chunker.Chunker`
already computes this — every `domain.Chunk` carries a `Heading` field,
and it survives all the way to `internal/search.Search`'s
`kernel.SearchResult.Chunk.Heading` (confirmed by reading
`internal/storage/sqlite/search.go` and `internal/search/search.go`).
It is discarded at exactly one point: `pkg/memory/convert.go`'s
`toFileContexts`, which builds a `FileContext{Path, Score, Snippet}`
from a `kernel.SearchResult` and never reads `.Chunk` at all. The data
already exists in the kernel; it simply never crosses the `pkg/memory`
boundary. Because of this, Engineering Review's Evidence Engine never asks a
Provider for a Section (see `internal/promptbuilder`'s Output Schema) —
the model is never shown heading data in the first place, so accepting
one from it would be inviting a plausible-sounding fabrication, not
grounding. `domain.Evidence.Section` exists as a field today but Validator
never populates it — see its doc comment.

**Smallest kernel capability that would solve it:** add `Heading string`
to `pkg/memory.FileContext` and set it from `r.Chunk.Heading` in
`toFileContexts` — no new retrieval logic, no schema change, just
stopping the drop of data the kernel already has.

**Why this is a reusable kernel feature, not an Engineering Review-specific one:**
any consumer building a citation ("per ADR-0003, section X") needs the
same thing. This is what makes retrieved knowledge citable at the
sub-document level at all — a generically useful, retrieval-shaped
capability, not something specific to how Engineering Review renders a Finding.

### 15. `ContextPackage`'s `Snippet` is a short, truncated FTS5 highlight, not the source content

**What Engineering Review attempted:** verify a Provider-claimed excerpt against
the actual retrieved document text, to decide whether to keep or drop an
Evidence entry (RFC-0002's anti-hallucination discipline, extended to
excerpts).

**Why the current SDK can't support it well:** the only text
`memory.FileContext` exposes is `Snippet`, built by
`internal/storage/sqlite/search.go`'s
`snippet(chunks_fts, 0, '**', '**', '...', 12)` — SQLite FTS5's snippet
function, deliberately short (12 tokens) and wrapped in `**`/`...`
markup meant for a terminal, not for exact-text verification. Two
concrete effects observed dogfooding against the live API:
(a) a Provider naturally echoes the markup back verbatim when quoting
what it was shown, so Validator's match check has to normalize `**`/`...`
away on both sides before comparing (`normalizeForMatch`), and the kept
Excerpt has to be re-cleaned for display (`cleanExcerpt`) — real,
observed noise from treating a search-result artifact as if it were
source text; (b) the excerpt itself is often cut off mid-sentence (the
live run's kept evidence ends "`Code under \`cmd/\` may...`" — genuinely
truncated, not abbreviated by Engineering Review), and the model correctly said so
in the Review's own Questions section. A true excerpt that falls just
outside FTS5's 12-token window around the match would fail verification
and get silently dropped — a false negative in the anti-hallucination
check, not a true one.

**Smallest kernel capability that would solve it:** expose the
underlying chunk's full `Content` (already on `domain.Chunk`, already
retrieved to produce the FTS5 snippet in the first place) via
`pkg/memory.FileContext`, alongside or instead of the truncated
`Snippet` — e.g. a `Content string` field a consumer can verify
substring claims against directly, with `Snippet` kept as-is for
terminal display.

**Why this is a reusable kernel feature, not an Engineering Review-specific one:**
"can a consumer trust that a quoted excerpt is real" is a property of
the retrieval API's shape, not of any one consumer's review logic —
any programmatic consumer of `pkg/memory.Context` doing its own
verification (evidence, citations, fact-checking) hits the same wall
at the same layer.

## Discovered dogfooding real repositories (Sprint 6 Milestone 3)

### 16. `ContextPackage` collapses five distinct retrieval groups into one `RelevantFiles` field

`internal/retriever` classifies results into nine groups —
Architecture, Related ADRs, Rules, Related RFCs, Roadmap,
Documentation, Related Issues, Related PRs, Other — and `eng context`
prints all nine. `pkg/memory.ContextPackage` exposes five fields, so
Architecture, Related RFCs, Roadmap, Documentation and Other are all
flattened into `RelevantFiles` before a programmatic consumer sees
them. The classification exists; the SDK discards it.

**What Engineering Review needed:** to distinguish an architecture document from
an RFC from a pull-request template, because RFC-0002's context-priority
table is defined in exactly those terms (Architecture 100, Rules 95,
Related ADRs 90, Related PRs 75, Documentation 60, README 20).

**Measured impact.** Reviewing `engineering@3ebf16d`, one
`RelevantFiles` list contained `ARCHITECTURE.md`, `RFC/0000-template.md`,
`CODE_OF_CONDUCT.md`, `templates/pull_request_template.md` and
`skills/README.md`, and `PromptBuilder` had no way to label them as
anything other than one undifferentiated "Architecture & Documentation"
section — so a code-of-conduct chunk and an architecture document are
presented to the model as equally authoritative. `promptbuilder.flatten`
already carries a comment recording that it collapses these to a single
priority tier rather than guessing from file paths; this is that comment,
promoted to a measured requirement.

**Why the current SDK can't provide it:** `ContextPackage`'s five fields
are the contract. The information is present one layer down
(`kernel.RetrievalGroup` carries the label) and is thrown away at the
`pkg/memory` boundary.

**Smallest reusable kernel capability:** preserve the group label per
`FileContext` — one `Group string` field, or a
`map[string][]FileContext` — so any consumer can apply its own priority
policy. Reusable because "how authoritative is this document" is a
question every programmatic consumer of `Context` has to answer, and
none of them can answer it from a path.

### 17. No way to ask whether a workspace has been indexed

`review .` must refuse to run against an unindexed workspace, since
`memory.Open` will happily create an empty one and the review would then
be silently ungrounded — a review that looks normal and cites nothing.
`pkg/memory` exposes no way to ask, so `cmd/review/main.go` stats
`.eng/memory.db` directly: a file path documented in `GO_SDK.md`, not an
API. The consumer is depending on the kernel's on-disk layout.

**Smallest reusable kernel capability:** something on `*Memory` that
answers it — `Indexed() bool`, or the existing `eng status` health
report exposed through the SDK. Any consumer that must not run
ungrounded needs this, and the alternative is every one of them
hard-coding the same path.

## Summary: what this means for Engineering Kernel's next milestones

Per the standing rule — "does this make Engineering Review better?" — items 1-3
are the actual next kernel milestones, in order, since nothing past them
is buildable without them. Items 4-5 complete a first working pipeline.
Items 6-13 are real, but only become urgent once a first version of AI
Review is running against real PRs and these limits are actually felt,
not just anticipated — which is the entire point of building this repo's
documentation before its code.

Items 16-17 were discovered by running the pipeline against real
repositories (Sprint 6 Milestone 3), and that milestone also **corrected
#3**, which this document had asserted wrongly for two sprints because
it was written from Engineering Kernel's design rather than from running it.
`eng add` does not exist. Nothing can put a target repository and
`engineering/` in one workspace, which makes #3 blocking for Engineering Review's
central claim rather than a documentation nicety — the single most
important line in this document today.

That correction is itself the strongest argument for the discipline this
file exists to enforce: a requirement derived from reading code was
wrong in the direction that mattered, and only a real run found it.

Items 14-15 are the first two items in this document that were
discovered by actually building a feature against the real SDK (Sprint
6 Milestone 2), rather than by reading Engineering Kernel's code in the abstract
— exactly the "consumer-driven, not assumed" discipline this document
exists to enforce. Neither blocks the Evidence Engine from working
today (both degrade gracefully: no Section is ever shown rather than a
fabricated one; Excerpts that fail verification are dropped rather than
shown unverified) — they're recorded here as candidates for Engineering Kernel's
next milestone once this pattern repeats, not implemented around, and
not requested as a kernel change yet.
