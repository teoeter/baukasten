package check

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/contract"
)

func validatorSpec(t *testing.T, timeoutSeconds int, exec ...string) Spec {
	t.Helper()
	return Spec{
		Package:    "demo",
		PackageDir: t.TempDir(),
		ID:         "format",
		Check: contract.Component{
			Type:      contract.TypeValidator,
			Artifacts: []string{"specs/*.md"},
			Run:       &contract.Run{Exec: exec, TimeoutSeconds: timeoutSeconds},
		},
	}
}

func validatorRequestFor(s Spec) Request {
	return Request{Workspace: "/ws", Loop: "inner", Step: "verify", Spec: s, Artifacts: []string{"specs/a.md"}}
}

func sh(script string) []string { return []string{"sh", "-c", script} }

func TestValidatorPasses(t *testing.T) {
	s := validatorSpec(t, 5, sh(`cat >/dev/null; echo '{"pass":true,"findings":[]}'`)...)

	out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))

	if out.Err != nil || !out.Passed {
		t.Errorf("outcome = %+v, want passed without error", out)
	}
}

func TestValidatorReturnsItsFindings(t *testing.T) {
	s := validatorSpec(t, 5, sh(`cat >/dev/null; echo '{"pass":false,"findings":[{"artifact":"specs/a.md","line":3,"rule":"missing-section","message":"Section missing."}]}'`)...)

	out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))

	if out.Err != nil || out.Passed {
		t.Fatalf("outcome = %+v, want failed without error", out)
	}
	want := Finding{Artifact: "specs/a.md", Line: 3, Rule: "missing-section", Message: "Section missing."}
	if len(out.Findings) != 1 || out.Findings[0] != want {
		t.Errorf("findings = %+v, want [%+v]", out.Findings, want)
	}
}

func TestValidatorGetsTheRequestOnStdinAndRunsInThePackageDirectory(t *testing.T) {
	// The script writes stdin to a relative path, so the file lands in the working directory.
	s := validatorSpec(t, 5, sh(`cat > request.json; echo '{"pass":true,"findings":[]}'`)...)

	out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))
	if out.Err != nil {
		t.Fatalf("Run: %v", out.Err)
	}

	raw, err := os.ReadFile(filepath.Join(s.PackageDir, "request.json"))
	if err != nil {
		t.Fatalf("validator did not run in the package directory: %v", err)
	}
	var got struct {
		Check, Package, Loop, Step, Workspace string
		Artifacts                             []string
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("request is not JSON: %v", err)
	}
	if got.Check != "format" || got.Package != "demo" || got.Loop != "inner" || got.Step != "verify" || got.Workspace != "/ws" {
		t.Errorf("request = %+v", got)
	}
	if len(got.Artifacts) != 1 || got.Artifacts[0] != "specs/a.md" {
		t.Errorf("artifacts = %v", got.Artifacts)
	}
}

func TestValidatorFailsClosed(t *testing.T) {
	cases := []struct {
		name    string
		timeout int
		exec    []string
		wantErr string
	}{
		{"non-zero exit", 5, sh(`cat >/dev/null; echo boom >&2; exit 3`), "boom"},
		{"output is not JSON", 5, sh(`cat >/dev/null; echo not-json`), "invalid verdict"},
		{"verdict without pass", 5, sh(`cat >/dev/null; echo '{}'`), "invalid verdict"},
		{"timeout", 1, []string{"sleep", "5"}, "timed out"},
		{"command not found", 5, []string{"no-such-validator-binary"}, "no-such-validator-binary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := validatorSpec(t, tc.timeout, tc.exec...)

			out := ValidatorRunner{}.Run(context.Background(), validatorRequestFor(s))

			if out.Err == nil || !strings.Contains(out.Err.Error(), tc.wantErr) {
				t.Errorf("Err = %v, want one containing %q", out.Err, tc.wantErr)
			}
			if out.Passed {
				t.Error("Passed = true for a validator that produced no verdict")
			}
		})
	}
}
