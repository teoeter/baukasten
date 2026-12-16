// Package contract loads a Federated Gate Contract: the contract.yaml at the
// root of an installed package.
package contract

import (
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/schema"
	"software-factory-components/schemas"
)

// Component types and failure policies, as written in a contract.
const (
	TypeSkill       = "skill"
	TypeInstruction = "instruction"
	TypeValidator   = "validator"
	TypeJudge       = "judge"
	TypeApproval    = "approval"
	OnFailBlock     = "block"
	OnFailWarn      = "warn"
)

const (
	defaultTimeoutSeconds = 60
	defaultThreshold      = 0.8
)

// Contract is a parsed contract.yaml.
type Contract struct {
	APIVersion string               `yaml:"apiVersion"`
	Kind       string               `yaml:"kind"`
	Package    string               `yaml:"package"`
	Components map[string]Component `yaml:"components"`
	Extends    []Extension          `yaml:"extends"`
}

// Component is one thing a package contributes to a factory. A skill or an
// instruction is guidance for a step's work and carries only its type. A
// validator or a judge is a check for a step's gate: it carries Artifacts and
// exactly one of Run and Judge, matching Type. An approval is a check too:
// the sign-off of a person on its Artifacts, with neither Run nor Judge.
type Component struct {
	Type        string   `yaml:"type"`
	Description string   `yaml:"description"`
	Artifacts   []string `yaml:"artifacts"`
	Run         *Run     `yaml:"run"`
	Judge       *Judge   `yaml:"judge"`
}

// IsCheck reports whether the component runs at a step's gate.
func (c Component) IsCheck() bool {
	return c.Type == TypeValidator || c.Type == TypeJudge || c.Type == TypeApproval
}

// Run says how to execute a validator.
type Run struct {
	Exec           []string `yaml:"exec"`
	TimeoutSeconds int      `yaml:"timeout_seconds"`
}

// Judge says how to run a judge.
type Judge struct {
	Rubric    string   `yaml:"rubric"`
	Threshold *float64 `yaml:"threshold"`
	Model     string   `yaml:"model"`
}

// PassScore is the lowest score at which the judge passes.
func (j Judge) PassScore() float64 {
	if j.Threshold == nil {
		return defaultThreshold
	}
	return *j.Threshold
}

// Extension extends the step at one (loop, step) address with components of
// the package. The type of each component decides where it acts: skills and
// instructions are loaded before the step's work, validators and judges run
// at the step's gate.
type Extension struct {
	Loop string `yaml:"loop"`
	Step string `yaml:"step"`
	// With lists component ids in the order the contract gives them.
	With []string `yaml:"with"`
	// OnFail applies to the checks in With. It is empty when With names none.
	OnFail string `yaml:"on_fail"`
	// OnEmpty applies to the checks in With. Parse only verifies where it
	// appears.
	OnEmpty string `yaml:"on_empty"`
}

// Load reads and validates the contract at path.
func Load(path string) (*Contract, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Parse validates src against the contract specification, fills in defaults
// and checks the two rules that depend on the type of a referenced
// component: every entry of extends names components the contract defines,
// and on_fail and on_empty appear only where there is a check to apply them
// to.
func Parse(src []byte) (*Contract, error) {
	if err := schema.Validate(schemas.Contract, src); err != nil {
		return nil, err
	}
	var c Contract
	if err := yaml.Unmarshal(src, &c); err != nil {
		return nil, err
	}

	for _, component := range c.Components {
		if component.Run != nil && component.Run.TimeoutSeconds == 0 {
			component.Run.TimeoutSeconds = defaultTimeoutSeconds
		}
	}
	for i := range c.Extends {
		ext := &c.Extends[i]
		hasCheck := false
		for _, id := range ext.With {
			component, defined := c.Components[id]
			if !defined {
				return nil, fmt.Errorf("extends %d (%s/%s) names %q, which is not defined under components", i+1, ext.Loop, ext.Step, id)
			}
			hasCheck = hasCheck || component.IsCheck()
		}
		if !hasCheck {
			for _, policy := range []struct{ key, value string }{{"on_fail", ext.OnFail}, {"on_empty", ext.OnEmpty}} {
				if policy.value != "" {
					return nil, fmt.Errorf("extends %d (%s/%s) sets %s, but names no validator or judge to apply it to", i+1, ext.Loop, ext.Step, policy.key)
				}
			}
			continue
		}
		if ext.OnFail == "" {
			ext.OnFail = OnFailBlock
		}
	}
	return &c, nil
}
