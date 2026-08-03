// Command review is the CLI frontend for the Engineering Review Engine
// — v1 supports exactly one invocation, `review .` (RFC-0001 Section
// 4's smallest-possible-MVP framing). This is the FakeProvider
// milestone (RFC-0002 Rollout step 0): the Provider here is
// deterministic, not a real LLM, proving the pipeline's contracts
// before any real-provider variability enters the picture.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/truelogics/ai-memory/pkg/memory"
	"github.com/truelogics/ai-review/internal/domain"
	"github.com/truelogics/ai-review/internal/formatter/markdown"
	"github.com/truelogics/ai-review/internal/promptbuilder"
	"github.com/truelogics/ai-review/internal/provider/fake"
	"github.com/truelogics/ai-review/internal/reviewer"
	"github.com/truelogics/ai-review/internal/target"
	"github.com/truelogics/ai-review/internal/taskbuilder"
	"github.com/truelogics/ai-review/internal/validator"
)

// Exit codes (RFC-0002, "Command behavior: structured exit codes").
const (
	exitOK              = 0
	exitSystemError     = 1
	exitInvalidUsage    = 2
	exitNotIndexed      = 3
	exitProviderFailure = 4
)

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
	if _, err := os.Stat(filepath.Join(dir, ".eng", "memory.db")); os.IsNotExist(err) {
		fmt.Fprintln(stderr, "Repository is not indexed.")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Run:")
		fmt.Fprintln(stderr, "    eng index .")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Then retry.")
		return exitNotIndexed
	}

	m, err := memory.Open(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitSystemError
	}
	defer m.Close()

	rv := &reviewer.Reviewer{
		TargetProvider: target.New(dir),
		TaskBuilder:    taskbuilder.New(),
		Memory:         m,
		PromptBuilder:  promptbuilder.New(),
		Provider:       fake.New(),
		Validator:      validator.New(),
		Formatter:      markdown.New(),
	}

	session, err := rv.Review(context.Background(), domain.WorkingTreeTarget{})
	if errors.Is(err, reviewer.ErrNothingToReview) {
		fmt.Fprintln(stdout, "nothing to review")
		return exitOK
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitSystemError
	}

	stdout.Write(session.Output)
	return exitOK
}
