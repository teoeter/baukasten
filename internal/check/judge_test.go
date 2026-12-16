package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/contract"
)

type fakeJudge struct {
	verdict JudgeVerdict
	err     error
	got     JudgeRequest
}

func (f *fakeJudge) Evaluate(_ context.Context, req JudgeRequest) (JudgeVerdict, error) {
	f.got = req
	return f.verdict, f.err
}

// judgeRequestFor builds a package with a rubric and a workspace with one artifact.
func judgeRequestFor(t *testing.T, threshold float64) Request {
	t.Helper()
	pkgDir, ws := t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(pkgDir, "checks/wording/rubric.md"), "# Rubric\nBe clear.\n")
	mustWrite(t, filepath.Join(ws, "specs/a.md"), "# A\nThe customer pays.\n")
	return Request{
		Workspace: ws,
		Loop:      "outer",
		Step:      "review",
		Artifacts: []string{"specs/a.md"},
		Spec: Spec{
			Package:    "demo",
			PackageDir: pkgDir,
			ID:         "wording",
			Check: contract.Component{
				Type:  contract.TypeJudge,
				Judge: &contract.Judge{Rubric: "checks/wording/rubric.md", Threshold: &threshold, Model: "haiku"},
			},
		},
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestJudgePassesWhenTheScoreReachesTheThreshold(t *testing.T) {
	judge := &fakeJudge{verdict: JudgeVerdict{Score: 0.8}}

	out := JudgeRunner{Judge: judge}.Run(context.Background(), judgeRequestFor(t, 0.8))

	if out.Err != nil || !out.Passed {
		t.Fatalf("outcome = %+v, want passed", out)
	}
	if out.Score == nil || *out.Score != 0.8 {
		t.Errorf("Score = %v, want 0.8", out.Score)
	}
}

func TestJudgeFailsBelowTheThresholdAndKeepsFindings(t *testing.T) {
	judge := &fakeJudge{verdict: JudgeVerdict{
		Score:    0.79,
		Findings: []JudgeFinding{{Artifact: "specs/a.md", Criterion: "No implementation terms", Message: "Mentions an API."}},
	}}

	out := JudgeRunner{Judge: judge}.Run(context.Background(), judgeRequestFor(t, 0.8))

	if out.Err != nil || out.Passed {
		t.Fatalf("outcome = %+v, want failed without error", out)
	}
	want := Finding{Artifact: "specs/a.md", Criterion: "No implementation terms", Message: "Mentions an API."}
	if len(out.Findings) != 1 || out.Findings[0] != want {
		t.Errorf("findings = %+v, want [%+v]", out.Findings, want)
	}
}

func TestJudgeReceivesTheRubricTheArtifactsAndTheModel(t *testing.T) {
	judge := &fakeJudge{verdict: JudgeVerdict{Score: 1}}

	JudgeRunner{Judge: judge}.Run(context.Background(), judgeRequestFor(t, 0.8))

	if !strings.Contains(judge.got.Rubric, "Be clear.") {
		t.Errorf("rubric = %q", judge.got.Rubric)
	}
	if judge.got.Model != "haiku" {
		t.Errorf("model = %q, want haiku", judge.got.Model)
	}
	if len(judge.got.Artifacts) != 1 || judge.got.Artifacts[0].Path != "specs/a.md" || !strings.Contains(judge.got.Artifacts[0].Content, "The customer pays.") {
		t.Errorf("artifacts = %+v", judge.got.Artifacts)
	}
}

func TestJudgeFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		judge   *fakeJudge
		mutate  func(req *Request)
		wantErr string
	}{
		{"backend error", &fakeJudge{err: errors.New("model unavailable")}, nil, "model unavailable"},
		{"score above one", &fakeJudge{verdict: JudgeVerdict{Score: 1.5}}, nil, "between 0 and 1"},
		{"score below zero", &fakeJudge{verdict: JudgeVerdict{Score: -0.1}}, nil, "between 0 and 1"},
		{"artifact unreadable", &fakeJudge{verdict: JudgeVerdict{Score: 1}}, func(req *Request) { req.Artifacts = []string{"specs/gone.md"} }, "gone.md"},
		{"rubric unreadable", &fakeJudge{verdict: JudgeVerdict{Score: 1}}, func(req *Request) { req.Spec.Check.Judge.Rubric = "nope.md" }, "nope.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := judgeRequestFor(t, 0.8)
			if tc.mutate != nil {
				tc.mutate(&req)
			}

			out := JudgeRunner{Judge: tc.judge}.Run(context.Background(), req)

			if out.Err == nil || !strings.Contains(out.Err.Error(), tc.wantErr) {
				t.Errorf("Err = %v, want one containing %q", out.Err, tc.wantErr)
			}
			if out.Passed {
				t.Error("Passed = true without a usable verdict")
			}
		})
	}
}
