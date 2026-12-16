package report

import (
	"fmt"
	"io"

	"software-factory-components/internal/journal"
)

// Run prints where a run stands: its status, what it cost, and every step
// with the agent sessions it took.
func Run(w io.Writer, r *journal.Run) {
	sessions := 0
	perStep := map[string]int{}
	for _, a := range r.Attempts {
		if a.Agent != nil {
			sessions++
			perStep[a.Loop+"/"+a.Step]++
		}
	}

	fmt.Fprintf(w, "run %s: %s\n", r.ID, r.Status)
	fmt.Fprintf(w, "  request: %s\n", oneLine(r.Request))
	fmt.Fprintf(w, "  cost:    $%.2f in %d agent session(s)\n", r.CostUSD, sessions)
	if r.Message != "" {
		fmt.Fprintf(w, "  note:    %s\n", r.Message)
	}
	fmt.Fprintln(w)
	for _, s := range r.Steps {
		line := fmt.Sprintf("  %-17s %s/%s", s.Status, s.Loop, s.Step)
		if n := perStep[s.Loop+"/"+s.Step]; n > 0 {
			line += fmt.Sprintf("  (%d agent session(s))", n)
		}
		fmt.Fprintln(w, line)
	}
}

// oneLine shortens a request to its first line, for a summary.
func oneLine(text string) string {
	for i, r := range text {
		if r == '\n' {
			return text[:i] + " ..."
		}
	}
	return text
}
