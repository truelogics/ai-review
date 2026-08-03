---
rfc: 0003
title: "Provider Abstraction"
status: draft
author: founding-team
created: 2026-08-03
supersedes:
superseded_by:
resulting_adr:
---

# RFC 0003 — Provider Abstraction

> Implementation RFC — companion to [RFC-0001](0001-engineering-review-engine.md)
> (defines the `Provider` interface itself, frozen as of Version 0.2) and
> [RFC-0002](0002-review-pipeline.md) (one call, lowest-temperature
> setting, exactly one retry, structured output). This RFC does not
> change `Provider`'s signature — `Complete(ctx, prompt) (Completion,
> error)` stays exactly as RFC-0001 defined it. It specifies what a
> `Provider` implementation must do internally to honor RFC-0002's
> promises, and the shared machinery (retry, error classification, token
> accounting) that shouldn't be duplicated per backend. Deliberately
> vendor-agnostic: no specific LLM vendor is named anywhere in this
> document, so this RFC doesn't need to change when a second backend is
> added.

## Summary

Defines what any `Provider` implementation owes the rest of the engine:
how it's configured, how it reports token usage, how it classifies its
own failures, how retry is applied without every implementation
reimplementing it, how timeouts and cancellation work, and how
structured output is requested. None of this changes the `Provider`
interface (RFC-0001 Section 8) — it's the contract behind that one
method, the same way RFC-0002 was the contract behind `Reviewer`.

## Motivation

`FakeProvider` (RFC-0002 Rollout step 0) never needed any of this — it
never errors, never times out, never costs anything. A real backend
does all four, and if each `Provider` implementation invents its own
answer, `review .`'s behavior becomes backend-specific in exactly the
way RFC-0001's Extensibility section promised it wouldn't be. This RFC
exists so the first real `Provider` and the second one (whenever it
arrives) both plug into the same retry policy, the same error shape,
and the same configuration convention — the actual proof of RFC-0001's
"adding a Provider is one implementation, nothing else changes" claim.

## Proposal

### Configuration: owned by each implementation, not by Reviewer

Each `Provider` implementation defines its own configuration (API key,
base URL, model identifier, request timeout ceiling) as a plain struct
it's constructed with. `Reviewer` never sees this — it holds an
`engine.Provider` interface value, exactly as RFC-0001 specified.
Credentials are read from an environment variable at construction time,
not threaded through `Prompt` or embedded in `ReviewSession` — a
`ReviewSession` that gets logged (Trade-offs & risks, RFC-0002) should
never carry a secret. Wiring (which environment variable, which
implementation gets constructed) lives in `cmd/review`, the same place
RFC-0001 Section 10 already called "a configuration concern."

### Token accounting: on `Completion`, observational only

`Completion` (a supporting type RFC-0001 Section 9 deliberately left
undefined) gains a `Usage` field: input and output token counts, when a
backend reports them. This is for observability — a `ReviewSession`
should be able to answer "what did this review cost" — not for
enforcement. No budget cutoff, no truncation-by-cost in this RFC; that's
future work if real usage data ever justifies it.

### Error model: classified, not just wrapped

A `Provider` implementation's failures get classified into a small,
fixed set of kinds — timeout, rate limit, authentication, invalid
response (structured output that doesn't parse), and an unknown
fallback — carried on a typed error, not just a wrapped `error` string.
This is what lets `cmd/review` actually distinguish RFC-0002's exit code
4 (provider failure) from exit code 1 (system error) instead of treating
every failure the same way — a gap the FakeProvider milestone left open
because `FakeProvider` never fails.

### Retry: one shared policy, not one per implementation

RFC-0002 already decided *what* the policy is (exactly one retry, no
backoff, no indefinite retry loop). This RFC decides *where it lives*:
a single retry decorator that wraps any `engine.Provider` and retries
only on the transient error kinds (timeout, rate limit) — never on
authentication failures or invalid responses, where retrying identically
cannot help. Composed at construction time in `cmd/review`
(`provider.WithRetry(realProvider, 1)`), not written into each backend's
`Complete` method. A second backend gets the same retry behavior for
free, and the policy can change in one place if RFC-0002 is ever
amended.

### Timeouts & cancellation: the caller's job, not the Provider's

A `Provider` implementation must respect `ctx`'s deadline and
cancellation and must not impose a default timeout of its own — if the
caller passes a `context.Context` with no deadline, the call can run
until the backend itself responds or errors. Setting a sensible default
deadline is `cmd/review`'s job (`context.WithTimeout` before invoking
`Reviewer.Review`), done once, not duplicated per implementation. This
mirrors RFC-0002's own reasoning for why token-budget policy lives in
`PromptBuilder`, not scattered per caller: one place owns a cross-cutting
policy.

### Structured output: a contract on `Completion.Text`, not on the wire format

Every `Provider` implementation must return `Completion.Text` containing
JSON matching `Validator`'s expected `Finding[]` schema (RFC-0002). *How*
a specific backend gets there — a native structured-output or
tool-calling mode, or a prompted instruction plus lenient parsing — is
that implementation's own concern, not something this RFC or `Reviewer`
prescribes. This was RFC-0002's own open question ("exact wire format
instruction"); this RFC resolves the *contract* (what comes out of
`Complete`) while deliberately leaving *how a given backend gets there*
unspecified, since that's inherently backend-specific.

## Alternatives considered

- **Put retry logic inside every `Provider` implementation.** Rejected:
  duplicates a policy decision RFC-0002 already made once, and risks a
  second backend silently implementing a different retry count or
  backoff strategy.
- **Add a `Config` parameter to the `Provider` interface itself.**
  Rejected: `Provider`'s signature is frozen (RFC-0001 Version 0.2,
  "Engineering Review Engine v0.1 Architecture Frozen"). Configuration
  belongs to construction, not to the interface `Reviewer` depends on.
- **Let `Reviewer` classify Provider errors itself (inspecting error
  strings).** Rejected: string-matching errors is fragile and couples
  `Reviewer` to backend-specific wording. A typed error classified by
  the `Provider` implementation itself is the only place that actually
  knows what happened.
- **Give `Provider` its own default timeout.** Rejected: a caller-set
  deadline (via `context`) is the idiomatic Go pattern and keeps timeout
  policy in one place (`cmd/review`) instead of duplicated with
  potentially inconsistent values across implementations.

## Trade-offs & risks

- **Error classification is only as good as each implementation's
  mapping.** A backend that returns an ambiguous or undocumented error
  shape may get misclassified as "unknown" — acceptable for v1; refine
  the mapping when a real misclassification is observed, not
  speculatively now.
- **Token accounting has no enforcement.** A real review's actual cost
  is invisible until someone reads `Completion.Usage` off a
  `ReviewSession` — there's no dashboard or budget alert in this RFC.
  Accepted: observability before enforcement, same ordering RFC-0002
  applied to token *limits* (approximate first, precise later, only if
  it turns out to matter).
- **The retry decorator retrying rate limits doesn't back off.** A
  provider under sustained rate-limiting gets one immediate retry that
  may hit the same limit. Accepted for v1 (RFC-0002's explicit "no
  backoff, no indefinite retry" decision) — revisit if this actually
  happens in practice, not before.

## Rollout

1. `Completion.Usage` and the `Provider` error type/kinds (supporting
   types, no interface change).
2. The retry decorator, tested against a `Provider` double that fails a
   fixed number of times before succeeding — proving the policy, not
   any specific backend.
3. The first real `Provider` implementation, using this RFC's
   configuration, error-classification, and structured-output contracts.
4. Wire it into `cmd/review`: no silent fallback to `FakeProvider`.
   Without a real credential configured, `review .` fails clearly
   ("no provider configured") rather than quietly producing a fake
   review that looks real — the same discipline `Validator` already
   applies to references, extended to the provider selection itself.
   `FakeProvider` stays reachable only through an explicit,
   unmistakable opt-in (an environment variable naming it directly), so
   the FakeProvider milestone's tests keep exercising it deliberately,
   not by default.

## Open questions

- Multiple named provider profiles (RFC-0002's own open question, "how
  is the active Provider selected") — still not decided; this RFC only
  settles how *one* configured implementation behaves, not how it gets
  chosen among several.
