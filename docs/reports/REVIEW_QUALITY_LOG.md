---
doc: REVIEW_QUALITY_LOG
audience: [human, agent]
status: living
owner: ai-review
last_reviewed: 2026-08-09
---

# Review Quality Log

The engineering record for improving review quality. Every entry comes
from a real run against a real repository, a benchmark result, or an
observed developer-experience problem — never from a hypothesis about
what might help.

Each issue is assigned **exactly one** failure category: Retrieval,
Ranking, Prompt, Provider, Validator, Evidence, Formatter, UX, or
Performance. Where an issue could plausibly be filed in two, the one
recorded is the **earliest responsible layer** — the layer where the
problem is introduced, not the layer where it becomes visible.

## What this milestone could and could not measure

Sprint 6 Milestone 3 ran with **no Anthropic API credit**. Every request
returned:

```
{"type":"error","error":{"type":"invalid_request_error",
 "message":"Your credit balance is too low to access the Anthropic API..."}}
```

This is the same blocker that stopped the previous session, and it is
unresolved. It splits this milestone cleanly in two.

**Measurable without a live model — and measured here.** The Provider is
one stage of eight. `ReviewTargetProvider` → `TaskBuilder` → AI Memory →
`PromptBuilder` are all fully observable without any model call: the
prompt is a deterministic artifact, and whether the right documents were
retrieved, ranked and presented is a question about that artifact, not
about a completion. `Validator` and `Formatter` were exercised against
real retrieved context using `FakeProvider`. Every entry below rests on
that evidence.

**Not measurable, and therefore not claimed.** Detection, Correctness,
Evidence Quality and Hallucination Rate are properties of a real model's
output. No entry below asserts anything about them, and the Evaluation
Metrics table records them as unmeasured rather than estimating them.
The honest summary of this milestone is: *the grounding pipeline
improved measurably; whether the reviews improved is unverified.*

## Method

Six real historical commits were replayed as if they were pending pull
requests, spanning all three repositories and a deliberate spread of
change shapes (small bug fix, large feature, docs-only, config, and
multi-subject):

| Case | Repository | Commit | What it is |
|---|---|---|---|
| R1 | ai-memory | `0484b87` | FTS5 query-construction bug fix (2 files) |
| R2 | ai-memory | `658dcbf` | `pkg/memory` public SDK (8 files, 846 insertions) |
| R3 | ai-memory | `3515edf` | Configurable ranking (6 files) |
| R4 | ai-review | `393ea3a` | `.eng.yaml` config + severity threshold (10 files) |
| R5 | ai-review | `925f2cc` | Formatter + Claude provider bug fixes (4 files) |
| R6 | engineering | `3ebf16d` | Adds `KERNEL_POLICY.md` (docs-only, 2 files) |

Each ran in a disposable git worktree at `<commit>^` with the commit
cherry-picked but uncommitted, so the working tree holds exactly the
change under review. The worktree was indexed with `eng init` + `eng
index`, then driven through the real pipeline by a throwaway probe that
dumps every intermediate stage. The probe is **not** part of AI Review's
product surface and is not committed — Milestone 3's constraints forbid
new commands, and an instrument is not a feature.

---

## 2026-08-08 — Retrieval — the AI Memory query was truncated alphabetically

**Repository:** engineering, ai-memory (all six cases affected)
**Review target:** `engineering@3ebf16d`, `ai-memory@0484b87`

**Problem.** `TaskBuilder` builds the query AI Memory is asked for
context with. Reviewing the commit that adds `KERNEL_POLICY.md`, the
query it produced was:

```
Added: KERNEL_POLICY.md; Modified: README.md; Mentions: about acceptable
accumulates across actual adopt after against agent all alpha already and
any anyone anything api application applications applies architecture are
area around asked audience become before being both boundaries breaking
build builds can change changing closed code compatibility
```

All forty terms begin with a–c. Not one word describing the actual
change — "kernel", "policy", "consumer", "driven" — reached retrieval at
all. On `ai-memory@0484b87` the cut fell at "keywords", discarding
"retriever", "stopword", "tokenizer" and "quoting" from a commit whose
entire subject is the retriever's tokenizer.

