// Package check runs one check of a Federated Gate Contract: a validator
// (deterministic code) or a judge (a model scoring against a rubric).
package check

import (
	"context"

	"software-factory-components/internal/contract"
)

// Status is the result of one check at a gate.
type Status string

const (
	StatusPass    Status = "pass"
	StatusFail    Status = "fail"
	StatusWarn    Status = "warn"    // failed under on_fail: warn
	StatusSkipped Status = "skipped" // a judge not run because a blocking validator failed
	StatusError   Status = "error"   // the check itself could not produce a verdict
	StatusPending Status = "pending" // an approval no person has given yet
)

// Finding is one problem a check reports. Validators set Rule and usually
// Line; judges set Criterion.
type Finding struct {
	Artifact  string `json:"artifact,omitempty"`
	Line      int    `json:"line,omitempty"`
	Rule      string `json:"rule,omitempty"`
	Criterion string `json:"criterion,omitempty"`
	Message   string `json:"message"`
}

// Spec identifies a check and the installed package that owns it. Check is
// the validator or judge component of that package's contract.
type Spec struct {
	Package    string
	PackageDir string
	ID         string
	Check      contract.Component
}

// Request asks a Runner to run one check at one gate.
type Request struct {
	Workspace string
	Loop      string
	Step      string
	Spec      Spec
	// Artifacts are the files the check reads, relative to Workspace.
	Artifacts []string
}

// Outcome is what a Runner returns. A non-nil Err means the check produced no
// verdict, which a gate treats as a failure. Pending means the check waits
// for a person: it has neither passed nor failed.
type Outcome struct {
	Passed   bool
	Pending  bool
	Score    *float64
	Findings []Finding
	Err      error
}

// Runner runs one kind of check.
type Runner interface {
	Run(ctx context.Context, req Request) Outcome
}
