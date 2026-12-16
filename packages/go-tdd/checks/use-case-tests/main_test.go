package main

import (
	"slices"
	"testing"

	"go-tdd/internal/fixture"
)

func TestEveryUseCaseNamedInATestPasses(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"specs/use-cases/UC-001-place-order.md": "# UC-001",
		"app/order_test.go":                     "// UC-001: the shop confirms the order.\nfunc TestPlace(t *testing.T) {}\n",
	})

	findings, err := check(req)

	if err != nil || len(findings) != 0 {
		t.Errorf("findings = %+v, err = %v; want none", findings, err)
	}
}

func TestAUseCaseNoTestNamesIsReported(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"specs/use-cases/UC-001-place-order.md":  "# UC-001",
		"specs/use-cases/UC-002-cancel-order.md": "# UC-002",
		"app/order_test.go":                      "// UC-001: the shop confirms the order.\n",
	})

	findings, err := check(req)

	if err != nil || !slices.Equal(fixture.Rules(findings), []string{"untested-use-case"}) {
		t.Fatalf("findings = %+v, err = %v; want UC-002 reported", findings, err)
	}
	if findings[0].Artifact != "specs/use-cases/UC-002-cancel-order.md" {
		t.Errorf("artifact = %q, want the use case file", findings[0].Artifact)
	}
}

func TestWithoutTestsEveryUseCaseIsReported(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"specs/use-cases/UC-001-place-order.md":  "# UC-001",
		"specs/use-cases/UC-002-cancel-order.md": "# UC-002",
	})

	findings, _ := check(req)

	if len(findings) != 2 {
		t.Errorf("findings = %+v, want both use cases", findings)
	}
}
