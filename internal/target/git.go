// Package target implements engine.ReviewTargetProvider — git-backed in
// v1, resolving exactly domain.WorkingTreeTarget (RFC-0002). A host-API-
// backed provider (GitHub, for PullRequestTarget) is future work; the
// engine never depends on this package directly, only on
// engine.ReviewTargetProvider.
package target

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/truelogics/engineering-review/internal/domain"
)

// GitProvider resolves domain.ReviewTarget values against one working
// directory's git repository.
type GitProvider struct {
	Dir string
	// DefaultBranch overrides auto-detection (origin/HEAD, then main,
	// then master) when set — .eng.yaml's review.default_branch
	// (Sprint 6 Milestone 1). Empty keeps the pre-existing behavior.
	DefaultBranch string
}

// New returns a GitProvider rooted at dir.
func New(dir string) *GitProvider {
	return &GitProvider{Dir: dir}
}

// Resolve implements engine.ReviewTargetProvider.
func (p *GitProvider) Resolve(ctx context.Context, t domain.ReviewTarget) (domain.Diff, error) {
	switch t.(type) {
	case domain.WorkingTreeTarget:
		return p.resolveWorkingTree(ctx)
	default:
		return domain.Diff{}, fmt.Errorf("target: %T is not resolvable by GitProvider in v1", t)
	}
}

// resolveWorkingTree diffs the working tree (including uncommitted
// changes) against the merge-base of HEAD and the repository's default
// branch — not HEAD itself (RFC-0002).
func (p *GitProvider) resolveWorkingTree(ctx context.Context) (domain.Diff, error) {
	defaultBranch, err := p.defaultBranch(ctx)
	if err != nil {
		return domain.Diff{}, fmt.Errorf("target: determine default branch: %w", err)
	}

	base, err := p.run(ctx, "merge-base", defaultBranch, "HEAD")
	if err != nil {
		return domain.Diff{}, fmt.Errorf("target: merge-base %s HEAD: %w", defaultBranch, err)
	}
	base = strings.TrimSpace(base)

	nameStatus, err := p.run(ctx, "diff", "--name-status", base)
	if err != nil {
		return domain.Diff{}, fmt.Errorf("target: diff --name-status: %w", err)
	}
	files := parseNameStatus(nameStatus)

	patch, err := p.run(ctx, "diff", base)
	if err != nil {
		return domain.Diff{}, fmt.Errorf("target: diff: %w", err)
	}

	return domain.Diff{Files: files, Patch: patch}, nil
}

// defaultBranch returns DefaultBranch if configured (.eng.yaml's
// review.default_branch — Sprint 6 Milestone 1), skipping auto-detection
// entirely: an explicit configuration is trusted, not merely consulted
// as a first guess. Otherwise detects via the origin remote's HEAD,
// falling back to main then master — RFC-0002.
func (p *GitProvider) defaultBranch(ctx context.Context) (string, error) {
	if p.DefaultBranch != "" {
		return p.DefaultBranch, nil
	}
	if ref, err := p.run(ctx, "symbolic-ref", "refs/remotes/origin/HEAD"); err == nil {
		ref = strings.TrimSpace(ref)
		if idx := strings.LastIndex(ref, "/"); idx >= 0 {
			return ref[idx+1:], nil
		}
	}
	for _, candidate := range []string{"main", "master"} {
		if _, err := p.run(ctx, "rev-parse", "--verify", candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no origin/HEAD, main, or master found")
}

func (p *GitProvider) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.Dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

var statusLabels = map[byte]string{
	'A': "added",
	'M': "modified",
	'D': "deleted",
	'R': "modified", // renames treated as modified in v1 — no separate rename handling
	'C': "modified",
}

func parseNameStatus(output string) []domain.FileChange {
	var changes []domain.FileChange
	for _, line := range strings.Split(strings.TrimRight(output, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		status, ok := statusLabels[fields[0][0]]
		if !ok {
			status = "modified"
		}
		// Renames (R100\told\tnew) carry the new path last.
		path := fields[len(fields)-1]
		changes = append(changes, domain.FileChange{Path: path, Status: status})
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes
}