**Root cause.** `extractMentions` sorted the extracted identifiers
alphabetically and *then* applied the 40-term cap. The sort key was
chosen for determinism (RFC-0002 requires the same diff to produce the
same query), and it delivers determinism — but alphabetical order has no
relationship to relevance, so the cap kept whichever terms happened to
sort early. On a prose-heavy diff that is every common English word in
the change.

**Category.** Retrieval. The context that came back was wrong because
the query was wrong; nothing downstream could have recovered it.

**Fix.** `internal/taskbuilder` — rank terms by distinctiveness before
capping. Two signals, both deterministic and purely lexical (no corpus,
no stopword list, no second LLM call): a word lifted out of a compound
identifier is domain vocabulary, and a longer word narrows more than a
short one.

A first attempt scored whole tokens and **made retrieval worse**,
which is recorded here because the correction is the useful part. Ranking
whole identifiers puts test-function names on top — they are the longest
identifiers in any Go diff — and `TestAddRepositoryIsIdempotent` cannot
match anything in an index built from markdown prose. Measured on
`ai-memory@658dcbf`: unique documents retrieved fell from 11 to 8. The
shipped version splits compound identifiers into component words first
("add", "repository", "idempotent"), which is what the index actually
contains.

**Result.** Measured in isolation — holding the two fixes below fixed and
toggling only this one — against a per-case oracle of the documents a
human reviewer would ground each change in:

| Case | Expected document | Before | After |
|---|---|---|---|
| R1 | `docs/architecture/ARCHITECTURE.md` | 4 | **1** |
| R1 | `docs/architecture/DATABASE.md` | 8 | *lost* |
| R2 | `docs/architecture/INTERFACES.md` | *missing* | **8** |
| R3 | `rfcs/0003-engineering-intelligence.md` | 7 | **2** |
| R3 | `docs/architecture/GRAPH.md` | *missing* | *missing* |
| R4 | `rfcs/0001-engineering-review-engine.md` | 1 | 2 |
| R4 | `rfcs/0002-review-pipeline.md` | 6 | **4** |
| R5 | `rfcs/0003-provider-abstraction.md` | 1 | 12 |
| R5 | `rfcs/0002-review-pipeline.md` | 3 | 3 |
| R6 | `CONTRIBUTING.md` | 5 | **3** |
| R6 | `ARCHITECTURE.md` | 9 | **4** |

**6 better, 3 worse, 2 unchanged.** An improvement, not a settled one,
and it should not be described as more than that: n=6 cases, 11 oracle
entries, against an oracle written by the same person who wrote the fix.

**Remaining limitations.**

- **R5 regression, understood.** `rfcs/0003-provider-abstraction.md`
  fell from rank 1 to 12. R5's diff has two subjects — the Markdown
  formatter and the Claude provider — and the formatter half carries more
  identifier-derived vocabulary, so it monopolised the 40-term cap
  ("category reported security severity decoder renders format omits"),
  pushing "claude", "provider" and "api" out entirely. **The cap is
  global across a diff, so on a multi-subject change the wordier file
  wins the whole query.** This is a real, newly-observed defect. It is
  recorded and deliberately not fixed: any fix (per-file term quotas,
  multiple queries per diff) is a design change that should be settled by
  the benchmark suite at scale, not guessed at from one case.
- **R1 regression.** `DATABASE.md` dropped out of the retrieved set
  entirely as "column" and "schema" lost their slots. Net trade, since
  `ARCHITECTURE.md` rose to rank 1.
- The oracle is hand-authored judgment. It is the right metric — "did the
  document a reviewer would cite come back" — but it is not independent
  of the author. `review-benchmarks`' `repository_context` field now
  encodes the same question as reviewable data.

---

## 2026-08-08 — Retrieval — the change under review was returned as its own grounding

**Repository:** engineering, ai-memory
**Review target:** `engineering@3ebf16d`, `ai-memory@658dcbf`,
`ai-memory@3515edf`

**Problem.** Reviewing the commit that adds `KERNEL_POLICY.md`, the six
highest-scoring context chunks were all `KERNEL_POLICY.md` — the file the
diff adds:

```
RelevantFiles: 20
  0.800  KERNEL_POLICY.md
  0.719  KERNEL_POLICY.md
  0.617  KERNEL_POLICY.md
  0.518  KERNEL_POLICY.md
  0.467  KERNEL_POLICY.md
  ...
  0.183  KERNEL_POLICY.md
```

