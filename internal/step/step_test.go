package step

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
)

const factoryYAML = `apiVersion: fgc/v1alpha1
kind: Factory
name: demo
entry: outer
loops:
  outer:
    steps:
      - id: specify
      - id: build
        loop: inner
  inner:
    steps:
      - id: implement
`

var specify = factory.Address{Loop: "outer", Step: "specify"}

func demoFactory(t *testing.T) *factory.Factory {
	t.Helper()
	f, err := factory.Parse([]byte(factoryYAML))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// gives builds an entry of extends that lists the instructions, then the
// skills.
func gives(loop, step string, instructions, skills []string) extension {
	return extension{loop: loop, step: step, instructions: instructions, skills: skills}
}

type extension struct {
	loop, step           string
	instructions, skills []string
	// checks are validator ids listed after the instructions and skills.
	checks []string
}

// install creates a package in the workspace that declares and ships every
// skill and instruction its entries name. A file's content is
// "<kind> <package>/<name>".
func install(t *testing.T, ws, name string, extensions ...extension) apm.Package {
	t.Helper()
	dir := filepath.Join(ws, "apm_modules", "_local", name)
	c := &contract.Contract{Package: name, Components: map[string]contract.Component{}}
	for _, e := range extensions {
		ext := contract.Extension{Loop: e.loop, Step: e.step}
		for _, instruction := range e.instructions {
			c.Components[instruction] = contract.Component{Type: contract.TypeInstruction}
			write(t, filepath.Join(dir, ".apm", "instructions", instruction+".instructions.md"), "instruction "+name+"/"+instruction)
			ext.With = append(ext.With, instruction)
		}
		for _, skill := range e.skills {
			c.Components[skill] = contract.Component{Type: contract.TypeSkill}
			write(t, filepath.Join(dir, ".apm", "skills", skill, "SKILL.md"), "skill "+name+"/"+skill)
			ext.With = append(ext.With, skill)
		}
		for _, id := range e.checks {
			c.Components[id] = contract.Component{Type: contract.TypeValidator, Artifacts: []string{"specs/*.md"}}
			ext.With = append(ext.With, id)
			ext.OnFail = contract.OnFailBlock
		}
		c.Extends = append(c.Extends, ext)
	}
	return apm.Package{Name: name, Dir: dir, Contract: c}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(entries []Entry) string {
	var parts []string
	for _, e := range entries {
		parts = append(parts, e.Package+"/"+e.Name)
	}
	return strings.Join(parts, " ")
}

func TestResolveCollectsInPackageThenEntryThenListedOrder(t *testing.T) {
	ws := t.TempDir()
	b := install(t, ws, "b", gives("outer", "specify", []string{"tone"}, []string{"review"}))
	a := install(t, ws, "a",
		gives("outer", "specify", []string{"style", "glossary"}, []string{"writer"}),
		gives("outer", "specify", []string{"legal"}, []string{"editor"}),
	)

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{b, a}, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if got, want := names(brief.Instructions), "b/tone a/style a/glossary a/legal"; got != want {
		t.Errorf("instructions = %q\nwant           %q", got, want)
	}
	if got, want := names(brief.Skills), "b/review a/writer a/editor"; got != want {
		t.Errorf("skills = %q\nwant     %q", got, want)
	}
}

func TestResolveKeepsAComponentGivenTwiceOnce(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a",
		gives("outer", "specify", []string{"style"}, []string{"writer"}),
		gives("outer", "specify", []string{"legal", "style"}, []string{"writer"}),
	)
	b := install(t, ws, "b", gives("outer", "specify", nil, []string{"writer"}))

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{a, b}, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if got, want := names(brief.Instructions), "a/style a/legal"; got != want {
		t.Errorf("instructions = %q, want %q", got, want)
	}
	if got, want := names(brief.Skills), "a/writer b/writer"; got != want {
		t.Errorf("skills = %q, want %q (the same name in another package is a different skill)", got, want)
	}
}

func TestResolveLeavesOutEntriesAddressedToOtherSteps(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a",
		gives("outer", "specify", nil, []string{"writer"}),
		gives("inner", "implement", []string{"coding"}, []string{"coder"}),
	)

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{a}, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(brief.Instructions) != 0 || names(brief.Skills) != "a/writer" {
		t.Errorf("brief = %q + %q, want only the skill a/writer", names(brief.Instructions), names(brief.Skills))
	}
}

