// Package config loads .eng.yaml — optional, per-repository
// configuration for the Engineering Review Engine. Absent entirely by
// design as a default: a repository with no .eng.yaml behaves exactly
// as it did before this package existed (Sprint 6 Milestone 1).
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/truelogics/engineering-review/internal/domain"
)

// FileName is the config file's name, read from a target repository's
// root — the same repository review . is pointed at, not ai-review's
// own repository.
const FileName = ".eng.yaml"

// Knowledge maps knowledge categories to paths (files or directories,
// relative to the repository root) a consumer wants classified that
// way regardless of AI Memory's own path-segment inference. Consumed by
// AI Memory during indexing (see ai-memory RFC-0005), not by ai-review
// directly — ai-review only parses and validates this section so a
// malformed .eng.yaml is caught at review time, not silently ignored.
type Knowledge struct {
	Architecture []string `yaml:"architecture"`
	ADRs         []string `yaml:"adrs"`
	Rules        []string `yaml:"rules"`
}

// Review holds settings review . itself acts on.
type Review struct {
	// Workspace points at the AI Memory workspace to review against,
	// relative to the repository root (absolute paths are honored too).
	// Empty means the repository is its own workspace — the pre-existing
	// behavior, and still correct for a repository that carries all its
	// own engineering knowledge.
	//
	// Setting this is what makes a review grounded in knowledge that
	// lives in *another* repository. A workspace holding both the target
	// repository and the organization's engineering knowledge base lets
	// retrieval return the rule that governs a change from wherever that
	// rule is actually written down, rather than only from the repository
	// being changed.
	Workspace string `yaml:"workspace"`
	// DefaultBranch overrides ReviewTargetProvider's own auto-detection
	// (origin/HEAD, then main, then master — RFC-0002) when set. Empty
	// means "keep auto-detecting," the pre-existing behavior.
	DefaultBranch string `yaml:"default_branch"`
	// SeverityThreshold, if set, must be one of Severity's three values.
	// Findings less severe than this are omitted from the rendered
	// output (Reviewer's MinSeverity) — a display filter, not a change
	// to exit-code semantics (RFC-0002's exit codes stay severity-
	// agnostic; that's a deliberate, separate decision, unchanged here).
	SeverityThreshold string `yaml:"severity_threshold"`
}

// Config is .eng.yaml's full shape.
type Config struct {
	Knowledge Knowledge `yaml:"knowledge"`
	Review    Review    `yaml:"review"`
}

// Default returns the configuration a repository with no .eng.yaml
// gets: no knowledge overrides, no default-branch override, no severity
// filtering (every finding shown).
func Default() Config {
	return Config{}
}

// Load reads FileName from dir's root. A missing file is not an error —
// it returns Default() — configuration is optional (Sprint 6 Milestone
// 1's own framing: "provide sensible defaults").
func Load(dir string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if os.IsNotExist(err) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("config: read %s: %w", FileName, err)
	}

	cfg := Default()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("config: parse %s: %w", FileName, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", FileName, err)
	}
	return cfg, nil
}

var validSeverities = map[string]domain.Severity{
	"error":   domain.SeverityError,
	"warning": domain.SeverityWarning,
	"info":    domain.SeverityInfo,
}

// Validate reports whether c is well-formed — currently just
// severity_threshold's enum. Knowledge's path lists are accepted as-is;
// checking they actually exist is AI Memory's concern at indexing time,
// not ai-review's at review time (review . doesn't index — RFC-0002).
func (c Config) Validate() error {
	if c.Review.SeverityThreshold != "" {
		if _, ok := validSeverities[c.Review.SeverityThreshold]; !ok {
			return fmt.Errorf("review.severity_threshold: %q is not one of error, warning, info", c.Review.SeverityThreshold)
		}
	}
	return nil
}

// WorkspaceDir resolves which directory holds the AI Memory workspace
// for a review of repoDir. Review.Workspace is interpreted relative to
// repoDir when relative; an unset value means repoDir is its own
// workspace.
func (c Config) WorkspaceDir(repoDir string) string {
	ws := c.Review.Workspace
	if ws == "" {
		return repoDir
	}
	if filepath.IsAbs(ws) {
		return filepath.Clean(ws)
	}
	return filepath.Clean(filepath.Join(repoDir, ws))
}

// MinSeverity returns Review.SeverityThreshold as a domain.Severity, and
// false if it's unset — the caller's signal to apply no filtering at
// all, not "filter at the zero value."
func (c Config) MinSeverity() (domain.Severity, bool) {
	if c.Review.SeverityThreshold == "" {
		return "", false
	}
	return validSeverities[c.Review.SeverityThreshold], true
}
