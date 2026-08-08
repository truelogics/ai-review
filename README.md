---
doc: README
audience: [human, agent]
status: living
owner: ai-review
last_reviewed: 2026-08-02
---

# AI Review

## What is this?

The first consumer of [AI Memory](../ai-memory/) — a tool that reviews a
pull request using real engineering context (architecture, ADRs, rules,
past decisions) instead of just the diff. See [`VISION.md`](VISION.md) for
why, [`ARCHITECTURE.md`](ARCHITECTURE.md) for how, and
[`KERNEL_REQUIREMENTS.md`](KERNEL_REQUIREMENTS.md) for what it needs from
AI Memory that doesn't exist yet — that last document is the actual point
of this repo existing before any code does.

## Why does it exist?

Not to be a product yet. To be a forcing function. AI Memory's kernel has
been built against speculative future needs (Milestones 1-7) for a while
now; the risk of continuing that way is building infrastructure nobody
asked for. Every requirement in this repo comes from designing one real
consumer in detail — if AI Review needs it, it's a real kernel
requirement; if it doesn't, it doesn't belong in the kernel yet, no matter
how reasonable it sounds in the abstract.

## Who is it for?

- Engineers who want PR review to draw on more than the diff
- Whoever builds AI Memory next — this repo's `KERNEL_REQUIREMENTS.md` is
  their backlog, derived from a real product instead of imagined ahead of
  time

## Current status

**Documentation only, no code.** This is deliberate — see
`KERNEL_REQUIREMENTS.md`'s note on why. AI Memory itself has no public Go
API yet (everything lives under `internal/`), so no code here could import
it even if written today. That's requirement #1.

## Contributing

Read [`VISION.md`](VISION.md), then [`ARCHITECTURE.md`](ARCHITECTURE.md),
then [`KERNEL_REQUIREMENTS.md`](KERNEL_REQUIREMENTS.md) — in that order,
since each one assumes the last. Significant changes to what this repo
expects from AI Memory should get reflected back into
[`ai-memory`](../ai-memory/)'s own RFC process, not just noted here and
forgotten.

## Position within the Engineering OS

AI Review is the first application built on top of AI Memory.

Its purpose is to validate and improve the Engineering OS by exercising
the kernel in real engineering workflows.

Responsibilities:

- review orchestration
- prompt construction
- provider integration
- evidence validation
- formatting
- benchmarking

AI Review is a consumer of AI Memory.

It is **not** the Engineering OS itself.

## Related repos

| Repo | Role |
|------|------|
| [`ai-memory/`](../ai-memory/) | The kernel this repo consumes |
| [`engineering/`](../engineering/) | Coding standards, rules — the review's rulebook |
| [`roadmap/`](../roadmap/) | Company priorities |
| [`vision/`](../vision/) | Company north star |

## Map

```
ai-review/
├── README.md                 ← you are here
├── VISION.md                 ← why this product, not just this repo
├── ARCHITECTURE.md           ← the review pipeline
└── KERNEL_REQUIREMENTS.md    ← what it needs from AI Memory, gap by gap
```
