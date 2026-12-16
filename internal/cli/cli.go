// Package cli implements the factory command.
package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"software-factory-components/internal/agent"
	"software-factory-components/internal/apm"
	"software-factory-components/internal/check"
	"software-factory-components/internal/check/claudecli"
	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/report"
	"software-factory-components/internal/step"
)

// Exit codes.
const (
	exitOK         = 0
	exitGateFailed = 1
	exitError      = 2
	exitPending    = 3
)

var (
	errGateFailed  = errors.New("gate failed")
	errGatePending = errors.New("gate waits for approval")
)

// App is the factory command. Judge overrides the judge backend and Agent
// the backend that does a step's work; nil means the Claude CLI.
type App struct {
	Stdout io.Writer
	Stderr io.Writer
	Judge  check.Judge
	Agent  agent.Agent
}

type options struct {
	workspace    string
	factoryFile  string
	json         bool
	judgeTimeout time.Duration
	runnerFile   string
}

// session is a validated workspace: its factory and its installed contracts.
type session struct {
	workspace string
	factory   *factory.Factory
	packages  []apm.Package
}

// Run executes the command line and returns the process exit code.
func (a App) Run(args []string) int {
	opts := &options{}
	root := &cobra.Command{
		Use:           "factory",
		Short:         "Resolve what each step of a software factory loads and run its gates, from Federated Gate Contracts",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(a.Stdout)
	root.SetErr(a.Stderr)
	root.SetArgs(args)

	flags := root.PersistentFlags()
	flags.StringVar(&opts.workspace, "workspace", ".", "project root holding factory.yaml and apm.lock.yaml")
	flags.StringVar(&opts.factoryFile, "factory", "factory.yaml", "factory definition, relative to the workspace")
	flags.BoolVar(&opts.json, "json", false, "print machine-readable JSON")
	flags.DurationVar(&opts.judgeTimeout, "judge-timeout", 180*time.Second, "time limit for one judge call")

	flags.StringVar(&opts.runnerFile, "runner", "runner.yaml", "runner settings for produce, relative to the workspace; the file is optional")

	root.AddCommand(a.validateCmd(opts), a.planCmd(opts), a.stepCmd(opts), a.gateCmd(opts), a.runCmd(opts))
	root.AddCommand(a.produceCmd(opts), a.approveCmd(opts), a.statusCmd(opts))

	err := root.Execute()
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errGateFailed):
		return exitGateFailed
	case errors.Is(err, errGatePending):
		return exitPending
	default:
		fmt.Fprintln(a.Stderr, "error:", err)
		return exitError
	}
}

func load(opts *options) (*session, error) {
	workspace, err := filepath.Abs(opts.workspace)
	if err != nil {
		return nil, err
	}
	factoryFile := opts.factoryFile
	if !filepath.IsAbs(factoryFile) {
		factoryFile = filepath.Join(workspace, factoryFile)
	}
	f, err := factory.Load(factoryFile)
	if err != nil {
		return nil, err
	}
	pkgs, err := apm.Discover(workspace)
	if err != nil {
		return nil, err
	}
	return &session{workspace: workspace, factory: f, packages: pkgs}, nil
}

// warn prints what the installed contracts ask for that this factory will
// not do. None of it is an error.
func (a App) warn(s *session) {
	warnings := append(gate.UnknownAddresses(s.factory, s.packages), step.Warnings(s.factory, s.packages)...)
	for _, warning := range warnings {
		fmt.Fprintln(a.Stderr, "warning:", warning)
	}
}

func (a App) runners(opts *options) gate.Runners {
	judge := a.Judge
	if judge == nil {
		judge = claudecli.Judge{Timeout: opts.judgeTimeout}
	}
	return gate.Runners{Validator: check.ValidatorRunner{}, Judge: check.JudgeRunner{Judge: judge}, Approval: check.ApprovalRunner{}}
}

func (a App) validateCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check factory.yaml and every installed contract",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			a.warn(s)
			fmt.Fprintf(a.Stdout, "%s and %d contract(s) are valid\n", opts.factoryFile, len(s.packages))
			return nil
		},
	}
}

func (a App) planCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "plan",
		Short: "Show what every step would load and which checks would run at its gate, without running them",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			a.warn(s)
			views := []any{}
			for _, addr := range s.factory.Walk() {
				brief, err := step.Resolve(s.factory, s.workspace, s.packages, addr)
				if err != nil {
					return err
				}
				plan := gate.Resolve(addr, s.packages)
				if opts.json {
					views = append(views, report.PlanView(brief, plan))
					continue
				}
				report.Plan(a.Stdout, brief, plan)
			}
			if opts.json {
				return report.JSON(a.Stdout, views)
			}
			return nil
		},
	}
}

func (a App) stepCmd(opts *options) *cobra.Command {
	var addr factory.Address
	cmd := &cobra.Command{
		Use:   "step",
		Short: "Print the step brief: the instructions and skills one step loads, with their content",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			if !s.factory.Has(addr) {
				return fmt.Errorf("this factory has no step %s", addr)
			}
			brief, err := step.Resolve(s.factory, s.workspace, s.packages, addr)
			if err != nil {
				return err
			}
			if opts.json {
				return report.JSON(a.Stdout, brief)
			}
			report.Brief(a.Stdout, brief)
			return nil
		},
	}
	cmd.Flags().StringVar(&addr.Loop, "loop", "", "loop id of the step")
	cmd.Flags().StringVar(&addr.Step, "step", "", "step id")
	_ = cmd.MarkFlagRequired("loop")
	_ = cmd.MarkFlagRequired("step")
	return cmd
}

func (a App) gateCmd(opts *options) *cobra.Command {
	var addr factory.Address
	cmd := &cobra.Command{
		Use:   "gate",
		Short: "Run the checks attached to one gate",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			if !s.factory.Has(addr) {
				return fmt.Errorf("this factory has no gate %s", addr)
			}
			result := gate.Run(cmd.Context(), s.workspace, gate.Resolve(addr, s.packages), a.runners(opts))
			if opts.json {
				if err := report.JSON(a.Stdout, result); err != nil {
					return err
				}
			} else {
				report.Text(a.Stdout, result)
			}
			return verdict(result)
		},
	}
	cmd.Flags().StringVar(&addr.Loop, "loop", "", "loop id of the gate")
	cmd.Flags().StringVar(&addr.Step, "step", "", "step id of the gate")
	_ = cmd.MarkFlagRequired("loop")
	_ = cmd.MarkFlagRequired("step")
	return cmd
}

func (a App) runCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Run every gate in factory order, stopping after the first that fails",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			runners := a.runners(opts)
			results := []gate.Result{}
			var stopped error
			for _, addr := range s.factory.Walk() {
				result := gate.Run(cmd.Context(), s.workspace, gate.Resolve(addr, s.packages), runners)
				results = append(results, result)
				if !opts.json {
					report.Text(a.Stdout, result)
				}
				if stopped = verdict(result); stopped != nil {
					break
				}
			}
			if opts.json {
				if err := report.JSON(a.Stdout, results); err != nil {
					return err
				}
			}
			return stopped
		},
	}
}

// verdict turns a gate result into the error that sets the exit code: none
// for a gate that passed.
func verdict(result gate.Result) error {
	switch result.Status {
	case gate.StatusPass:
		return nil
	case gate.StatusPending:
		return errGatePending
	default:
		return errGateFailed
	}
}
