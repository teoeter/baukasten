// Package factory loads a factory definition: the loops and steps whose gates
// contracts can extend.
package factory

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/schema"
	"software-factory-components/schemas"
)

// Factory is a parsed factory.yaml.
type Factory struct {
	APIVersion string          `yaml:"apiVersion"`
	Kind       string          `yaml:"kind"`
	Name       string          `yaml:"name"`
	Entry      string          `yaml:"entry"`
	Loops      map[string]Loop `yaml:"loops"`
}

// Loop is an ordered list of steps.
type Loop struct {
	Description string `yaml:"description"`
	Steps       []Step `yaml:"steps"`
}

// Step is one unit of work. Loop, when set, names a loop the step runs before
// its own gate.
type Step struct {
	ID          string `yaml:"id"`
	Description string `yaml:"description"`
	Loop        string `yaml:"loop"`
}

// Address identifies one gate: the step of a loop.
type Address struct {
	Loop string
	Step string
}

func (a Address) String() string { return a.Loop + "/" + a.Step }

// Load reads and validates a factory definition from path.
func Load(path string) (*Factory, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Parse validates src against the factory specification and its semantic rules.
func Parse(src []byte) (*Factory, error) {
	if err := schema.Validate(schemas.Factory, src); err != nil {
		return nil, err
	}
	var f Factory
	if err := yaml.Unmarshal(src, &f); err != nil {
		return nil, err
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Has reports whether the factory declares the gate at a.
func (f *Factory) Has(a Address) bool {
	loop, ok := f.Loops[a.Loop]
	if !ok {
		return false
	}
	return slices.ContainsFunc(loop.Steps, func(s Step) bool { return s.ID == a.Step })
}

// RunsLoop reports whether the step at a runs another loop. Such a step does
// no work of its own: its gate follows the gates of the loop it runs.
func (f *Factory) RunsLoop(a Address) bool {
	return slices.ContainsFunc(f.Loops[a.Loop].Steps, func(s Step) bool { return s.ID == a.Step && s.Loop != "" })
}

// Walk returns every gate reachable from the entry loop in the order the
// factory reaches it: a step that runs a loop yields that loop's gates first,
// then its own.
func (f *Factory) Walk() []Address {
	var out []Address
	var visit func(loopID string)
	visit = func(loopID string) {
		for _, step := range f.Loops[loopID].Steps {
			if step.Loop != "" {
				visit(step.Loop)
			}
			out = append(out, Address{Loop: loopID, Step: step.ID})
		}
	}
	visit(f.Entry)
	return out
}

func (f *Factory) check() error {
	if _, ok := f.Loops[f.Entry]; !ok {
		return fmt.Errorf("entry loop %q is not defined under loops", f.Entry)
	}
	loopIDs := slices.Sorted(maps.Keys(f.Loops))
	for _, id := range loopIDs {
		seen := map[string]bool{}
		for _, step := range f.Loops[id].Steps {
			if seen[step.ID] {
				return fmt.Errorf("loop %q declares step %q more than once", id, step.ID)
			}
			seen[step.ID] = true
			if step.Loop == "" {
				continue
			}
			if _, ok := f.Loops[step.Loop]; !ok {
				return fmt.Errorf("step %s/%s runs unknown loop %q", id, step.ID, step.Loop)
			}
		}
	}

	const visiting, done = 1, 2
	state := map[string]int{}
	var visit func(id string, trail []string) error
	visit = func(id string, trail []string) error {
		trail = append(trail, id)
		switch state[id] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("loops form a cycle: %s", strings.Join(trail, " -> "))
		}
		state[id] = visiting
		for _, step := range f.Loops[id].Steps {
			if step.Loop == "" {
				continue
			}
			if err := visit(step.Loop, trail); err != nil {
				return err
			}
		}
		state[id] = done
		return nil
	}
	for _, id := range loopIDs {
		if err := visit(id, nil); err != nil {
			return err
		}
	}
	return nil
}
