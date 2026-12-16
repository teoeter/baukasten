// Package fixture builds small workspaces for the tests of the checks.
package fixture

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go-tdd/internal/protocol"
)

// Request writes files into a new workspace and returns a request whose
// artifacts are those files, sorted as the factory sends them.
func Request(t *testing.T, files map[string]string) protocol.Request {
	t.Helper()
	ws := t.TempDir()
	for name, content := range files {
		path := filepath.Join(ws, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return protocol.Request{Workspace: ws, Artifacts: slices.Sorted(maps.Keys(files))}
}

// Rules lists the rule of every finding, in order.
func Rules(findings []protocol.Finding) []string {
	rules := []string{}
	for _, f := range findings {
		rules = append(rules, f.Rule)
	}
	return rules
}
