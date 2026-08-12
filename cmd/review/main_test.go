package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/truelogics/engineering-kernel/pkg/memory"
)

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func initRepo(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })
}

func indexWorkspace(t *testing.T, dir string) {
	t.Helper()
	ctx := context.Background()
	m, err := memory.Open(dir)
	if err != nil {
		t.Fatalf("memory.Open: %v", err)
	}
	repo, err := m.AddRepository(ctx, dir)
	if err != nil {
		t.Fatalf("AddRepository: %v", err)
	}
	if _, err := m.Index(ctx, repo); err != nil {
		t.Fatalf("Index: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// TestReviewEndToEnd exercises the FakeProvider milestone's Definition
// of Done: `review .` against a real git repo and a real, indexed AI
// Memory workspace produces a Markdown report — proving every contract
// in RFC-0001 Section 8 (ReviewTargetProvider -> TaskBuilder -> AI
// Memory -> PromptBuilder -> Provider -> Validator -> Formatter) without
// a real LLM.
func TestReviewEndToEnd(t *testing.T) {
	t.Setenv(fakeProviderOptIn, "1") // RFC-0003: no silent fallback, opt in explicitly
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Demo\n\nOriginal content about authentication.\n")
	initRepo(t, dir)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	// Uncommitted change — review . diffs the working tree against the
	// merge-base, not HEAD (RFC-0002), so this is what gets reviewed.
	writeFile(t, dir, "README.md", "# Demo\n\nUpdated content about authentication and JWT.\n")

	indexWorkspace(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run() exit code = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
	}

	out := stdout.String()
	for _, want := range []string{
		"# Review", "## Summary", "## Findings", "Warning: README.md:1", "README.md (score 0.90)",
		"**Confidence:** High", "## Suggestions", "## Questions",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q; full output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "DOES_NOT_EXIST") {
		t.Errorf("output = %q, want Validator to drop the fake/invalid reference", out)
	}
	if strings.Contains(out, "**Evidence:**") {
		t.Errorf("output = %q, want no Evidence section — FakeProvider reports none (Sprint 6 Milestone 2: only verified evidence is ever shown)", out)
	}
}

// TestReviewNotIndexed exercises RFC-0002's structured exit code 3 and
// its friendly, actionable error message.
func TestReviewNotIndexed(t *testing.T) {
	dir := t.TempDir()
	initRepo(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitNotIndexed {
		t.Fatalf("run() exit code = %d, want %d", code, exitNotIndexed)
	}
	if !strings.Contains(stderr.String(), "eng index .") {
		t.Errorf("stderr = %q, want it to name the fix", stderr.String())
	}
}

// TestReviewNoProviderConfigured exercises RFC-0003's resolved decision:
// no silent fallback to FakeProvider. Without a real credential and
// without the explicit opt-in, review . must fail clearly rather than
// quietly producing a fake review that looks real.
func TestReviewNoProviderConfigured(t *testing.T) {
	t.Setenv(fakeProviderOptIn, "")
	t.Setenv("ANTHROPIC_API_KEY", "")

	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Demo\n\nOriginal content.\n")
	initRepo(t, dir)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")
	writeFile(t, dir, "README.md", "# Demo\n\nUpdated content.\n")

	indexWorkspace(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitSystemError {
		t.Fatalf("run() exit code = %d, want %d (stderr: %s)", code, exitSystemError, stderr.String())
	}
	if !strings.Contains(stderr.String(), "no provider configured") {
		t.Errorf("stderr = %q, want it to say no provider is configured", stderr.String())
	}
}

// TestReviewNothingToReview exercises RFC-0002's empty-diff
// short-circuit: no AI Memory or Provider call, exit 0.
func TestReviewNothingToReview(t *testing.T) {
	t.Setenv(fakeProviderOptIn, "1")
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Demo\n")
	initRepo(t, dir)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	indexWorkspace(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run() exit code = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "nothing to review") {
		t.Errorf("stdout = %q, want 'nothing to review'", stdout.String())
	}
}

// TestReviewInvalidUsage exercises RFC-0002's exit code 2 — v1 supports
// exactly `review .` (RFC-0001 Section 4's smallest-possible-MVP).
func TestReviewInvalidUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--commit", "HEAD~1"}, &stdout, &stderr)
	if code != exitInvalidUsage {
		t.Fatalf("run() exit code = %d, want %d", code, exitInvalidUsage)
	}
}

// TestReviewSeverityThresholdFiltersFindings exercises .eng.yaml's
// review.severity_threshold end to end (Sprint 6 Milestone 1).
// FakeProvider always reports exactly one "warning" Finding
// (internal/provider/fake) — a threshold of "error" must drop it from
// the rendered output.
func TestReviewSeverityThresholdFiltersFindings(t *testing.T) {
	t.Setenv(fakeProviderOptIn, "1")
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Demo\n\nOriginal content about authentication.\n")
	writeFile(t, dir, ".eng.yaml", "review:\n  severity_threshold: error\n")
	initRepo(t, dir)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	writeFile(t, dir, "README.md", "# Demo\n\nUpdated content about authentication and JWT.\n")

	indexWorkspace(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run() exit code = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
	}

	out := stdout.String()
	if strings.Contains(out, "Warning: README.md:1") {
		t.Errorf("output = %q, want the warning Finding dropped by severity_threshold: error", out)
	}
	if !strings.Contains(out, "## Summary") {
		t.Errorf("output missing \"## Summary\"; full output:\n%s", out)
	}
}

// TestReviewDefaultBranchOverride exercises .eng.yaml's
// review.default_branch end to end (Sprint 6 Milestone 1): a repo whose
// trunk is neither origin/HEAD, main, nor master would otherwise fail
// auto-detection entirely.
func TestReviewDefaultBranchOverride(t *testing.T) {
	t.Setenv(fakeProviderOptIn, "1")
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Demo\n\nOriginal content about authentication.\n")
	writeFile(t, dir, ".eng.yaml", "review:\n  default_branch: trunk\n")

	runGit(t, dir, "init", "-q", "-b", "trunk")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	writeFile(t, dir, "README.md", "# Demo\n\nUpdated content about authentication and JWT.\n")

	indexWorkspace(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run() exit code = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "## Findings") {
		t.Errorf("output missing \"## Findings\"; want review.default_branch: trunk to let auto-detection-free diffing succeed. Full output:\n%s", stdout.String())
	}
}

// TestReviewInvalidConfigFailsSystemError exercises Load's validation —
// an unrecognized severity_threshold must fail review . clearly rather
// than silently ignoring the malformed .eng.yaml.
func TestReviewInvalidConfigFailsSystemError(t *testing.T) {
	t.Setenv(fakeProviderOptIn, "1")
	dir := t.TempDir()
	writeFile(t, dir, "README.md", "# Demo\n")
	writeFile(t, dir, ".eng.yaml", "review:\n  severity_threshold: catastrophic\n")
	initRepo(t, dir)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	indexWorkspace(t, dir)
	chdir(t, dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"."}, &stdout, &stderr)
	if code != exitSystemError {
		t.Fatalf("run() exit code = %d, want %d (stderr: %s)", code, exitSystemError, stderr.String())
	}
}