func TestResolveEntriesCarryPathAndContent(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a", gives("outer", "specify", []string{"style"}, []string{"writer"}))

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{a}, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	skill := brief.Skills[0]
	if skill.Path != "apm_modules/_local/a/.apm/skills/writer" || skill.Content != "skill a/writer" {
		t.Errorf("skill = %+v, want the skill directory relative to the workspace and SKILL.md as content", skill)
	}
	instruction := brief.Instructions[0]
	if instruction.Path != "apm_modules/_local/a/.apm/instructions/style.instructions.md" || instruction.Content != "instruction a/style" {
		t.Errorf("instruction = %+v, want the file relative to the workspace and its content", instruction)
	}
}

func TestResolveAStepNobodyExtendsIsAnEmptyBrief(t *testing.T) {
	brief, err := Resolve(demoFactory(t), t.TempDir(), nil, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	out, err := json.Marshal(brief)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"loop":"outer","step":"specify","instructions":[],"skills":[]}`; string(out) != want {
		t.Errorf("JSON = %s\nwant   %s", out, want)
	}
}

func TestResolveFailsWhenAComponentFileIsMissing(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a", gives("outer", "specify", nil, []string{"writer"}))
	if err := os.Remove(filepath.Join(a.Dir, ".apm", "skills", "writer", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	_, err := Resolve(demoFactory(t), ws, []apm.Package{a}, specify)

	if err == nil || !strings.Contains(err.Error(), `skill "writer"`) {
		t.Errorf("Resolve error = %v, want one naming skill \"writer\"", err)
	}
}

func TestResolveGivesNothingToAStepThatRunsALoop(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a", gives("outer", "build", []string{"style"}, []string{"writer"}))

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{a}, factory.Address{Loop: "outer", Step: "build"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if len(brief.Instructions) != 0 || len(brief.Skills) != 0 {
		t.Errorf("brief = %+v, want empty: build does no work of its own", brief)
	}
}

func TestResolveLeavesChecksOutOfTheBrief(t *testing.T) {
	ws := t.TempDir()
	mixed := gives("outer", "specify", []string{"style"}, []string{"writer"})
	mixed.checks = []string{"v"}
	a := install(t, ws, "a", mixed)

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{a}, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if names(brief.Instructions) != "a/style" || names(brief.Skills) != "a/writer" {
		t.Errorf("brief = %q + %q, want a/style and a/writer: a validator is not loaded for the step's work", names(brief.Instructions), names(brief.Skills))
	}
}

func TestResolvePutsInstructionsBeforeSkillsWhateverTheListedOrder(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a", gives("outer", "specify", []string{"style"}, []string{"writer"}))
	a.Contract.Extends[0].With = []string{"writer", "style"}

	brief, err := Resolve(demoFactory(t), ws, []apm.Package{a}, specify)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if names(brief.Instructions) != "a/style" || names(brief.Skills) != "a/writer" {
		t.Errorf("brief = %q + %q, want the instruction a/style and the skill a/writer", names(brief.Instructions), names(brief.Skills))
	}
}

func TestWarningsNamesEntriesThatGiveGuidanceToAStepThatRunsALoop(t *testing.T) {
	ws := t.TempDir()
	a := install(t, ws, "a",
		gives("outer", "specify", nil, []string{"writer"}),
		gives("outer", "build", []string{"style"}, []string{"writer"}),
		extension{loop: "outer", step: "build", checks: []string{"v"}},
	)

	warnings := Warnings(demoFactory(t), []apm.Package{a})

	if len(warnings) != 1 || !strings.Contains(warnings[0], "package a") || !strings.Contains(warnings[0], "extends 2") || !strings.Contains(warnings[0], "outer/build") {
		t.Errorf("warnings = %q, want one naming package a, extends 2 and outer/build", warnings)
	}
}
