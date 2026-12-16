package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spec-as-code/internal/specdoc"
)

func workspace(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func request(t *testing.T, ws string, artifacts ...string) *bytes.Buffer {
	t.Helper()
	raw, err := json.Marshal(Request{Check: "c", Package: "p", Loop: "inner", Step: "verify", Workspace: ws, Artifacts: artifacts})
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewBuffer(raw)
}

func TestRunPassesWhenTheCheckFindsNothing(t *testing.T) {
	ws := workspace(t, map[string]string{"specs/a.md": "# A\n"})
	var out bytes.Buffer

	err := Run(request(t, ws, "specs/a.md"), &out, func(docs []*specdoc.Doc) []Finding { return nil })

	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != `{"pass":true,"findings":[]}` {
		t.Errorf("output = %s", got)
	}
}

func TestRunHandsTheCheckParsedArtifactsWithWorkspaceRelativePaths(t *testing.T) {
	ws := workspace(t, map[string]string{"specs/a.md": "---\nid: UC-001\n---\n# A\n"})
	var seen []*specdoc.Doc

	err := Run(request(t, ws, "specs/a.md"), &bytes.Buffer{}, func(docs []*specdoc.Doc) []Finding {
		seen = docs
		return nil
	})

	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(seen) != 1 || seen[0].Path != "specs/a.md" || seen[0].Meta["id"] != "UC-001" {
		t.Errorf("docs = %+v", seen)
	}
}

func TestRunFailsAndSortsFindingsByArtifactThenLine(t *testing.T) {
	ws := workspace(t, map[string]string{"a.md": "x\n", "b.md": "x\n"})
	var out bytes.Buffer

	err := Run(request(t, ws, "a.md", "b.md"), &out, func(docs []*specdoc.Doc) []Finding {
		return []Finding{
			{Artifact: "b.md", Line: 1, Rule: "r", Message: "third"},
			{Artifact: "a.md", Line: 9, Rule: "r", Message: "second"},
			{Artifact: "a.md", Line: 2, Rule: "r", Message: "first"},
		}
	})

	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	var verdict Verdict
	if err := json.Unmarshal(out.Bytes(), &verdict); err != nil {
		t.Fatalf("output is not a verdict: %v", err)
	}
	if verdict.Pass {
		t.Error("Pass = true, want false")
	}
	var order []string
	for _, f := range verdict.Findings {
		order = append(order, f.Message)
	}
	if strings.Join(order, ",") != "first,second,third" {
		t.Errorf("finding order = %v", order)
	}
}

func TestRunRejectsARequestThatIsNotJSON(t *testing.T) {
	err := Run(strings.NewReader("not json"), &bytes.Buffer{}, func([]*specdoc.Doc) []Finding { return nil })

	if err == nil {
		t.Error("Run returned nil for an invalid request")
	}
}

func TestRunReportsAnArtifactItCannotRead(t *testing.T) {
	ws := workspace(t, nil)

	err := Run(request(t, ws, "missing.md"), &bytes.Buffer{}, func([]*specdoc.Doc) []Finding { return nil })

	if err == nil || !strings.Contains(err.Error(), "missing.md") {
		t.Errorf("error = %v, want one naming missing.md", err)
	}
}
