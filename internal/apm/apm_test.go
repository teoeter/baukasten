package apm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const demoContract = `apiVersion: fgc/v1alpha1
kind: Contract
package: NAME
components:
  writer:
    type: skill
  house-style:
    type: instruction
  wording:
    type: judge
    artifacts: ["specs/*.md"]
    judge:
      rubric: checks/wording/rubric.md
extends:
  - loop: outer
    step: review
    with: [wording]
  - loop: outer
    step: specify
    with: [writer, house-style]
`

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// install adds a package with a contract to the workspace's apm_modules.
func install(t *testing.T, ws, repoURL, name string) {
	t.Helper()
	dir := filepath.Join("apm_modules", repoURL)
	write(t, ws, filepath.Join(dir, "apm.yml"), "name: "+name+"\nversion: 0.1.0\n")
	write(t, ws, filepath.Join(dir, "contract.yaml"), strings.Replace(demoContract, "NAME", name, 1))
	write(t, ws, filepath.Join(dir, "checks/wording/rubric.md"), "# Rubric\n")
	write(t, ws, filepath.Join(dir, ".apm/skills/writer/SKILL.md"), "---\nname: writer\n---\n")
	write(t, ws, filepath.Join(dir, ".apm/instructions/house-style.instructions.md"), "Write plainly.\n")
}

func lock(t *testing.T, ws string, repoURLs ...string) {
	t.Helper()
	content := "lockfile_version: '1'\ndependencies:\n"
	for _, url := range repoURLs {
		content += "- repo_url: " + url + "\n  source: local\n"
	}
	write(t, ws, "apm.lock.yaml", content)
}

func TestDiscoverReturnsContractPackagesInLockfileOrder(t *testing.T) {
	ws := t.TempDir()
	install(t, ws, "_local/zeta", "zeta")
	install(t, ws, "acme/alpha", "alpha")
	write(t, ws, "apm_modules/_local/plain/apm.yml", "name: plain\n")
	lock(t, ws, "_local/zeta", "_local/plain", "acme/alpha")

	pkgs, err := Discover(ws)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	var names []string
	for _, p := range pkgs {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "zeta,alpha" {
		t.Errorf("packages = %s, want zeta,alpha (lockfile order, plain skipped)", got)
	}
	if want := filepath.Join(ws, "apm_modules", "acme", "alpha"); pkgs[1].Dir != want {
		t.Errorf("Dir = %s, want %s", pkgs[1].Dir, want)
	}
	if pkgs[0].Contract == nil || pkgs[0].Contract.Package != "zeta" {
		t.Errorf("Contract = %+v", pkgs[0].Contract)
	}
}

func TestDiscoverErrors(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, ws string)
		wantErr string
	}{
		{
			name:    "no lockfile",
			setup:   func(t *testing.T, ws string) {},
			wantErr: "apm install",
		},
		{
			name:    "locked package not installed",
			setup:   func(t *testing.T, ws string) { lock(t, ws, "_local/gone") },
			wantErr: "apm install",
		},
		{
			name: "contract names another package",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				write(t, ws, "apm_modules/_local/demo/apm.yml", "name: other\n")
				lock(t, ws, "_local/demo")
			},
			wantErr: `"other"`,
		},
		{
			name: "rubric file missing",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				if err := os.Remove(filepath.Join(ws, "apm_modules/_local/demo/checks/wording/rubric.md")); err != nil {
					t.Fatal(err)
				}
				lock(t, ws, "_local/demo")
			},
			wantErr: "rubric",
		},
		{
			name: "rubric path leaves the package",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				escaping := strings.Replace(strings.Replace(demoContract, "NAME", "demo", 1), "checks/wording/rubric.md", "../../secret.md", 1)
				write(t, ws, "apm_modules/_local/demo/contract.yaml", escaping)
				lock(t, ws, "_local/demo")
			},
			wantErr: "inside the package",
		},
		{
			name: "declared skill is not shipped",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				if err := os.Remove(filepath.Join(ws, "apm_modules/_local/demo/.apm/skills/writer/SKILL.md")); err != nil {
					t.Fatal(err)
				}
				lock(t, ws, "_local/demo")
			},
			wantErr: `"writer" is a skill`,
		},
		{
			name: "declared instruction is not shipped",
			setup: func(t *testing.T, ws string) {
				install(t, ws, "_local/demo", "demo")
				if err := os.Remove(filepath.Join(ws, "apm_modules/_local/demo/.apm/instructions/house-style.instructions.md")); err != nil {
					t.Fatal(err)
				}
				lock(t, ws, "_local/demo")
			},
			wantErr: `"house-style" is an instruction`,
		},
		{
			name:    "lockfile entry leaves apm_modules",
			setup:   func(t *testing.T, ws string) { lock(t, ws, "../outside") },
			wantErr: "repo_url",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			tc.setup(t, ws)

			_, err := Discover(ws)

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Discover error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestDiscoverTheProjectInstallation(t *testing.T) {
	if _, err := os.Stat("../../apm_modules"); err != nil {
		t.Skip("apm_modules not present: run `apm install` in the project root")
	}

	pkgs, err := Discover("../..")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	if len(pkgs) != 1 || pkgs[0].Name != "spec-as-code" || len(pkgs[0].Contract.Components) != 5 {
		t.Errorf("packages = %+v, want spec-as-code with 5 components", pkgs)
	}
}
