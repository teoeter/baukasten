package check

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Decisions a person can record for an approval check.
const (
	Approved = "approved"
	Rejected = "rejected"
)

// approvalsDir holds the recorded decisions, relative to the workspace. The
// runner protects it, so an agent cannot record a decision on its own work.
var approvalsDir = filepath.Join(".factory", "approvals")

// Approval is one person's decision on the artifacts of an approval check.
// It applies only while the artifacts have the content that Digest names.
type Approval struct {
	Decision string    `json:"decision"`
	Digest   string    `json:"digest"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Reason   string    `json:"reason,omitempty"`
}

// ArtifactDigest identifies the content of a set of files. It changes when a
// file is added, removed, renamed or edited.
func ArtifactDigest(workspace string, artifacts []string) (string, error) {
	h := sha256.New()
	for _, path := range artifacts {
		content, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(path)))
		if err != nil {
			return "", fmt.Errorf("reading artifact: %w", err)
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(content))
		h.Write(content)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

func approvalPath(workspace, loop, step, pkg, id string) string {
	return filepath.Join(workspace, approvalsDir, loop, step, pkg+"."+id+".json")
}

// SaveApproval records a decision for the approval check id of package pkg at
// the gate of loop/step. It replaces an earlier decision for that check.
func SaveApproval(workspace, loop, step, pkg, id string, a Approval) error {
	path := approvalPath(workspace, loop, step, pkg, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// LoadApproval returns the recorded decision for a check, or nil when there
// is none.
func LoadApproval(workspace, loop, step, pkg, id string) (*Approval, error) {
	raw, err := os.ReadFile(approvalPath(workspace, loop, step, pkg, id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a Approval
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("reading approval: %w", err)
	}
	return &a, nil
}

// ApprovalRunner decides an approval check from the recorded decision. A
// decision counts only for the artifacts as they are now: after any change
// the check is pending again.
type ApprovalRunner struct{}

func (ApprovalRunner) Run(_ context.Context, req Request) Outcome {
	digest, err := ArtifactDigest(req.Workspace, req.Artifacts)
	if err != nil {
		return Outcome{Err: err}
	}
	recorded, err := LoadApproval(req.Workspace, req.Loop, req.Step, req.Spec.Package, req.Spec.ID)
	if err != nil {
		return Outcome{Err: err}
	}

	switch {
	case recorded == nil:
		return Outcome{Pending: true, Findings: []Finding{{
			Message: fmt.Sprintf("waiting for a person to approve %d file(s)", len(req.Artifacts)),
		}}}
	case recorded.Digest != digest:
		return Outcome{Pending: true, Findings: []Finding{{
			Message: fmt.Sprintf("the files changed after %s %s them; waiting for a new approval of %d file(s)", recorded.By, recorded.Decision, len(req.Artifacts)),
		}}}
	case recorded.Decision == Approved:
		return Outcome{Passed: true}
	case recorded.Decision == Rejected:
		return Outcome{Findings: []Finding{{
			Criterion: "rejected by " + recorded.By,
			Message:   recorded.Reason,
		}}}
	default:
		return Outcome{Err: fmt.Errorf("approval has unknown decision %q", recorded.Decision)}
	}
}
