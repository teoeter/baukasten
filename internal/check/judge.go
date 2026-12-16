package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Artifact is one file handed to a judge.
type Artifact struct {
	Path    string
	Content string
}

// JudgeRequest is what a Judge scores.
type JudgeRequest struct {
	Rubric    string
	Artifacts []Artifact
	// Model is the contract's judge.model; empty means the backend's default.
	Model string
}

// JudgeFinding is one problem a judge reports.
type JudgeFinding struct {
	Artifact  string `json:"artifact"`
	Criterion string `json:"criterion"`
	Message   string `json:"message"`
}

// JudgeVerdict is a judge's structured reply. Score runs from 0 to 1.
type JudgeVerdict struct {
	Score    float64        `json:"score"`
	Findings []JudgeFinding `json:"findings"`
}

// Judge scores artifacts against a rubric. Backends call a model; tests use a fake.
type Judge interface {
	Evaluate(ctx context.Context, req JudgeRequest) (JudgeVerdict, error)
}

// JudgeRunner loads a judge check's rubric and artifacts, asks the Judge for a
// verdict and applies the contract's threshold.
type JudgeRunner struct {
	Judge Judge
}

func (r JudgeRunner) Run(ctx context.Context, req Request) Outcome {
	cfg := req.Spec.Check.Judge
	if cfg == nil {
		return Outcome{Err: errors.New("judge check has no judge block")}
	}
	rubric, err := os.ReadFile(filepath.Join(req.Spec.PackageDir, filepath.FromSlash(cfg.Rubric)))
	if err != nil {
		return Outcome{Err: fmt.Errorf("reading rubric: %w", err)}
	}

	artifacts := make([]Artifact, 0, len(req.Artifacts))
	for _, path := range req.Artifacts {
		content, err := os.ReadFile(filepath.Join(req.Workspace, filepath.FromSlash(path)))
		if err != nil {
			return Outcome{Err: fmt.Errorf("reading artifact: %w", err)}
		}
		artifacts = append(artifacts, Artifact{Path: path, Content: string(content)})
	}

	verdict, err := r.Judge.Evaluate(ctx, JudgeRequest{Rubric: string(rubric), Artifacts: artifacts, Model: cfg.Model})
	if err != nil {
		return Outcome{Err: fmt.Errorf("judge failed: %w", err)}
	}
	if verdict.Score < 0 || verdict.Score > 1 {
		return Outcome{Err: fmt.Errorf("judge returned score %v; it must be between 0 and 1", verdict.Score)}
	}

	findings := make([]Finding, 0, len(verdict.Findings))
	for _, f := range verdict.Findings {
		findings = append(findings, Finding{Artifact: f.Artifact, Criterion: f.Criterion, Message: f.Message})
	}
	score := verdict.Score
	return Outcome{Passed: score >= cfg.PassScore(), Score: &score, Findings: findings}
}
