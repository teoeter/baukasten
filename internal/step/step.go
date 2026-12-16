// Package step resolves the skills and instructions installed contracts give
// to the work of a factory step: the step brief.
package step

import (
	"fmt"
	"os"
	"path/filepath"

	"software-factory-components/internal/apm"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
)

// Entry is one skill or instruction a package gives to a step.
type Entry struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	// Path is relative to the workspace: the skill's directory, or the
	// instruction's file.
	Path string `json:"path"`
	// Content is the text to load: SKILL.md for a skill, the file for an
	// instruction.
	Content string `json:"content"`
}

// Brief is every skill and instruction the installed packages give to one
// step, in the order it should be loaded. The engine produces it; whatever
// launches the step's agent loads it.
type Brief struct {
	Loop         string  `json:"loop"`
	Step         string  `json:"step"`
	Instructions []Entry `json:"instructions"`
	Skills       []Entry `json:"skills"`
}

// Resolve builds the brief for the step at addr.
//
// Order is deterministic: packages as given (lockfile order), entries of
// extends in file order, component ids in listed order. A component a
// package gives to the step more than once is kept at its first position.
// The brief is the union across packages: no package overrides or removes
// another's entry. Validators and judges are not part of the brief; package
// gate resolves them. A step that runs another loop does no work of its own,
// so its brief is empty.
func Resolve(f *factory.Factory, workspace string, pkgs []apm.Package, addr factory.Address) (*Brief, error) {
	brief := &Brief{Loop: addr.Loop, Step: addr.Step, Instructions: []Entry{}, Skills: []Entry{}}
	if f.RunsLoop(addr) {
		return brief, nil
	}

	for _, pkg := range pkgs {
		seen := map[string]bool{}
		for _, ext := range pkg.Contract.Extends {
			if ext.Loop != addr.Loop || ext.Step != addr.Step {
				continue
			}
			for _, id := range ext.With {
				kind := pkg.Contract.Components[id].Type
				if !isGuidance(kind) || seen[id] {
					continue
				}
				seen[id] = true

				// A skill is its directory, loaded through SKILL.md; an
				// instruction is one file.
				path := filepath.Join(pkg.Dir, apm.InstructionFile(id))
				file := path
				if kind == contract.TypeSkill {
					path = filepath.Join(pkg.Dir, apm.SkillDir(id))
					file = filepath.Join(path, apm.SkillFile)
				}
				entry, err := load(workspace, pkg.Name, id, path, file)
				if err != nil {
					return nil, fmt.Errorf("package %s gives %s %q to %s: %w", pkg.Name, kind, id, addr, err)
				}
				if kind == contract.TypeSkill {
					brief.Skills = append(brief.Skills, entry)
				} else {
					brief.Instructions = append(brief.Instructions, entry)
				}
			}
		}
	}
	return brief, nil
}

// isGuidance reports whether a component of this type is loaded for a step's
// work.
func isGuidance(kind string) bool {
	return kind == contract.TypeSkill || kind == contract.TypeInstruction
}

// load reads file and reports path relative to the workspace.
func load(workspace, pkg, name, path, file string) (Entry, error) {
	content, err := os.ReadFile(file)
	if err != nil {
		return Entry{}, err
	}
	if rel, err := filepath.Rel(workspace, path); err == nil {
		path = rel
	}
	return Entry{Package: pkg, Name: name, Path: filepath.ToSlash(path), Content: string(content)}, nil
}

// Warnings describes every entry of extends that gives a skill or an
// instruction to a step which runs another loop. Such an entry is legal, but
// the skill or instruction is never loaded and the user should know. Checks
// in the same entry still run at the step's gate.
func Warnings(f *factory.Factory, pkgs []apm.Package) []string {
	var warnings []string
	for _, pkg := range pkgs {
		for i, ext := range pkg.Contract.Extends {
			addr := factory.Address{Loop: ext.Loop, Step: ext.Step}
			if !f.RunsLoop(addr) {
				continue
			}
			for _, id := range ext.With {
				if isGuidance(pkg.Contract.Components[id].Type) {
					warnings = append(warnings, fmt.Sprintf("package %s: extends %d gives skills or instructions to %s, which runs another loop and does no work of its own; they are not loaded", pkg.Name, i+1, addr))
					break
				}
			}
		}
	}
	return warnings
}
