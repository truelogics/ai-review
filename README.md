---
doc: README
audience: [human, agent]
status: living
owner: engineering-review
last_reviewed: 2026-08-02
---

# Engineering Review

## What is this?

The first consumer of [Engineering Kernel](../engineering-kernel/) — a tool that reviews a
pull request using real engineering context (architecture, ADRs, rules,
past decisions) instead of just the diff. See [`VISION.md`](VISION.md) for
why, [`ARCHITECTURE.md`](ARCHITECTURE.md) for how, and
[`KERNEL_REQUIREMENTS.md`](KERNEL_REQUIREMENTS.md) for what it needs from
Engineering Kernel that doesn't exist yet — that last document is the actual point
of this repo existing before any code does.

## Why does it exist?

Not to be a product yet. To be a forcing function. Engineering Kernel's kernel has
been built against speculative future needs (Milestones 1-7) for a while
now; the risk of continuing that way is building infrastructure nobody
asked for. Every requirement in this repo comes from designing one real
consumer in detail — if Engineering Review needs it, it's a real kernel
requirement; if it doesn't, it doesn't belong in the kernel yet, no matter
how reasonable it sounds in the abstract.

## Who is it for?

- Engineers who want PR review to draw on more than the diff
- Whoever builds Engineering Kernel next — this repo's `KERNEL_REQUIREMENTS.md` is
  their backlog, derived from a real product instead of imagined ahead of
  time

## Current status

**Documentation only, no code.** This is deliberate — see
`KERNEL_REQUIREMENTS.md`'s note on why. Engineering Kernel itself has no public Go
API yet (everything lives under `internal/`), so no code here could import
it even if written today. That's requirement #1.

## Contributing

Read [`VISION.md`](VISION.md), then [`ARCHITECTURE.md`](ARCHITECTURE.md),
then [`KERNEL_REQUIREMENTS.md`](KERNEL_REQUIREMENTS.md) — in that order,
since each one assumes the last. Significant changes to what this repo
expects from Engineering Kernel should get reflected back into
[`engineering-kernel`](../engineering-kernel/)'s own RFC process, not just noted here and
forgotten.

## Position within the Engineering OS

Engineering Review is the first application built on top of Engineering Kernel.

Its purpose is to validate and improve the Engineering OS by exercising
the kernel in real engineering workflows.

Responsibilities:

- review orchestration
- prompt construction
- provider integration
- evidence validation
- formatting
- benchmarking

Engineering Review is a consumer of Engineering Kernel.

It is **not** the Engineering OS itself.

## Related repos

| Repo | Role |
|------|------|
| [`engineering-kernel/`](../engineering-kernel/) | The kernel this repo consumes |
| [`engineering/`](../engineering/) | Coding standards, rules — the review's rulebook |
| [`roadmap/`](../roadmap/) | Company priorities |
| [`vision/`](../vision/) | Company north star |

## Map

```
engineering-review/
├── README.md                 ← you are here
├── VISION.md                 ← why this product, not just this repo
├── ARCHITECTURE.md           ← the review pipeline
└── KERNEL_REQUIREMENTS.md    ← what it needs from Engineering Kernel, gap by gap
```
