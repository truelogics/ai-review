package domain

// FileChange is one file touched by a Diff.
type FileChange struct {
	Path   string
	Status string // "added" | "modified" | "deleted"
}

// Diff is what a ReviewTargetProvider resolves a ReviewTarget into — not
// part of RFC-0001's Data Model (Section 9 deliberately left it and
// Prompt/Completion as supporting types, not public contracts).
type Diff struct {
	Files []FileChange
	Patch string // full unified diff text (git diff output)
}

// Paths returns just the changed file paths, in Files order.
func (d Diff) Paths() []string {
	paths := make([]string, len(d.Files))
	for i, f := range d.Files {
		paths[i] = f.Path
	}
	return paths
}
