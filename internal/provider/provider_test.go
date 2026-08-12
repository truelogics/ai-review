package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/truelogics/engineering-review/internal/domain"
)

// countingProvider fails with a fixed ErrorKind for its first
// failCount calls, then succeeds.
type countingProvider struct {
	kind      ErrorKind
	failCount int
	calls     int
}

func (p *countingProvider) Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error) {
	p.calls++
	if p.calls <= p.failCount {
		return domain.Completion{}, &Error{Kind: p.kind, Err: errors.New("simulated failure")}
	}
	return domain.Completion{Text: "ok"}, nil
}

func TestWithRetryRetriesOnceOnTransientFailure(t *testing.T) {
	inner := &countingProvider{kind: ErrKindTimeout, failCount: 1}
	p := WithRetry(inner)

	completion, err := p.Complete(context.Background(), domain.Prompt{})
	if err != nil {
		t.Fatalf("Complete: unexpected error after one retry: %v", err)
	}
	if completion.Text != "ok" {
		t.Fatalf("Complete: got %q, want %q", completion.Text, "ok")
	}
	if inner.calls != 2 {
		t.Fatalf("inner.calls = %d, want 2 (one failure, one retry)", inner.calls)
	}
}

func TestWithRetryDoesNotRetryTwice(t *testing.T) {
	inner := &countingProvider{kind: ErrKindTimeout, failCount: 2}
	p := WithRetry(inner)

	_, err := p.Complete(context.Background(), domain.Prompt{})
	if err == nil {
		t.Fatal("Complete: want an error — RFC-0002/0003 allow exactly one retry, not two")
	}
	if inner.calls != 2 {
		t.Fatalf("inner.calls = %d, want 2 (RFC-0002: no backoff, no indefinite retry)", inner.calls)
	}
}

func TestWithRetryDoesNotRetryNonTransientFailure(t *testing.T) {
	inner := &countingProvider{kind: ErrKindAuth, failCount: 1}
	p := WithRetry(inner)

	_, err := p.Complete(context.Background(), domain.Prompt{})
	if err == nil {
		t.Fatal("Complete: want an error — auth failures are not retryable")
	}
	if inner.calls != 1 {
		t.Fatalf("inner.calls = %d, want 1 (retrying an auth failure identically cannot help)", inner.calls)
	}
}

func TestIsProviderErrorDistinguishesFromOtherErrors(t *testing.T) {
	if IsProviderError(errors.New("some other failure")) {
		t.Error("IsProviderError(plain error) = true, want false")
	}
	if !IsProviderError(&Error{Kind: ErrKindUnknown, Err: errors.New("x")}) {
		t.Error("IsProviderError(*Error) = false, want true")
	}
}
