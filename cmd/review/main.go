// Command review is the CLI frontend for the Engineering Review Engine
// — v1 supports exactly one invocation, `review .` (RFC-0001 Section
// 4's smallest-possible-MVP framing).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/truelogics/engineering-kernel/pkg/memory"
	"github.com/truelogics/engineering-review/internal/config"
	"github.com/truelogics/engineering-review/internal/domain"
	"github.com/truelogics/engineering-review/internal/engine"
	"github.com/truelogics/engineering-review/internal/formatter/markdown"
	"github.com/truelogics/engineering-review/internal/promptbuilder"
	"github.com/truelogics/engineering-review/internal/provider"
	"github.com/truelogics/engineering-review/internal/provider/claude"
	"github.com/truelogics/engineering-review/internal/provider/fake"
	"github.com/truelogics/engineering-review/internal/reviewer"
	"github.com/truelogics/engineering-review/internal/target"
	"github.com/truelogics/engineering-review/internal/taskbuilder"
	"github.com/truelogics/engineering-review/internal/validator"
)

// Exit codes (RFC-0002, "Command behavior: structured exit codes").
const (
	exitOK              = 0
	exitSystemError     = 1
	exitInvalidUsage    = 2
	exitNotIndexed      = 3
	exitProviderFailure = 4
)

// fakeProviderOptIn is the explicit, unmistakable way to select
// FakeProvider (RFC-0003) — never a silent fallback when no real
// credential is configured.
const fakeProviderOptIn = "REVIEW_FAKE_PROVIDER"

// providerTimeout bounds the one network call in the pipeline
// (RFC-0002/0003: a Provider implementation imposes no default timeout
// of its own — the caller sets one).
const providerTimeout = 2 * time.Minute

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "." {
		fmt.Fprintln(stderr, "usage: review .")
		return exitInvalidUsage
	}

	dir, err := filepath.Abs(args[0])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitSystemError
	}

	// RFC-0002: review . assumes the workspace is already indexed; it
	// never calls Index/Sync itself. pkg/memory.Open would happily
	// create an empty workspace here, so the not-indexed check has to
	// happen first, against the .eng/memory.db path GO_SDK.md documents
	// (not a pkg/memory API — pkg/memory has no way to answer "has
	// anything been indexed yet" today; a candidate future RFC-0004
	// amendment, not solved here).
	cfg, err := config.Load(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitSystemError
	}

	// The workspace, not the repository, is the indexing boundary — a
	// review of this repository may be grounded in engineering knowledge
	// registered from another one (.eng.yaml's review.workspace). Absent
	// that setting the repository is its own workspace, unchanged.
	workspaceDir := cfg.WorkspaceDir(dir)

	if _, err := os.Stat(filepath.Join(workspaceDir, ".eng", "memory.db")); os.IsNotExist(err) {
		fmt.Fprintf(stderr, "Workspace at %s is not indexed.\n", workspaceDir)
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Run:")
		fmt.Fprintln(stderr, "    eng index .")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Then retry.")
		return exitNotIndexed
	}

	p, err := selectProvider()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitSystemError
	}

	m, err := memory.Open(workspaceDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitSystemError
	}
	defer m.Close()

	tp := target.New(dir)
	tp.DefaultBranch = cfg.Review.DefaultBranch

	rv := &reviewer.Reviewer{
		TargetProvider: tp,
		TaskBuilder:    taskbuilder.New(),
		Memory:         m,
		PromptBuilder:  promptbuilder.New(),
		Provider:       p,
		Validator:      validator.New(),
		Formatter:      markdown.New(),
	}
	if min, ok := cfg.MinSeverity(); ok {
		rv.MinSeverity = min
	}

	ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
	defer cancel()

	session, err := rv.Review(ctx, domain.WorkingTreeTarget{})
	if errors.Is(err, reviewer.ErrNothingToReview) {
		fmt.Fprintln(stdout, "nothing to review")
		return exitOK
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		if provider.IsProviderError(err) {
			return exitProviderFailure
		}
		return exitSystemError
	}

	stdout.Write(session.Output)
	return exitOK
}

// selectProvider implements RFC-0003's resolved decision: no silent
// fallback to FakeProvider. Either REVIEW_FAKE_PROVIDER explicitly opts
// into it, or a real credential is required — review . fails clearly
// rather than quietly producing a fake review that looks real.
func selectProvider() (engine.Provider, error) {
	if os.Getenv(fakeProviderOptIn) != "" {
		return fake.New(), nil
	}

	p, err := claude.New(claude.Config{})
	if err != nil {
		return nil, fmt.Errorf("no provider configured: %w (or set %s=1 for the deterministic fake provider)", err, fakeProviderOptIn)
	}
	return provider.WithRetry(p), nil
}
