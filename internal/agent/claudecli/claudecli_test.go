package claudecli

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"software-factory-components/internal/agent"
)

const success = `{"type":"result","subtype":"success","is_error":false,"result":"Wrote specs/a.md.",` +
	`"session_id":"s-1","total_cost_usd":0.25,"num_turns":7,"permission_denials":[{"tool_name":"Bash","tool_input":{"command":"mkdir -p plans &&\n  cat > plans/a.md"}},{"tool_name":"WebFetch"}]}`

type call struct {
	bin, dir, stdin, system string
	args                    []string
}

// stub returns an Agent whose CLI prints out and fails with err, and records
// how it was called.
func stub(out string, err error) (Agent, *call) {
	got := &call{}
	return Agent{exec: func(_ context.Context, bin string, args []string, dir, stdin string) ([]byte, error) {
		got.bin, got.args, got.dir, got.stdin = bin, args, dir, stdin
		if i := slices.Index(args, "--append-system-prompt-file"); i >= 0 {
			content, _ := os.ReadFile(args[i+1])
			got.system = string(content)
		}
		return []byte(out), err
	}}, got
}

func task() agent.Task {
	return agent.Task{
		Workspace: "/ws",
		System:    "# Step brief",
		Prompt:    "Write the specs.",
		Tools:     []string{"Read", "Edit", "Bash(go *)"},
		Protected: []string{"apm_modules/", "factory.yaml"},
	}
}

func TestRunStartsAnIsolatedHeadlessSession(t *testing.T) {
	a, got := stub(success, nil)

	if _, err := a.Run(context.Background(), task()); err != nil {
		t.Fatal(err)
	}

	if got.bin != "claude" || got.dir != "/ws" || got.stdin != "Write the specs." || got.system != "# Step brief" {
		t.Errorf("call = %+v, want claude in /ws with the prompt on stdin and the system prompt in a file", got)
	}
	want := []string{
		"-p", "--safe-mode", "--disable-slash-commands",
		"--output-format", "json",
		"--permission-mode", "acceptEdits",
		"--permission-prompts", "none",
		"--append-system-prompt-file", got.args[10],
		"--allowedTools", "Read", "Edit", "Bash(go *)",
		"--disallowedTools", "Edit(apm_modules/**)", "Write(apm_modules/**)", "Edit(factory.yaml)", "Write(factory.yaml)",
	}
	if !slices.Equal(got.args, want) {
		t.Errorf("args =\n%q\nwant\n%q", got.args, want)
	}
}

func TestModelAndBudgetArePassedOnlyWhenSet(t *testing.T) {
	a, got := stub(success, nil)
	tk := task()
	tk.Model, tk.BudgetUSD = "sonnet", 1.5

	if _, err := a.Run(context.Background(), tk); err != nil {
		t.Fatal(err)
	}

	joined := strings.Join(got.args, " ")
	if !strings.Contains(joined, "--model sonnet") || !strings.Contains(joined, "--max-budget-usd 1.50") {
		t.Errorf("args = %q, want the model and the budget", got.args)
	}
}

func TestRunReadsTheResult(t *testing.T) {
	a, _ := stub(success, nil)

	got, err := a.Run(context.Background(), task())
	if err != nil {
		t.Fatal(err)
	}

	if got.SessionID != "s-1" || got.Report != "Wrote specs/a.md." || got.CostUSD != 0.25 || got.Turns != 7 {
		t.Errorf("result = %+v", got)
	}
	if want := []string{"Bash: mkdir -p plans && cat > plans/a.md", "WebFetch"}; !slices.Equal(got.Denied, want) {
		t.Errorf("denied = %q, want %q", got.Denied, want)
	}
}

func TestAnErrorResultIsAnErrorThatKeepsTheCost(t *testing.T) {
	out := `{"type":"result","subtype":"error_max_budget_usd","is_error":true,"session_id":"s-2","total_cost_usd":2.01,"num_turns":30}`
	a, _ := stub(out, errors.New("exit status 1"))

	got, err := a.Run(context.Background(), task())

	if err == nil || !strings.Contains(err.Error(), "error_max_budget_usd") {
		t.Errorf("err = %v, want one naming the result's subtype", err)
	}
	if got.CostUSD != 2.01 || got.SessionID != "s-2" {
		t.Errorf("result = %+v, want the cost and the session of the failed session", got)
	}
}

func TestOutputThatIsNotAResultIsAnError(t *testing.T) {
	for _, out := range []string{"Not logged in", `{"type":"system"}`, ""} {
		a, _ := stub(out, nil)
		if _, err := a.Run(context.Background(), task()); err == nil {
			t.Errorf("output %q was accepted", out)
		}
	}
}

func TestAFailedProcessWithoutAResultReportsTheProcessError(t *testing.T) {
	a, _ := stub("", errors.New("running claude: executable file not found"))

	_, err := a.Run(context.Background(), task())

	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Errorf("err = %v, want the process error", err)
	}
}

func TestASessionPastItsTimeoutIsAnError(t *testing.T) {
	a := Agent{exec: func(ctx context.Context, _ string, _ []string, _, _ string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	tk := task()
	tk.Timeout = 10 * time.Millisecond

	_, err := a.Run(context.Background(), tk)

	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("err = %v, want a timeout", err)
	}
}
