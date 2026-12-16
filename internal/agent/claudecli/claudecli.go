// Package claudecli is an agent.Agent that runs one headless session of the
// Claude Code CLI per task. It uses the account the CLI is logged in with.
package claudecli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"software-factory-components/internal/agent"
)

const defaultBin = "claude"

// Agent runs `claude -p` once per task.
type Agent struct {
	// Bin is the CLI to run. Empty means "claude" from PATH.
	Bin string

	// exec runs the CLI. Tests replace it; nil means run the real binary.
	exec func(ctx context.Context, bin string, args []string, dir, stdin string) ([]byte, error)
}

// cliResult holds the fields of the CLI's JSON output that the agent reads.
type cliResult struct {
	Type              string   `json:"type"`
	Subtype           string   `json:"subtype"`
	IsError           bool     `json:"is_error"`
	Result            string   `json:"result"`
	SessionID         string   `json:"session_id"`
	TotalCostUSD      float64  `json:"total_cost_usd"`
	NumTurns          int      `json:"num_turns"`
	PermissionDenials []denial `json:"permission_denials"`
}

// denial is one tool call the session's permission rules refused.
type denial struct {
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

// maxDenied is how much of a refused command the record keeps.
const maxDenied = 120

// String names the tool and, in short, what it was asked to do.
func (d denial) String() string {
	what := cmp.Or(d.ToolInput.Command, d.ToolInput.FilePath)
	what = strings.Join(strings.Fields(what), " ")
	if len(what) > maxDenied {
		what = strings.ToValidUTF8(what[:maxDenied], "") + "..."
	}
	if what == "" {
		return d.ToolName
	}
	return d.ToolName + ": " + what
}

// Run starts a session in the task's workspace and waits for it to end.
//
// The session sees the step brief and nothing else of the harness: no
// CLAUDE.md, no installed skills or rules, no hooks, no MCP servers. Nobody
// answers permission prompts, so the task's tools are all the agent may use.
func (a Agent) Run(ctx context.Context, task agent.Task) (agent.Result, error) {
	system, err := os.CreateTemp("", "factory-system-*.md")
	if err != nil {
		return agent.Result{}, err
	}
	defer os.Remove(system.Name())
	if _, err := system.WriteString(task.System); err != nil {
		system.Close()
		return agent.Result{}, err
	}
	if err := system.Close(); err != nil {
		return agent.Result{}, err
	}

	if task.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, task.Timeout)
		defer cancel()
	}

	run := a.exec
	if run == nil {
		run = runCLI
	}
	bin := cmp.Or(a.Bin, defaultBin)
	started := time.Now()
	out, runErr := run(ctx, bin, Args(task, system.Name()), task.Workspace, task.Prompt)
	duration := time.Since(started)

	// A session that ends in an error still prints a result, which says what
	// it cost. Read it before looking at how the process ended.
	var parsed cliResult
	if err := json.Unmarshal(out, &parsed); err != nil || parsed.Type != "result" {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return agent.Result{Duration: duration}, fmt.Errorf("%s timed out after %s", bin, task.Timeout)
		}
		if runErr != nil {
			return agent.Result{Duration: duration}, runErr
		}
		return agent.Result{Duration: duration}, fmt.Errorf("%s returned output that is not a result: %q", bin, firstLine(out))
	}

	result := agent.Result{
		SessionID: parsed.SessionID,
		Report:    parsed.Result,
		CostUSD:   parsed.TotalCostUSD,
		Turns:     parsed.NumTurns,
		Duration:  duration,
	}
	for _, d := range parsed.PermissionDenials {
		result.Denied = append(result.Denied, d.String())
	}
	if parsed.IsError || runErr != nil {
		reason := cmp.Or(strings.TrimSpace(parsed.Result), parsed.Subtype, "unknown error")
		return result, fmt.Errorf("%s session ended with an error: %s", bin, reason)
	}
	return result, nil
}

// Args is the command line for one task. systemFile holds the task's system
// prompt.
func Args(task agent.Task, systemFile string) []string {
	args := []string{
		"-p",
		"--safe-mode",
		"--disable-slash-commands",
		"--output-format", "json",
		"--permission-mode", "acceptEdits",
		"--permission-prompts", "none",
		"--append-system-prompt-file", systemFile,
	}
	if task.Model != "" {
		args = append(args, "--model", task.Model)
	}
	if task.BudgetUSD > 0 {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(task.BudgetUSD, 'f', 2, 64))
	}
	if len(task.Tools) > 0 {
		args = append(args, "--allowedTools")
		args = append(args, task.Tools...)
	}
	if len(task.Protected) > 0 {
		args = append(args, "--disallowedTools")
		for _, path := range task.Protected {
			pattern := path
			if strings.HasSuffix(path, "/") {
				pattern = path + "**"
			}
			args = append(args, "Edit("+pattern+")", "Write("+pattern+")")
		}
	}
	return args
}

func firstLine(out []byte) string {
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if len(line) > 200 {
		line = line[:200]
	}
	return line
}

func runCLI(ctx context.Context, bin string, args []string, dir, stdin string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second

	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("running %s: %w: %s", bin, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
