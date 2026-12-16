package gate

import (
	"strings"
	"testing"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
)

var verify = factory.Address{Loop: "inner", Step: "verify"}

// pkg builds an installed package whose components have the given types.
func pkg(name string, types map[string]string, extends ...contract.Extension) apm.Package {
	components := map[string]contract.Component{}
	for id, typ := range types {
		components[id] = contract.Component{Type: typ}
		if components[id].IsCheck() {
			components[id] = contract.Component{Type: typ, Artifacts: []string{"specs/*.md"}}
		}
	}
	return apm.Package{Name: name, Dir: "/pkgs/" + name, Contract: &contract.Contract{Package: name, Components: components, Extends: extends}}
}

func extend(loop, step, onFail string, with ...string) contract.Extension {
	return contract.Extension{Loop: loop, Step: step, With: with, OnFail: onFail}
}

func summary(p Plan) string {
	var parts []string
	for _, c := range p.Checks {
		parts = append(parts, c.Package+"/"+c.ID+":"+c.OnFail)
	}
	return strings.Join(parts, " ")
}

func TestResolveKeepsOnlyEntriesAddressedToTheGate(t *testing.T) {
	a := pkg("a", map[string]string{"v": "validator", "j": "judge"},
		extend("inner", "verify", "block", "v"),
		extend("outer", "review", "block", "j"),
	)

	plan := Resolve(verify, []apm.Package{a})

	if got := summary(plan); got != "a/v:block" {
		t.Errorf("plan = %q, want only a/v:block", got)
	}
	if plan.Checks[0].PackageDir != "/pkgs/a" || plan.Checks[0].Check.Type != "validator" {
		t.Errorf("planned check = %+v", plan.Checks[0])
	}
}

func TestResolveFollowsPackageThenEntryThenListedOrder(t *testing.T) {
	a := pkg("a", map[string]string{"v1": "validator", "v2": "validator", "v3": "validator"},
		extend("inner", "verify", "block", "v2", "v1"),
		extend("inner", "verify", "warn", "v3"),
	)
	b := pkg("b", map[string]string{"v9": "validator"}, extend("inner", "verify", "block", "v9"))

	plan := Resolve(verify, []apm.Package{b, a})

	if got, want := summary(plan), "b/v9:block a/v2:block a/v1:block a/v3:warn"; got != want {
		t.Errorf("plan = %q\nwant   %q", got, want)
	}
}

func TestResolvePutsValidatorsBeforeJudgesAcrossPackages(t *testing.T) {
	a := pkg("a", map[string]string{"j": "judge", "v": "validator"}, extend("inner", "verify", "block", "j", "v"))
	b := pkg("b", map[string]string{"j": "judge", "v": "validator"}, extend("inner", "verify", "block", "j", "v"))

	plan := Resolve(verify, []apm.Package{a, b})

	if got, want := summary(plan), "a/v:block b/v:block a/j:block b/j:block"; got != want {
		t.Errorf("plan = %q\nwant   %q", got, want)
	}
}

func TestResolveRunsACheckOncePerPackageAndBlockWins(t *testing.T) {
	a := pkg("a", map[string]string{"v": "validator"},
		extend("inner", "verify", "warn", "v"),
		extend("inner", "verify", "block", "v"),
	)
	b := pkg("b", map[string]string{"v": "validator"}, extend("inner", "verify", "warn", "v"))

	plan := Resolve(verify, []apm.Package{a, b})

	if got, want := summary(plan), "a/v:block b/v:warn"; got != want {
		t.Errorf("plan = %q, want %q (same id in another package is a different check)", got, want)
	}
}

func TestResolveAGateNobodyExtendsIsAnEmptyPlan(t *testing.T) {
	plan := Resolve(verify, nil)

	if plan.Address != verify || len(plan.Checks) != 0 {
		t.Errorf("plan = %+v, want the address and no checks", plan)
	}
}

func TestResolveTakesOnlyTheChecksOfAnEntryThatMixesComponents(t *testing.T) {
	build := factory.Address{Loop: "outer", Step: "build"}
	a := pkg("a", map[string]string{"v": "validator", "writer": "skill", "style": "instruction", "editor": "skill"},
		extend("outer", "build", "block", "writer", "v", "style"),
		extend("outer", "build", "", "editor"),
	)

	plan := Resolve(build, []apm.Package{a})

	if got := summary(plan); got != "a/v:block" {
		t.Errorf("plan = %q, want a/v:block: skills and instructions are not checks, and they never remove a check from the gate", got)
	}
}

func TestUnknownAddressesReportsEntriesThisFactoryCannotApply(t *testing.T) {
	f, err := factory.Parse([]byte("apiVersion: fgc/v1alpha1\nkind: Factory\nname: d\nentry: inner\nloops:\n  inner:\n    steps:\n      - id: verify\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := pkg("a", map[string]string{"v": "validator"},
		extend("inner", "verify", "block", "v"),
		extend("outer", "audit", "block", "v"),
	)

	warnings := UnknownAddresses(f, []apm.Package{a})

	if len(warnings) != 1 || !strings.Contains(warnings[0], "outer/audit") || !strings.Contains(warnings[0], "a") {
		t.Errorf("warnings = %q, want one naming package a and outer/audit", warnings)
	}
}
