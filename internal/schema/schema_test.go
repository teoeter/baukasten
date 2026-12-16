package schema

import (
	"strings"
	"testing"

	"software-factory-components/schemas"
)

const contract = `apiVersion: fgc/v1alpha1
kind: Contract
package: demo
components:
  format:
    type: validator
    artifacts: ["specs/*.md"]
    run:
      exec: [sh, -c, "true"]
extends:
  - loop: inner
    step: verify
    with: [format]
`

func TestValidateAcceptsAConformingDocument(t *testing.T) {
	if err := Validate(schemas.Contract, []byte(contract)); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}
}

func TestValidateNamesTheOffendingLocation(t *testing.T) {
	doc := strings.Replace(contract, "  - loop: inner\n    step: verify\n    with: [format]\n", "  loop: inner\n", 1)

	err := Validate(schemas.Contract, []byte(doc))

	if err == nil || !strings.Contains(err.Error(), "/extends") {
		t.Errorf("Validate = %v, want an error naming /extends", err)
	}
}

func TestValidateRejectsTextThatIsNotYAML(t *testing.T) {
	if err := Validate(schemas.Contract, []byte("a: [unclosed")); err == nil {
		t.Error("Validate = nil for malformed YAML")
	}
}
