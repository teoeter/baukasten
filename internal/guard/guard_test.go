package guard

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, ws, name, content string) {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func take(t *testing.T, ws string) Snapshot {
	t.Helper()
	snap, err := Take(ws, []string{"apm_modules/", "factory.yaml", ".factory/"})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestDiffReportsChangedAddedAndRemovedProtectedFiles(t *testing.T) {
	ws := t.TempDir()
	write(t, ws, "apm_modules/pkg/contract.yaml", "a")
	write(t, ws, "apm_modules/pkg/checks/main.go", "b")
	write(t, ws, "factory.yaml", "c")
	before := take(t, ws)

	write(t, ws, "apm_modules/pkg/contract.yaml", "changed")
	write(t, ws, "apm_modules/pkg/new.txt", "added")
	if err := os.Remove(filepath.Join(ws, "apm_modules/pkg/checks/main.go")); err != nil {
		t.Fatal(err)
	}

	got := Diff(before, take(t, ws))
	want := []string{"apm_modules/pkg/checks/main.go", "apm_modules/pkg/contract.yaml", "apm_modules/pkg/new.txt"}
	if !slices.Equal(got, want) {
		t.Errorf("Diff = %v, want %v", got, want)
	}
}

func TestFilesOutsideTheProtectedPathsAreIgnored(t *testing.T) {
	ws := t.TempDir()
	write(t, ws, "factory.yaml", "c")
	before := take(t, ws)

	write(t, ws, "specs/a.md", "the agent's work")
	write(t, ws, "factory.yaml.bak", "not protected")

	if got := Diff(before, take(t, ws)); len(got) != 0 {
		t.Errorf("Diff = %v, want none", got)
	}
}

func TestAProtectedPathCreatedLaterIsAChange(t *testing.T) {
	ws := t.TempDir()
	before := take(t, ws)

	write(t, ws, ".factory/approvals/outer/release/p.c.json", "{}")

	got := Diff(before, take(t, ws))
	if !slices.Equal(got, []string{".factory/approvals/outer/release/p.c.json"}) {
		t.Errorf("Diff = %v, want the new approval file", got)
	}
}

func TestASymlinkIsRecordedByItsTargetAndNotFollowed(t *testing.T) {
	ws := t.TempDir()
	write(t, ws, "outside.txt", "one")
	if err := os.MkdirAll(filepath.Join(ws, "apm_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(ws, "outside.txt"), filepath.Join(ws, "apm_modules/link")); err != nil {
		t.Skip("symlinks not available:", err)
	}
	before := take(t, ws)

	write(t, ws, "outside.txt", "two")
	if got := Diff(before, take(t, ws)); len(got) != 0 {
		t.Errorf("Diff = %v after the link's target changed content, want none", got)
	}

	if err := os.Remove(filepath.Join(ws, "apm_modules/link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(ws, "elsewhere"), filepath.Join(ws, "apm_modules/link")); err != nil {
		t.Fatal(err)
	}
	if got := Diff(before, take(t, ws)); !slices.Equal(got, []string{"apm_modules/link"}) {
		t.Errorf("Diff = %v after the link was repointed, want the link", got)
	}
}
