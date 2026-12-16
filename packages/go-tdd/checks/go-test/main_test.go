package main

import (
	"slices"
	"strings"
	"testing"

	"go-tdd/internal/fixture"
)

const (
	goMod  = "module app\n\ngo 1.25\n"
	source = "package app\n\n// Double returns twice n.\nfunc Double(n int) int { return 2 * n }\n"
	test   = "package app\n\nimport \"testing\"\n\n// UC-001: doubling.\nfunc TestDouble(t *testing.T) {\n\tif Double(2) != WANT {\n\t\tt.Fatal(\"wrong\")\n\t}\n}\n"
)

func TestCodeThatPassesVetAndTestsPasses(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"app/go.mod":         goMod,
		"app/double.go":      source,
		"app/double_test.go": strings.Replace(test, "WANT", "4", 1),
	})

	findings, err := check(req)

	if err != nil || len(findings) != 0 {
		t.Errorf("findings = %+v, err = %v; want none", findings, err)
	}
}

func TestAFailingTestIsReportedWithTheOutput(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"app/go.mod":         goMod,
		"app/double.go":      source,
		"app/double_test.go": strings.Replace(test, "WANT", "5", 1),
	})

	findings, err := check(req)

	if err != nil || !slices.Equal(fixture.Rules(findings), []string{"go-test"}) {
		t.Fatalf("findings = %+v, err = %v; want the failed tests reported", findings, err)
	}
	if !strings.Contains(findings[0].Message, "TestDouble") {
		t.Errorf("message = %q, want the name of the failing test", findings[0].Message)
	}
}

func TestCodeThatDoesNotCompileIsReportedByVet(t *testing.T) {
	req := fixture.Request(t, map[string]string{
		"app/go.mod":         goMod,
		"app/double.go":      "package app\n\nfunc Double(n int) int { return undefined }\n",
		"app/double_test.go": strings.Replace(test, "WANT", "4", 1),
	})

	findings, _ := check(req)

	if !slices.Equal(fixture.Rules(findings), []string{"go-vet"}) {
		t.Errorf("findings = %+v, want vet to report the compile error", findings)
	}
}

func TestAMissingModuleOrMissingTestsAreReportedWithoutRunningGo(t *testing.T) {
	noModule := fixture.Request(t, map[string]string{"app/double.go": source})
	noTests := fixture.Request(t, map[string]string{"app/go.mod": goMod, "app/double.go": source})

	if findings, _ := check(noModule); !slices.Equal(fixture.Rules(findings), []string{"no-module"}) {
		t.Errorf("without go.mod: findings = %+v", findings)
	}
	if findings, _ := check(noTests); !slices.Equal(fixture.Rules(findings), []string{"no-tests"}) {
		t.Errorf("without tests: findings = %+v", findings)
	}
}

func TestTailKeepsTheEndOfLongOutput(t *testing.T) {
	out := strings.Repeat("a", maxOutput) + "the end"

	if got := tail(out); !strings.HasSuffix(got, "the end") || !strings.HasPrefix(got, "[...]") || len(got) > maxOutput+10 {
		t.Errorf("tail kept %d bytes starting %q", len(got), got[:10])
	}
}
