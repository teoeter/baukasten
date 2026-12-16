package factory

import (
	"strings"
	"testing"
)

const valid = `apiVersion: fgc/v1alpha1
kind: Factory
name: demo
entry: outer
loops:
  outer:
    steps:
      - id: specify
      - id: build
        loop: inner
      - id: review
  inner:
    steps:
      - id: implement
      - id: verify
`

func walk(f *Factory) string {
	var parts []string
	for _, a := range f.Walk() {
		parts = append(parts, a.String())
	}
	return strings.Join(parts, " ")
}

func TestWalkVisitsANestedLoopBeforeItsOwnersGate(t *testing.T) {
	f, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	want := "outer/specify inner/implement inner/verify outer/build outer/review"
	if got := walk(f); got != want {
		t.Errorf("Walk = %s\nwant   %s", got, want)
	}
}

func TestHasKnowsEveryDeclaredAddress(t *testing.T) {
	f, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !f.Has(Address{Loop: "inner", Step: "verify"}) {
		t.Error("Has(inner/verify) = false")
	}
	if f.Has(Address{Loop: "outer", Step: "verify"}) {
		t.Error("Has(outer/verify) = true; verify belongs to inner")
	}
	if f.Has(Address{Loop: "missing", Step: "verify"}) {
		t.Error("Has(missing/verify) = true")
	}
}

func TestParseRejectsInvalidFactories(t *testing.T) {
	cases := []struct {
		name    string
		old     string
		new     string
		wantErr string
	}{
		{"entry is not a loop", "entry: outer", "entry: nowhere", `entry loop "nowhere"`},
		{"step id repeated in a loop", "- id: review", "- id: specify", `step "specify" more than once`},
		{"step runs an undefined loop", "loop: inner", "loop: nowhere", `unknown loop "nowhere"`},
		{"loops reference each other", "      - id: verify\n", "      - id: verify\n        loop: outer\n", "cycle"},
		{"unknown key", "name: demo", "name: demo\nextra: 1", "extra"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(valid, tc.old) {
				t.Fatalf("fixture does not contain %q", tc.old)
			}

			_, err := Parse([]byte(strings.Replace(valid, tc.old, tc.new, 1)))

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Parse error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadTheProjectFactory(t *testing.T) {
	f, err := Load("../../factory.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := "outer/specify outer/plan inner/implement inner/verify inner/refine outer/build outer/review outer/release outer/observe"
	if got := walk(f); got != want {
		t.Errorf("Walk = %s\nwant   %s", got, want)
	}
}

func TestRunsLoopIsTrueOnlyForAStepThatRunsALoop(t *testing.T) {
	f, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !f.RunsLoop(Address{Loop: "outer", Step: "build"}) {
		t.Error("RunsLoop(outer/build) = false; build runs the inner loop")
	}
	if f.RunsLoop(Address{Loop: "outer", Step: "specify"}) {
		t.Error("RunsLoop(outer/specify) = true")
	}
	if f.RunsLoop(Address{Loop: "outer", Step: "missing"}) {
		t.Error("RunsLoop(outer/missing) = true")
	}
}