Six of twenty context slots, holding the top five scores, spent showing
the model text it already had in full in the Diff section. `README.md`
(also modified) took a seventh. The same happened on `ai-memory@658dcbf`
(its own new `GO_SDK.md` and `rfcs/0004-public-sdk.md`) and
`ai-memory@3515edf` (`docs/architecture/ARCHITECTURE.md`). It occurs
whenever a diff touches a markdown file, which is the only file type AI
Memory indexes.

**Root cause.** The worktree is indexed *including* the change under
review, and nothing in AI Review excluded the diff's own paths from the
returned `ContextPackage`. Not an AI Memory defect — retrieval answered
the question it was asked correctly.

**Category.** Retrieval.

**Fix.** `internal/promptbuilder` — `flatten` drops context items whose
path is one of the diff's changed files. `PromptBuilder` is the earliest
layer holding both the `ContextPackage` and the `Diff`. Changed paths
remain valid `Reference` targets (`Validator` accepts them from the
diff); they simply cannot be their own evidence.

**Result.** Confirmed removed across all three affected cases, measured
on the emitted prompt (AI Memory still returns these chunks; the fix is
that `PromptBuilder` no longer shows them):

| Case | Context entries in prompt | Self-cited before | Self-cited after |
|---|---|---|---|
| R2 | 23 → 18 | 9 | **0** |
| R3 | 21 → 20 | 5 | **0** |
| R6 | 24 → 16 | 8 | **0** |

**Why this mattered beyond wasted budget.** The Evidence Engine
(Milestone 2) verifies that a quoted excerpt really appears in a
retrieved document. A changed file *is* a retrieved document under the
old behaviour, so a finding could quote the very lines under review and
pass verification — traceability that looks rigorous and establishes
nothing. No live-model run has exhibited this (none was possible), so it
is recorded as a closed hole, not an observed incident.

**Remaining limitations.** Exclusion is by exact path. A renamed file
appears under both its old and new path, and only the new one is
excluded.

---

## 2026-08-08 — Ranking — context was ordered by retrieval's grouping, not by relevance

**Repository:** engineering, ai-memory (all six cases)
**Review target:** `engineering@3ebf16d`, `ai-memory@0484b87`

**Problem.** The prompt listed context in this score order:

```
0.207, 0.188, 0.328, 0.271, 0.195, 0.800, 0.719, 0.617, ...
```

Scores descend *within* runs and jump between them: AI Memory's internal
grouping order, preserved intact. The single most relevant chunk was
presented sixth. On `ai-memory@0484b87` the top-scoring item (0.800) sat
in position 8, below six items scoring 0.19–0.46.

**Root cause.** `promptbuilder.trim` sorted on `Priority` alone with
`sort.SliceStable`. Since `flatten` collapses all of `RelevantFiles`
into a single priority tier (see `KERNEL_REQUIREMENTS.md` #16 — the SDK
gives it nothing finer to sort by), a stable sort left arrival order
untouched inside that tier.

**Category.** Ranking.

**Fix.** `internal/promptbuilder` — `trim` sorts by descending `Score`
within equal `Priority`.

**Result.** Presentation order now tracks relevance exactly. Counting
score inversions (an entry scoring higher than the one above it) in each
emitted prompt:

| Case | Inversions before | Inversions after |
|---|---|---|
| R1 | 3 | **0** |
| R2 | 3 | **0** |
| R3 | 3 | **0** |
| R4 | 2 | **0** |
| R5 | 2 | **0** |
| R6 | 2 | **0** |

On R1 the top-scored document (0.80) moved from position 8 to position
1. Two tests cover the fix, both verified to fail against the previous
comparator.

**Remaining limitations.** The consequential half of this defect is
**latent, not observed.** Because the eviction loop is stable-sorted, a
0.80 chunk could be dropped to keep a 0.19 chunk that merely arrived
first — but the 8000-character budget never bound in any of the six runs
(20 chunks at roughly 100 characters each spend about a quarter of it),
so no real eviction was ever observed. The eviction test constructs a
budget that binds. Whether the budget binds on a repository with more
indexed markdown than these three is untested.

