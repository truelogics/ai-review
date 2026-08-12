---
doc: VISION
audience: [human, agent]
status: draft
owner: engineering-review
last_reviewed: 2026-08-02
---

# Vision

## Problem

A PR review today only sees the diff. It doesn't see why the code it's
touching exists (architecture), what decision shaped it (ADRs), what
rule it's supposed to follow (coding standards, security rules), or
whether this same mistake got made and fixed before (past PRs, past
bugs). A reviewer who's been on the team for years carries all of that in
their head; a reviewer who hasn't, or a first-pass automated check,
doesn't — and re-derives it from scratch every time, or misses it
entirely.

## Solution

**Engineering Review** takes a pull request and a real engineering context —
architecture, ADRs, rules, related history — assembled by Engineering Kernel, and
produces a review informed by that context, not just the diff. The
workflow:

```
Repository → Engineering Kernel → Context Package → LLM → Review
```

Engineering Review is not the interesting part of this project. It's the
*forcing function*: the first real consumer that tells Engineering Kernel's kernel
what it actually needs to support, instead of what seemed reasonable to
build ahead of time.

## Principles

- **Dogfooding over speculation.** Every capability Engineering Kernel grows from
  here forward should trace back to "Engineering Review needed this," not "this
  seemed like a natural next milestone."
- **A library, not a server.** Engineering Kernel is consumed as a Go SDK call, not
  an HTTP round-trip, until there's a second consumer that actually needs
  network isolation. See ARCHITECTURE.md.
- **The diff is not enough, but it's still the anchor.** Context
  enrichment (ADRs, rules, related PRs) exists to inform a review of *this
  diff* — Engineering Review doesn't review a repository in the abstract.

## Success (first version)

A developer opens a PR touching authentication code. Engineering Review returns:
the relevant ADR, the applicable security rule, and a note if a similar
change broke something before — without the developer having to know any
of that existed, let alone go find it.

## Non-goals (first version)

- Autonomous merge/approval — a human still decides.
- Replacing human review entirely.
- Any Source beyond what Engineering Kernel already indexes (filesystem/git) — no
  GitHub PR/Issue ingestion yet (see `KERNEL_REQUIREMENTS.md` — this is
  one of the gaps, not solved by wishing it away here).
