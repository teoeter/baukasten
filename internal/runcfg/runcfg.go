// Package runcfg loads runner.yaml: how the runner starts the agent of each
// step. The file is optional and is not part of the Federated Gate Contracts
// format.
package runcfg

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"software-factory-components/internal/factory"
	"software-factory-components/internal/schema"
	"software-factory-components/schemas"
)

// Settings says how the work of one step is done.
type Settings struct {
	// Model is the agent's model. Empty means the backend's default.
	Model string
	// Tools are the permission rules the agent is allowed. Everything else is denied.
	Tools []string
	// MaxAttempts is how often the work is done before the run fails.
	MaxAttempts int
	// BudgetUSD limits one agent session. Zero means no limit.
	BudgetUSD float64
	// Timeout limits one agent session.
	Timeout time.Duration
}

// Config is a parsed runner.yaml.
type Config struct {
	// BudgetUSD limits all agent sessions of one run. Zero means no limit.
	BudgetUSD float64

	defaults Settings
	steps    map[factory.Address]override
}

type override struct {
	Model          string   `yaml:"model"`
	Tools          []string `yaml:"tools"`
	MaxAttempts    int      `yaml:"max_attempts"`
	BudgetUSD      float64  `yaml:"budget_usd"`
	TimeoutMinutes int      `yaml:"timeout_minutes"`
}

type file struct {
	BudgetUSD float64             `yaml:"budget_usd"`
	Defaults  override            `yaml:"defaults"`
	Steps     map[string]override `yaml:"steps"`
}

// Default is the configuration of a workspace without a runner.yaml: an
// agent may read and edit files and nothing else.
func Default() *Config {
	return &Config{
		defaults: Settings{
			Tools:       []string{"Read", "Glob", "Grep", "Edit", "Write"},
			MaxAttempts: 3,
			Timeout:     30 * time.Minute,
		},
		steps: map[factory.Address]override{},
	}
}

// Load reads the runner settings at path. A missing file gives Default.
func Load(path string, f *factory.Factory) (*Config, error) {
	src, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(src, f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Parse validates src against the runner specification and checks that every
// step it names is a step of f.
func Parse(src []byte, f *factory.Factory) (*Config, error) {
	if err := schema.Validate(schemas.Runner, src); err != nil {
		return nil, err
	}
	var raw file
	if err := yaml.Unmarshal(src, &raw); err != nil {
		return nil, err
	}

	cfg := Default()
	cfg.BudgetUSD = raw.BudgetUSD
	cfg.defaults = raw.Defaults.apply(cfg.defaults)
	for _, key := range slices.Sorted(maps.Keys(raw.Steps)) {
		loop, step, _ := strings.Cut(key, "/")
		addr := factory.Address{Loop: loop, Step: step}
		if !f.Has(addr) {
			return nil, fmt.Errorf("steps names %s, which is not a step of factory %q", key, f.Name)
		}
		cfg.steps[addr] = raw.Steps[key]
	}
	return cfg, nil
}

// For returns the settings of the step at addr: the defaults with the step's
// own fields laid over them.
func (c *Config) For(addr factory.Address) Settings {
	return c.steps[addr].apply(c.defaults)
}

// apply lays every field o sets over base.
func (o override) apply(base Settings) Settings {
	if o.Model != "" {
		base.Model = o.Model
	}
	if o.Tools != nil {
		base.Tools = o.Tools
	}
	if o.MaxAttempts != 0 {
		base.MaxAttempts = o.MaxAttempts
	}
	if o.BudgetUSD != 0 {
		base.BudgetUSD = o.BudgetUSD
	}
	if o.TimeoutMinutes != 0 {
		base.Timeout = time.Duration(o.TimeoutMinutes) * time.Minute
	}
	base.Tools = slices.Clone(base.Tools)
	return base
}
