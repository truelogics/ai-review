// Package provider holds shared Provider machinery (RFC-0003): error
// classification and the retry decorator every implementation composes
// with, instead of reimplementing per backend. The Provider interface
// itself lives in internal/engine, unchanged (RFC-0001, frozen);
// implementations live in sibling packages (internal/provider/fake,
// internal/provider/claude).
package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/truelogics/engineering-review/internal/domain"
	"github.com/truelogics/engineering-review/internal/engine"
)

// ErrorKind classifies why a Provider implementation's call failed —
// RFC-0003's error model. A fixed, small set: enough for cmd/review to
// pick an exit code and for the retry decorator to decide whether
// retrying could possibly help.
type ErrorKind string

const (
	// ErrKindTimeout: the call did not complete before ctx's deadline,
	// or the backend itself reported a timeout. Transient — retryable.
	ErrKindTimeout ErrorKind = "timeout"
	// ErrKindRateLimit: the backend rejected the call as over quota.
	// Transient — retryable, though without backoff (RFC-0002/0003).
	ErrKindRateLimit ErrorKind = "rate_limit"
	// ErrKindAuth: the credential was missing, malformed, or rejected.
	// Not retryable — retrying identically cannot succeed.
	ErrKindAuth ErrorKind = "auth"
	// ErrKindInvalidResponse: the backend responded, but not with
	// something Validator can parse. Not retryable in v1 (RFC-0002: no
	// prompt-repair loop).
	ErrKindInvalidResponse ErrorKind = "invalid_response"
	// ErrKindUnknown: none of the above — an implementation's fallback
	// when a failure doesn't map cleanly to a known kind.
	ErrKindUnknown ErrorKind = "unknown"
)

// retryable reports whether ErrorKind is worth one retry (RFC-0003).
func (k ErrorKind) retryable() bool {
	return k == ErrKindTimeout || k == ErrKindRateLimit
}

// Error is a Provider implementation's classified failure.
type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("provider: %s: %v", e.Kind, e.Err)
}

func (e *Error) Unwrap() error {
	return e.Err
}

// KindOf reports err's ErrorKind, or ErrKindUnknown if err was not
// produced by a Provider implementation via this package's Error type.
// Note ErrKindUnknown is ambiguous with "not a Provider error at all" —
// callers that need to distinguish the two (cmd/review's exit-code
// classification) should use IsProviderError instead.
func KindOf(err error) ErrorKind {
	var perr *Error
	if errors.As(err, &perr) {
		return perr.Kind
	}
	return ErrKindUnknown
}

// IsProviderError reports whether err (or something it wraps) is a
// *Error — i.e. whether a Provider implementation produced it, as
// opposed to a failure elsewhere in the pipeline (AI Memory, Validator,
// ...). RFC-0003: this is what lets cmd/review pick exit code 4
// (provider failure) instead of 1 (system error).
func IsProviderError(err error) bool {
	var perr *Error
	return errors.As(err, &perr)
}

// retrying wraps a Provider with RFC-0002/0003's retry policy: exactly
// one retry, only for a retryable ErrorKind, no backoff.
type retrying struct {
	next engine.Provider
}

// WithRetry wraps p with the engine's one shared retry policy —
// composed once at construction (cmd/review), not duplicated inside
// every Provider implementation.
func WithRetry(p engine.Provider) engine.Provider {
	return &retrying{next: p}
}

func (r *retrying) Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error) {
	completion, err := r.next.Complete(ctx, prompt)
	if err == nil {
		return completion, nil
	}
	if !KindOf(err).retryable() {
		return completion, err
	}
	if ctx.Err() != nil {
		return completion, err
	}
	return r.next.Complete(ctx, prompt)
}
