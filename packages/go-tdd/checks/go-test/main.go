// Command go-test checks that the product code in app/ passes go vet and its
// own tests. It runs the commands itself, so a passing gate does not rest on
// what an agent reported.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go-tdd/internal/protocol"
)

// module is where a workspace keeps the product's Go module.
const module = "app"

// maxOutput is how much of a failed command's output a finding carries. The
// end is kept, because that is where go reports what failed.
const maxOutput = 4000

// limit stops a command before the factory's own timeout for this check, so
// the agent gets a finding it can act on in place of a bare timeout.
const limit = 4 * time.Minute

func main() { protocol.Main(check) }

func check(req protocol.Request) ([]protocol.Finding, error) {
	if !slices.Contains(req.Artifacts, module+"/go.mod") {
		return []protocol.Finding{{Artifact: module, Rule: "no-module", Message: "app/go.mod is missing: the product must be a Go module in app/."}}, nil
	}
	if !slices.ContainsFunc(req.Artifacts, func(a string) bool { return strings.HasSuffix(a, "_test.go") }) {
		return []protocol.Finding{{Artifact: module, Rule: "no-tests", Message: "app/ has no _test.go file: the code is not tested."}}, nil
	}

	dir := filepath.Join(req.Workspace, module)
	for _, step := range []struct {
		rule string
		args []string
	}{
		{"go-vet", []string{"vet", "./..."}},
		{"go-test", []string{"test", "./..."}},
	} {
		if out, err := run(dir, step.args...); err != nil {
			return []protocol.Finding{{
				Artifact: module,
				Rule:     step.rule,
				Message:  fmt.Sprintf("`go %s` failed in app/: %v\n%s", strings.Join(step.args, " "), err, tail(out)),
			}}, nil
		}
	}
	return nil, nil
}

// run executes a go command in the product module, cut off from any Go
// workspace file above it so the module is built on its own.
func run(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return string(out), fmt.Errorf("stopped after %s", limit)
	}
	return string(out), err
}

func tail(out string) string {
	out = strings.TrimSpace(out)
	if len(out) <= maxOutput {
		return out
	}
	return "[...]\n" + strings.ToValidUTF8(out[len(out)-maxOutput:], "")
}
