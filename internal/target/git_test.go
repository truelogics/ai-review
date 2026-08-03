package target

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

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

// TestDefaultBranchOverrideSkipsAutoDetection sets up a repo whose actual
// trunk is "trunk" (neither origin/HEAD, main, nor master exist) so
// auto-detection would fail, then proves GitProvider.DefaultBranch —
// .eng.yaml's review.default_branch (Sprint 6 Milestone 1) — is trusted
// directly instead.
func TestDefaultBranchOverrideSkipsAutoDetection(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "trunk")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	writeFile(t, dir, "README.md", "# Demo\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	p := &GitProvider{Dir: dir, DefaultBranch: "trunk"}
	got, err := p.defaultBranch(context.Background())
	if err != nil {
		t.Fatalf("defaultBranch() error = %v, want nil", err)
	}
	if got != "trunk" {
		t.Errorf("defaultBranch() = %q, want %q", got, "trunk")
	}
}

// TestDefaultBranchAutoDetectsWhenUnset proves the pre-existing
// auto-detection behavior (main, then master) is unchanged when
// DefaultBranch is left at its zero value.
func TestDefaultBranchAutoDetectsWhenUnset(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	writeFile(t, dir, "README.md", "# Demo\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "initial")

	p := &GitProvider{Dir: dir}
	got, err := p.defaultBranch(context.Background())
	if err != nil {
		t.Fatalf("defaultBranch() error = %v, want nil", err)
	}
	if got != "main" {
		t.Errorf("defaultBranch() = %q, want %q", got, "main")
	}
}
