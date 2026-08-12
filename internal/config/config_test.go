package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/truelogics/engineering-review/internal/domain"
)

func TestLoadMissingFileReturnsDefault(t *testing.T) {
	dir := t.TempDir()

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
	if cfg.Review.DefaultBranch != "" || cfg.Review.SeverityThreshold != "" {
		t.Errorf("Load() = %+v, want Default()", cfg)
	}
	if len(cfg.Knowledge.Architecture) != 0 || len(cfg.Knowledge.ADRs) != 0 || len(cfg.Knowledge.Rules) != 0 {
		t.Errorf("Load() Knowledge = %+v, want empty", cfg.Knowledge)
	}
}

func TestLoadParsesKnowledgeAndReview(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, `
knowledge:
  architecture:
    - docs/ARCHITECTURE.md
  adrs:
    - docs/adrs
  rules:
    - engineering/KERNEL_POLICY.md
review:
  default_branch: main
  severity_threshold: warning
`)

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if want := []string{"docs/ARCHITECTURE.md"}; !equalStrings(cfg.Knowledge.Architecture, want) {
		t.Errorf("Knowledge.Architecture = %v, want %v", cfg.Knowledge.Architecture, want)
	}
	if want := []string{"docs/adrs"}; !equalStrings(cfg.Knowledge.ADRs, want) {
		t.Errorf("Knowledge.ADRs = %v, want %v", cfg.Knowledge.ADRs, want)
	}
	if want := []string{"engineering/KERNEL_POLICY.md"}; !equalStrings(cfg.Knowledge.Rules, want) {
		t.Errorf("Knowledge.Rules = %v, want %v", cfg.Knowledge.Rules, want)
	}
	if cfg.Review.DefaultBranch != "main" {
		t.Errorf("Review.DefaultBranch = %q, want %q", cfg.Review.DefaultBranch, "main")
	}
	if cfg.Review.SeverityThreshold != "warning" {
		t.Errorf("Review.SeverityThreshold = %q, want %q", cfg.Review.SeverityThreshold, "warning")
	}
}

func TestLoadRejectsInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "knowledge: [this is not a mapping\n")

	if _, err := Load(dir); err == nil {
		t.Fatal("Load() error = nil, want a parse error")
	}
}

func TestLoadRejectsInvalidSeverityThreshold(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, "review:\n  severity_threshold: catastrophic\n")

	if _, err := Load(dir); err == nil {
		t.Fatal("Load() error = nil, want a validation error for an unknown severity_threshold")
	}
}

func TestMinSeverityUnsetReturnsFalse(t *testing.T) {
	cfg := Default()
	if _, ok := cfg.MinSeverity(); ok {
		t.Error("MinSeverity() ok = true for unset threshold, want false")
	}
}

func TestMinSeverityResolvesSeverity(t *testing.T) {
	cfg := Config{Review: Review{SeverityThreshold: "error"}}
	got, ok := cfg.MinSeverity()
	if !ok {
		t.Fatal("MinSeverity() ok = false, want true")
	}
	if got != domain.SeverityError {
		t.Errorf("MinSeverity() = %q, want %q", got, domain.SeverityError)
	}
}

func writeConfig(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestWorkspaceDirDefaultsToRepository pins the pre-existing behavior: a
// repository with no review.workspace is its own workspace.
func TestWorkspaceDirDefaultsToRepository(t *testing.T) {
	if got := Default().WorkspaceDir("/repos/app"); got != "/repos/app" {
		t.Errorf("WorkspaceDir = %q, want the repository itself", got)
	}
}

func TestWorkspaceDirResolvesRelativeToRepository(t *testing.T) {
	cfg := Config{Review: Review{Workspace: "../workspace"}}
	if got := cfg.WorkspaceDir("/repos/app"); got != "/repos/workspace" {
		t.Errorf("WorkspaceDir = %q, want /repos/workspace", got)
	}
}

func TestWorkspaceDirHonorsAbsolutePath(t *testing.T) {
	cfg := Config{Review: Review{Workspace: "/srv/eng-workspace"}}
	if got := cfg.WorkspaceDir("/repos/app"); got != "/srv/eng-workspace" {
		t.Errorf("WorkspaceDir = %q, want the absolute path unchanged", got)
	}
}

func TestLoadReadsWorkspace(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("review:\n  workspace: ../ws\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Review.Workspace != "../ws" {
		t.Errorf("Review.Workspace = %q, want ../ws", cfg.Review.Workspace)
	}
}
