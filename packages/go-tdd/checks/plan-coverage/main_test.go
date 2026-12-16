package main

import (
	"slices"
	"testing"

	"go-tdd/internal/fixture"
)

func TestEveryUseCaseNamedInAPlanPasses(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"specs/use-cases/UC-001-place-order.md":  "# UC-001",
		"specs/use-cases/UC-002-cancel-order.md": "# UC-002",
		"plans/PLAN-001-orders.md":               "- UC-001 Place an order\n",
		"plans/PLAN-002-cancel.md":               "Task 1 implements UC-002.\n",
	})

	findings, err := check(req)

	if err != nil || len(findings) != 0 {
		t.Errorf("findings = %+v, err = %v; want none", findings, err)
	}
}

func TestAUseCaseNoPlanNamesIsReported(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"specs/use-cases/UC-001-place-order.md":  "# UC-001",
		"specs/use-cases/UC-002-cancel-order.md": "# UC-002",
		"plans/PLAN-001-orders.md":               "- UC-001 Place an order. UC-0021 is a different id.\n",
	})

	findings, err := check(req)

	if err != nil || !slices.Equal(fixture.Rules(findings), []string{"unplanned-use-case"}) {
		t.Fatalf("findings = %+v, err = %v; want one unplanned use case", findings, err)
	}
	if findings[0].Artifact != "specs/use-cases/UC-002-cancel-order.md" {
		t.Errorf("artifact = %q, want the use case file", findings[0].Artifact)
	}
}

func TestNoPlanAtAllIsOneFinding(t *testing.T) {
	req := fixture.Request(t, map[string]string{"specs/use-cases/UC-001-place-order.md": "# UC-001"})

	findings, err := check(req)

	if err != nil || !slices.Equal(fixture.Rules(findings), []string{"no-plan"}) {
		t.Errorf("findings = %+v, err = %v; want the missing plan reported once", findings, err)
	}
}
