// Package agent defines what the runner needs from the program that does a
// step's work: one session, started with a task, that changes files in the
// workspace and ends with a report.
package agent

import (
	"context"
	"time"
)

// Task is the work of one step, for one attempt.
type Task struct {
	// Workspace is the directory the agent works in.
	Workspace string
	// System is added to the agent's system prompt: the rules of the factory
	// and the step brief.
	System string
	// Prompt is what the agent is asked to do.
	Prompt string
	// Model is the model to use. Empty means the backend's default.
	Model string
	// Tools are the permission rules the agent is allowed. Everything else is denied.
	Tools []string
	// Protected are workspace paths the agent must not change. A trailing
	// slash marks a directory.
	Protected []string
	// BudgetUSD limits the session. Zero means no limit.
	BudgetUSD float64
	// Timeout limits the session. Zero means no limit.
	Timeout time.Duration
}

// Result is what one session produced besides the files it changed.
type Result struct {
	// SessionID identifies the session in the backend, for inspection.
	SessionID string
	// Report is the agent's last message.
	Report  string
	CostUSD float64
	Turns   int
	// Denied names every tool call the permission rules refused, as the
	// tool and a short form of what it was asked to do. It shows what the
	// agent wanted beyond the tools its step allows.
	Denied   []string
	Duration time.Duration
}

// Agent runs one session. A non-nil error means the session did not finish
// its work; the Result returned with it still carries what the session cost.
type Agent interface {
	Run(ctx context.Context, task Task) (Result, error)
}
