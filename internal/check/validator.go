package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ValidatorRunner runs a validator command and reads its verdict.
type ValidatorRunner struct{}

type validatorRequest struct {
	Check     string   `json:"check"`
	Package   string   `json:"package"`
	Loop      string   `json:"loop"`
	Step      string   `json:"step"`
	Workspace string   `json:"workspace"`
	Artifacts []string `json:"artifacts"`
}

// validatorVerdict uses a pointer for Pass so that a reply without the field
// is told apart from pass: false.
type validatorVerdict struct {
	Pass     *bool     `json:"pass"`
	Findings []Finding `json:"findings"`
}

// Run executes the validator in its package directory, with the request on
// stdin, and stops it when its timeout passes.
func (ValidatorRunner) Run(ctx context.Context, req Request) Outcome {
	run := req.Spec.Check.Run
	if run == nil || len(run.Exec) == 0 {
		return Outcome{Err: errors.New("validator has no run.exec")}
	}
	timeout := time.Duration(run.TimeoutSeconds) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	input, err := json.Marshal(validatorRequest{
		Check:     req.Spec.ID,
		Package:   req.Spec.Package,
		Loop:      req.Loop,
		Step:      req.Step,
		Workspace: req.Workspace,
		Artifacts: req.Artifacts,
	})
	if err != nil {
		return Outcome{Err: err}
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, run.Exec[0], run.Exec[1:]...)
	cmd.Dir = req.Spec.PackageDir
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// A killed validator may leave children holding its pipes open; do not wait on them.
	cmd.WaitDelay = time.Second

	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Outcome{Err: fmt.Errorf("validator timed out after %s", timeout)}
		}
		return Outcome{Err: fmt.Errorf("validator %s failed: %w: %s", run.Exec[0], err, strings.TrimSpace(stderr.String()))}
	}

	var verdict validatorVerdict
	if err := json.Unmarshal(stdout.Bytes(), &verdict); err != nil || verdict.Pass == nil {
		return Outcome{Err: fmt.Errorf("validator printed an invalid verdict: %q", strings.TrimSpace(stdout.String()))}
	}
	return Outcome{Passed: *verdict.Pass, Findings: verdict.Findings}
}
