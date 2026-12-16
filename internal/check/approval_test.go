package check

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"software-factory-components/internal/contract"
)

func approvalRequest(t *testing.T) Request {
	t.Helper()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "a.md"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Request{
		Workspace: ws,
		Loop:      "outer",
		Step:      "release",
		Spec:      Spec{Package: "sign-off", ID: "release", Check: contract.Component{Type: contract.TypeApproval}},
		Artifacts: []string{"a.md"},
	}
}

func decide(t *testing.T, req Request, decision, reason string) {
	t.Helper()
	digest, err := ArtifactDigest(req.Workspace, req.Artifacts)
	if err != nil {
		t.Fatal(err)
	}
	a := Approval{Decision: decision, Digest: digest, By: "ana", At: time.Unix(0, 0).UTC(), Reason: reason}
	if err := SaveApproval(req.Workspace, req.Loop, req.Step, req.Spec.Package, req.Spec.ID, a); err != nil {
		t.Fatal(err)
	}
}

func TestAnApprovalNobodyGaveIsPending(t *testing.T) {
	got := ApprovalRunner{}.Run(context.Background(), approvalRequest(t))

	if !got.Pending || got.Passed || got.Err != nil {
		t.Errorf("outcome = %+v, want pending", got)
	}
}

func TestAnApprovalForTheCurrentContentPasses(t *testing.T) {
	req := approvalRequest(t)
	decide(t, req, Approved, "")

	got := ApprovalRunner{}.Run(context.Background(), req)

	if !got.Passed || got.Pending || got.Err != nil {
		t.Errorf("outcome = %+v, want pass", got)
	}
}

func TestAnApprovalDoesNotCoverLaterChanges(t *testing.T) {
	req := approvalRequest(t)
	decide(t, req, Approved, "")
	if err := os.WriteFile(filepath.Join(req.Workspace, "a.md"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := ApprovalRunner{}.Run(context.Background(), req)

	if !got.Pending || got.Passed {
		t.Errorf("outcome = %+v, want pending again after the file changed", got)
	}
	if len(got.Findings) != 1 || !strings.Contains(got.Findings[0].Message, "changed after ana approved") {
		t.Errorf("findings = %+v, want one that says the files changed", got.Findings)
	}
}

func TestARejectionFailsWithTheReasonAsFinding(t *testing.T) {
	req := approvalRequest(t)
	decide(t, req, Rejected, "The cancel flow has no test.")

	got := ApprovalRunner{}.Run(context.Background(), req)

	if got.Passed || got.Pending || got.Err != nil {
		t.Fatalf("outcome = %+v, want fail", got)
	}
	if len(got.Findings) != 1 || got.Findings[0].Message != "The cancel flow has no test." || got.Findings[0].Criterion != "rejected by ana" {
		t.Errorf("findings = %+v, want the reason and who rejected", got.Findings)
	}
}

func TestTheDigestCoversNamesAndContent(t *testing.T) {
	ws := t.TempDir()
	for name, content := range map[string]string{"a.md": "one", "b.md": "two"} {
		if err := os.WriteFile(filepath.Join(ws, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	both, _ := ArtifactDigest(ws, []string{"a.md", "b.md"})
	one, _ := ArtifactDigest(ws, []string{"a.md"})
	again, _ := ArtifactDigest(ws, []string{"a.md", "b.md"})

	if both == one || both != again || !strings.HasPrefix(both, "sha256:") {
		t.Errorf("digests: both=%s one=%s again=%s", both, one, again)
	}
}
