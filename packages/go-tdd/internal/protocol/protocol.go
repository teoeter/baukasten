// Package protocol implements the validator side of the Federated Gate
// Contracts interface: a JSON request on stdin, a JSON verdict on stdout.
package protocol

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
)

// Request is what the factory sends a validator.
type Request struct {
	Check     string `json:"check"`
	Package   string `json:"package"`
	Loop      string `json:"loop"`
	Step      string `json:"step"`
	Workspace string `json:"workspace"`
	// Artifacts are paths relative to Workspace, with forward slashes.
	Artifacts []string `json:"artifacts"`
}

// Finding is one problem a validator found.
type Finding struct {
	Artifact string `json:"artifact,omitempty"`
	Line     int    `json:"line,omitempty"`
	Rule     string `json:"rule,omitempty"`
	Message  string `json:"message"`
}

// Verdict is what a validator returns to the factory.
type Verdict struct {
	Pass     bool      `json:"pass"`
	Findings []Finding `json:"findings"`
}

// CheckFunc inspects the artifacts of a request and returns what is wrong
// with them. An error means the check could not decide.
type CheckFunc func(req Request) ([]Finding, error)

// Run reads a request from in, applies check and writes the verdict to out.
// Findings are sorted so the same input always produces the same output.
func Run(in io.Reader, out io.Writer, check CheckFunc) error {
	var req Request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("reading request: %w", err)
	}
	findings, err := check(req)
	if err != nil {
		return err
	}
	if findings == nil {
		findings = []Finding{}
	}
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Artifact, b.Artifact), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})

	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(Verdict{Pass: len(findings) == 0, Findings: findings})
}

// Main runs check against stdin and stdout and exits non-zero on error, which
// the factory records as a failed check.
func Main(check CheckFunc) {
	if err := Run(os.Stdin, os.Stdout, check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