---

## 2026-08-08 — Retrieval — a review can only see its own repository

**Repository:** all three
**Review target:** all six cases

**Problem.** Every one of the six runs returned `Rules: 0` and
`ADRs: 0` — including R6, run against the `engineering` repository
itself, which is the organization's rulebook.

**Root cause.** Two distinct causes, separated by direct test:

1. Partly the query defect above. `eng context --task "kernel policy
   consumer driven ADR decision rules"` against the same indexed
   worktree *does* return `Related ADRs: ADR/0000-template.md`. A
   natural-language query reaches classified groups the truncated
   `Mentions:` query did not.
2. Mostly a kernel limitation. A review of repository X cannot see
   `engineering/`'s rules at all, because there is no way to put two
   repositories in one workspace: `eng --help` lists `add` under
   "Planned, not yet implemented", and `pkg/memory` has no equivalent.

**Category.** Retrieval.

**Fix.** None in AI Review. Per the Kernel Rule this is recorded, not
worked around — `KERNEL_REQUIREMENTS.md` #3, now corrected from
"documentation gap" to blocking, since that document had asserted for
two sprints that `eng add` existed. It does not.

**Result.** Unchanged and unfixable inside AI Review.

**Remaining limitations.** This is the most consequential finding of the
milestone. AI Review's central claim — that grounding a review in the
organization's documented decisions beats an ungrounded model — is
**currently untestable on a real repository**, because the documented
decisions live in a repository the review cannot see. `review-benchmarks`
works around it by placing rules inside each case's own `repository/`
fixture, which is not how any real repository is laid out. Everything
Milestone 3 measured concerns a review grounded in one repository's own
documents only.

---

## Evaluation metrics

Measured independently, never combined into a single score.

| Metric | Status | Evidence |
|---|---|---|
| **Detection** | Not measured | Requires a live model. |
| **Correctness** | Not measured | Requires a live model. |
| **Repository Context** | **Improved, measured** | Oracle-document rank across 6 real reviews: 6 better, 3 worse, 2 unchanged. Circular self-grounding eliminated (6 of 20 slots recovered on R6). Context now presented in relevance order. |
| **Evidence Quality** | Not measured; one hole closed | Excerpt verification is unchanged, but a changed file can no longer serve as its own evidence source. Ceiling remains bounded by `KERNEL_REQUIREMENTS.md` #15 — snippets are short FTS5 highlights (120 retrieved chunks this milestone: mean 107 characters, range 42–201), so an excerpt can never be more than a fragment. |
| **Traceability** | Not measured | Requires a live model. `review-benchmarks` now scores it separately from Detection, which is the prerequisite. |
| **Hallucination Rate** | Not measured | Requires a live model. `Validator`'s path check is unchanged and covered by tests. |

Four of six are unmeasured. That is the accurate state of this
milestone, and no proxy is offered for them.

## Performance

Not a problem, and not worth optimising. Across the six runs: target
resolution 34–40 ms, task building 0.2–3.2 ms, AI Memory retrieval
19–49 ms, prompt building 23–229 µs. Prompts ran 6.9 KB–37 KB
(≈1.7k–9.3k tokens). Every stage is dominated by the single network call
to the Provider, which the pipeline bounds at two minutes. No entry
filed.

## Open items, not fixed

Recorded deliberately without a fix, because each needs evidence this
milestone could not gather.

1. **Retrieval — a multi-subject diff's query is monopolised by its
   wordiest file.** Observed on R5. Any fix is a design change; it should
   be settled against the benchmark suite at scale.
2. **Retrieval — retrieved chunks cluster on few documents.** Every case
   returns 20 chunks, but they cover as few as 7 distinct documents (R4)
   or 9 (R5), against 13–14 for the other four. Whether spending those
   slots on more documents rather than more chunks of the same document
   improves a review is unknown without a model in the loop.
3. **Prompt — all five collapsed groups are labelled "Architecture &
   Documentation."** An RFC, a code of conduct and a pull-request
   template are presented as equally authoritative. Blocked on
   `KERNEL_REQUIREMENTS.md` #16.
4. **Rename handling in changed-path exclusion.**

## What would change the picture

