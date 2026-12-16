// Package protocol implements the validator side of the Federated Gate
// Contracts interface: a JSON request on stdin, a JSON verdict on stdout.
package protocol

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"spec-as-code/internal/specdoc"
)

// Request is what the factory sends a validator.
type Request struct {
	Check     string `json:"check"`
	Package   string `json:"package"`
	Loop      string `json:"loop"`
	Step      string `json:"step"`
	Workspace string `json:"workspace"`
	// Artifacts are paths relative to Workspace.
	Artifacts []string `json:"artifacts"`
}

// Finding is one problem a validator found.
type Finding struct {
	Artifact string `json:"artifact"`
	Line     int    `json:"line,omitempty"`
	Rule     string `json:"rule,omitempty"`
	Message  string `json:"message"`
}

// Verdict is what a validator returns to the factory.
type Verdict struct {
	Pass     bool      `json:"pass"`
	Findings []Finding `json:"findings"`
}

// CheckFunc inspects the parsed artifacts and returns what is wrong with them.
type CheckFunc func(docs []*specdoc.Doc) []Finding

// Run reads a request from in, parses its artifacts, applies check and writes
// the verdict to out. Findings are sorted so the same input always produces
// the same output.
func Run(in io.Reader, out io.Writer, check CheckFunc) error {
	var req Request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("reading request: %w", err)
	}

	docs := make([]*specdoc.Doc, 0, len(req.Artifacts))
	for _, artifact := range req.Artifacts {
		src, err := os.ReadFile(filepath.Join(req.Workspace, filepath.FromSlash(artifact)))
		if err != nil {
			return fmt.Errorf("reading artifact %s: %w", artifact, err)
		}
		docs = append(docs, specdoc.Parse(artifact, src))
	}

	findings := check(docs)
	if findings == nil {
		findings = []Finding{}
	}
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(a.Artifact, b.Artifact),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Rule, b.Rule),
		)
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
