// Package apm finds the Microsoft APM packages installed in a workspace and
// loads the Federated Gate Contracts they ship.
package apm

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/contract"
)

const (
	lockfileName = "apm.lock.yaml"
	modulesDir   = "apm_modules"
	contractName = "contract.yaml"
	manifestName = "apm.yml"
)

// Package is an installed package that ships a contract.
type Package struct {
	// Name is the name in the package's apm.yml.
	Name string
	// Dir is the absolute or workspace-joined path of the installed package.
	Dir      string
	Contract *contract.Contract
}

type lockfile struct {
	Dependencies []struct {
		RepoURL string `yaml:"repo_url"`
	} `yaml:"dependencies"`
}

// Discover returns the installed packages that ship a contract, in the order
// apm.lock.yaml lists them. That order is what makes gate resolution
// deterministic.
func Discover(workspace string) ([]Package, error) {
	raw, err := os.ReadFile(filepath.Join(workspace, lockfileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s not found in %s: run `apm install`", lockfileName, workspace)
	}
	if err != nil {
		return nil, err
	}
	var lock lockfile
	if err := yaml.Unmarshal(raw, &lock); err != nil {
		return nil, fmt.Errorf("%s: %w", lockfileName, err)
	}

	var pkgs []Package
	for _, dep := range lock.Dependencies {
		if !filepath.IsLocal(filepath.FromSlash(dep.RepoURL)) {
			return nil, fmt.Errorf("%s: repo_url %q does not stay inside %s", lockfileName, dep.RepoURL, modulesDir)
		}
		dir := filepath.Join(workspace, modulesDir, filepath.FromSlash(dep.RepoURL))
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("package %s is locked but not installed at %s: run `apm install`", dep.RepoURL, dir)
		}

		contractPath := filepath.Join(dir, contractName)
		if _, err := os.Stat(contractPath); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		c, err := contract.Load(contractPath)
		if err != nil {
			return nil, err
		}
		name, err := packageName(dir)
		if err != nil {
			return nil, err
		}
		if c.Package != name {
			return nil, fmt.Errorf("%s: contract is for package %q but %s names the package %q", contractPath, c.Package, manifestName, name)
		}
		if err := checkRubrics(dir, c); err != nil {
			return nil, fmt.Errorf("%s: %w", contractPath, err)
		}
		if err := checkGuidance(dir, c); err != nil {
			return nil, fmt.Errorf("%s: %w", contractPath, err)
		}
		pkgs = append(pkgs, Package{Name: name, Dir: dir, Contract: c})
	}
	return pkgs, nil
}

func packageName(dir string) (string, error) {
	path := filepath.Join(dir, manifestName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var manifest struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return manifest.Name, nil
}

// checkRubrics verifies that every judge's rubric is a file inside the package.
func checkRubrics(dir string, c *contract.Contract) error {
	for _, id := range slices.Sorted(maps.Keys(c.Components)) {
		check := c.Components[id]
		if check.Type != contract.TypeJudge {
			continue
		}
		rubric := filepath.FromSlash(check.Judge.Rubric)
		if !filepath.IsLocal(rubric) {
			return fmt.Errorf("check %q: rubric %q must be a path inside the package", id, check.Judge.Rubric)
		}
		if info, err := os.Stat(filepath.Join(dir, rubric)); err != nil || info.IsDir() {
			return fmt.Errorf("check %q: rubric file %q not found", id, check.Judge.Rubric)
		}
	}
	return nil
}

// SkillFile is the file inside a skill's directory that holds the skill itself.
const SkillFile = "SKILL.md"

// SkillDir is the directory of the skill called name, relative to the root of
// the package that ships it.
func SkillDir(name string) string { return filepath.Join(".apm", "skills", name) }

// InstructionFile is the file of the instruction called name, relative to the
// root of the package that ships it.
func InstructionFile(name string) string {
	return filepath.Join(".apm", "instructions", name+".instructions.md")
}

// checkGuidance verifies that every skill and instruction the contract
// declares is one the package ships. A component id resolves inside the
// package, so a package cannot contribute another package's primitives.
func checkGuidance(dir string, c *contract.Contract) error {
	for _, id := range slices.Sorted(maps.Keys(c.Components)) {
		switch c.Components[id].Type {
		case contract.TypeSkill:
			if !shipped(dir, filepath.Join(SkillDir(id), SkillFile)) {
				return fmt.Errorf("component %q is a skill, which the package does not ship at .apm/skills/%s/SKILL.md", id, id)
			}
		case contract.TypeInstruction:
			if !shipped(dir, InstructionFile(id)) {
				return fmt.Errorf("component %q is an instruction, which the package does not ship at .apm/instructions/%s.instructions.md", id, id)
			}
		}
	}
	return nil
}

// shipped reports whether rel is a regular file inside the package at dir.
func shipped(dir, rel string) bool {
	if !filepath.IsLocal(rel) {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, rel))
	return err == nil && info.Mode().IsRegular()
}
