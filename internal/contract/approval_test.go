package contract

import (
	"strings"
	"testing"
)

const withApproval = `apiVersion: fgc/v1alpha1
kind: Contract
package: sign-off
components:
  release-sign-off:
    type: approval
    description: A person confirms that this change may be released.
    artifacts: ["specs/**/*.md"]
extends:
  - loop: outer
    step: release
    with: [release-sign-off]
`

func TestAnApprovalComponentIsACheck(t *testing.T) {
	c, err := Parse([]byte(withApproval))
	if err != nil {
		t.Fatal(err)
	}

	component := c.Components["release-sign-off"]
	if component.Type != TypeApproval || !component.IsCheck() {
		t.Errorf("component = %+v, want an approval that counts as a check", component)
	}
	if got := c.Extends[0].OnFail; got != OnFailBlock {
		t.Errorf("on_fail = %q, want block by default, as for every check", got)
	}
}

func TestAnApprovalCarriesArtifactsAndNothingToRun(t *testing.T) {
	cases := map[string]string{
		"a command":    strings.Replace(withApproval, "    artifacts:", "    run:\n      exec: [true]\n    artifacts:", 1),
		"a rubric":     strings.Replace(withApproval, "    artifacts:", "    judge:\n      rubric: r.md\n    artifacts:", 1),
		"no artifacts": strings.Replace(withApproval, "    artifacts: [\"specs/**/*.md\"]\n", "", 1),
	}
	for name, src := range cases {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("an approval with %s was accepted", name)
		}
	}
}