One thing: **API credit**. With a live Provider, the 25 benchmark cases
run grounded and ungrounded would settle Detection, Correctness,
Evidence Quality, Traceability and Hallucination Rate at n=25 with a
per-metric oracle — and would validate or falsify the 17 unrun cases'
`ungrounded_baseline` predictions, two of which `FINDINGS.md` shows were
already wrong for the eight cases that *have* run.

**Is AI Review ready for a first public alpha? Not yet, and this
milestone did not answer the question it was meant to.** Its grounding
pipeline is measurably better and its defects are documented. But the
product's central claim rests on grounding a review in an organization's
engineering knowledge, and today a review cannot see any repository but
its own (`KERNEL_REQUIREMENTS.md` #3). That is a blocking gap for the
claim, independent of model quality — and it is the thing to fix before
asking the alpha question again.

---

## 2026-08-09 — Retrieval/Ranking — rule *selection* works; rule *relevance* does not

**Repository:** ai-review, grounded in `engineering` via a shared workspace
**Review target:** `ai-review@4f8f3c2` (adds `output_config` JSON Schema to the Claude provider)

**Status of earlier entries.** Sprints 7–8 changed three things this log
asserted. Multi-repository workspaces have a CLI and a review can now
retrieve another repository's rules (`Rules: 0` is no longer the state).
Rules are selected by declared `applies_to` scope rather than text
similarity (ai-memory RFC-0005). Evidence verification moved into the
kernel (RFC-0006). The entries above stand as records of what was true
when written; this one supersedes their conclusions.

**The measurement.** The first run of the benchmark design this project
actually needs — **Claude Code alone vs Claude Code + engineering-mcp**,
same model, same diff, same day — rather than AI Review's own pipeline
against a dead API key. This design needs no Anthropic credit, which is
why it could run at all.

**Arm A (ungrounded)** produced three findings from the diff alone: a
hand-maintained `findingSchema` duplicating `validator.rawFinding` (the
code's own comment says "keep the two in sync"), `OutputConfig` lacking
`omitempty` so it serializes on every request, and an untyped
`map[string]any` schema unchecked at compile time.

**Arm B (grounded)** called `find_engineering_rules` and `get_context`.
Seven rules came back, all correctly scoped to Go files. **None governed
the defect.** `go-wrap-errors` ranked first at 0.19, and only because
its own example text contains "validator: parse provider output: invalid
character" — a coincidental match against the rule's illustration, not
against the change. The other five scored 0.00.

**Arm B added no finding Arm A did not have.**

**Root cause.** Scope selection answers "which rules *could* apply to
these files" and stops there. Ordering within that set is by text
similarity, which RFC-0005 established is the wrong signal for rules —
so with seven rules and five scoring zero, the order is arbitrary. The
capability that is missing is the one between them: *which of the rules
governing these files bears on **this** change.*

**Category.** Ranking. Retrieval returned the right candidate set; what
failed was ordering within it.

**Fix.** None. Recorded, not fixed, per Rule #5: one case is not enough
to choose between the candidate designs (rank by pattern specificity, so
`internal/provider/**` outranks `go`; rank by rule severity; or admit
that "does this rule bear on this change" is a reasoning task and belongs
to the consumer, not the kernel). RFC-0005 already deferred specificity
ranking for exactly this reason and this is the first evidence bearing
on it.

**Remaining limitations, stated plainly.**

- **n=1, and the case was unfavorable by construction.** The defect —
  a hand-duplicated schema — is generic, and no organizational rule
  covers it. `FINDINGS.md` predicted this shape: grounding cannot help
  where the issue is not organizational. A fair reading needs cases whose
  defect *is* covered by a rule, which this run does not include.
- **The baseline is not blind.** Both arms were the same model in one
  session, which had already read much of this codebase. Arm A is
  therefore a stronger baseline than a cold one, which understates
  grounding's value rather than overstating it — but it is not the clean
  comparison the design calls for. A real run needs separate sessions.
- **This measures retrieval reaching a reasoning client, not review
  quality.** Detection, Correctness, Evidence Quality, Traceability and
  Hallucination Rate across the 25-case suite remain unmeasured, exactly
  as this document has said since Milestone 3. What changed is that the
  instrument now exists and needs no API credit.
