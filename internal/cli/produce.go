package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	agentcli "software-factory-components/internal/agent/claudecli"
	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/guard"
	"software-factory-components/internal/journal"
	"software-factory-components/internal/report"
	"software-factory-components/internal/runcfg"
	"software-factory-components/internal/runner"
)

// latest is what --resume takes in place of a run id to mean the newest run.
const latest = "latest"

func (a App) produceCmd(opts *options) *cobra.Command {
	var requestFile, resume, from, until string
	cmd := &cobra.Command{
		Use:   "produce [request]",
		Short: "Run a change through the factory: an agent does the work of each step and the step's gate checks it",
		Long: "Run a change through the factory. For every step that installed packages give guidance to, an agent\n" +
			"does the work; then the step's gate runs. A failed gate sends its findings back to the agent.\n\n" +
			"Exit codes: 0 completed or stopped as asked, 1 failed, 2 configuration error, 3 waiting for approval.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			a.warn(s)
			cfg, err := runcfg.Load(inWorkspace(s.workspace, opts.runnerFile), s.factory)
			if err != nil {
				return err
			}
			fromAddr, err := address(s.factory, "from", from)
			if err != nil {
				return err
			}
			untilAddr, err := address(s.factory, "until", until)
			if err != nil {
				return err
			}

			var run *journal.Run
			if resume != "" {
				if len(args) > 0 || requestFile != "" || from != "" {
					return errors.New("--resume continues a run: it takes no request and no --from")
				}
				if run, err = loadRun(s.workspace, resume); err != nil {
					return err
				}
				if run.Status == journal.Completed {
					return fmt.Errorf("run %s is completed: there is nothing to resume", run.ID)
				}
			} else {
				request, err := request(args, requestFile)
				if err != nil {
					return err
				}
				if run, err = journal.Create(s.workspace, request, s.factory.Walk(), time.Now()); err != nil {
					return err
				}
			}

			// With --json the report on stdout must stay parseable, so the
			// progress lines go to stderr.
			progress := a.Stdout
			if opts.json {
				progress = a.Stderr
			}
			fmt.Fprintf(progress, "run %s\n", run.ID)

			worker := a.Agent
			if worker == nil {
				worker = agentcli.Agent{}
			}
			r := &runner.Runner{
				Workspace: s.workspace,
				Factory:   s.factory,
				Packages:  s.packages,
				Config:    cfg,
				Agent:     worker,
				Runners:   a.runners(opts),
				Protected: protected(s.workspace, opts),
				Log:       progress,
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			if err := r.Run(ctx, run, runner.Options{From: fromAddr, Until: untilAddr}); err != nil {
				return err
			}

			if opts.json {
				if err := report.JSON(a.Stdout, run); err != nil {
					return err
				}
			} else {
				fmt.Fprintln(a.Stdout)
				report.Run(a.Stdout, run)
			}
			switch run.Status {
			case journal.Failed:
				return errGateFailed
			case journal.Awaiting:
				return errGatePending
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&requestFile, "request-file", "", "read the change request from this file")
	cmd.Flags().StringVar(&resume, "resume", "", "continue the run with this id, or `latest`")
	cmd.Flags().StringVar(&from, "from", "", "start at this step, as loop/step; earlier steps are skipped")
	cmd.Flags().StringVar(&until, "until", "", "stop after the gate of this step passed, as loop/step")
	return cmd
}

func (a App) approveCmd(opts *options) *cobra.Command {
	var addr factory.Address
	var only, reason, by string
	var reject bool
	cmd := &cobra.Command{
		Use:   "approve",
		Short: "Record a person's approval, or rejection, for the approval checks of one gate",
		Long: "Record a person's decision for the approval checks of one gate. Without --loop and --step it is the\n" +
			"gate that the latest run waits at. The decision covers the files as they are now: when they change,\n" +
			"the gate asks again. A rejection needs a --reason, which goes back to the step's agent as a finding.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, err := load(opts)
			if err != nil {
				return err
			}
			if reject && strings.TrimSpace(reason) == "" {
				return errors.New("--reject needs a --reason: it is what the step's agent is told to repair")
			}

			var waiting *journal.Run
			switch {
			case addr.Loop == "" && addr.Step == "":
				if waiting, err = journal.Latest(s.workspace); err != nil {
					return err
				}
				at := slices.IndexFunc(waiting.Steps, func(st *journal.Step) bool { return st.Status == journal.StepAwaiting })
				if at < 0 {
					return fmt.Errorf("run %s does not wait for an approval: name the gate with --loop and --step", waiting.ID)
				}
				addr = waiting.Steps[at].Address()
			case addr.Loop == "" || addr.Step == "":
				return errors.New("name the gate with both --loop and --step")
			}
			if !s.factory.Has(addr) {
				return fmt.Errorf("this factory has no gate %s", addr)
			}

			decision, verb := check.Approved, "approved"
			if reject {
				decision, verb = check.Rejected, "rejected"
			}
			recorded := 0
			for _, pc := range gate.Resolve(addr, s.packages).Checks {
				name := pc.Package + "/" + pc.ID
				if pc.Check.Type != contract.TypeApproval || (only != "" && only != name) {
					continue
				}
				artifacts, err := gate.Artifacts(s.workspace, pc.Check.Artifacts)
				if err != nil {
					return err
				}
				if len(artifacts) == 0 {
					return fmt.Errorf("%s has nothing to decide on: no file matches %s", name, strings.Join(pc.Check.Artifacts, ", "))
				}
				digest, err := check.ArtifactDigest(s.workspace, artifacts)
				if err != nil {
					return err
				}
				decided := check.Approval{Decision: decision, Digest: digest, By: by, At: time.Now().UTC(), Reason: reason}
				if err := check.SaveApproval(s.workspace, addr.Loop, addr.Step, pc.Package, pc.ID, decided); err != nil {
					return err
				}
				fmt.Fprintf(a.Stdout, "%s %s at gate %s for %s: %d file(s)\n", verb, name, addr, by, len(artifacts))
				recorded++
			}
			if recorded == 0 {
				if only != "" {
					return fmt.Errorf("gate %s has no approval check %s", addr, only)
				}
				return fmt.Errorf("gate %s has no approval check", addr)
			}
			if waiting != nil {
				fmt.Fprintf(a.Stdout, "continue with: factory produce --resume %s\n", waiting.ID)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&addr.Loop, "loop", "", "loop id of the gate")
	cmd.Flags().StringVar(&addr.Step, "step", "", "step id of the gate")
	cmd.Flags().StringVar(&only, "check", "", "decide this check only, as package/check")
	cmd.Flags().BoolVar(&reject, "reject", false, "record a rejection instead of an approval")
	cmd.Flags().StringVar(&reason, "reason", "", "why; required with --reject")
	cmd.Flags().StringVar(&by, "by", cmp.Or(os.Getenv("USER"), "unknown"), "who decides")
	return cmd
}

func (a App) statusCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "status [run-id]",
		Short: "Show where a run stands; without an id, the latest run",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			workspace, err := filepath.Abs(opts.workspace)
			if err != nil {
				return err
			}
			id := latest
			if len(args) == 1 {
				id = args[0]
			}
			run, err := loadRun(workspace, id)
			if err != nil {
				return err
			}
			if opts.json {
				return report.JSON(a.Stdout, run)
			}
			report.Run(a.Stdout, run)
			return nil
		},
	}
}

func loadRun(workspace, id string) (*journal.Run, error) {
	if id == latest {
		return journal.Latest(workspace)
	}
	return journal.Load(workspace, id)
}

// request takes the change request from the argument or from a file.
func request(args []string, file string) (string, error) {
	text := ""
	switch {
	case len(args) > 0 && file != "":
		return "", errors.New("give the request as an argument or with --request-file, not both")
	case len(args) > 0:
		text = args[0]
	case file == "-":
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		text = string(raw)
	case file != "":
		raw, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		text = string(raw)
	}
	if strings.TrimSpace(text) == "" {
		return "", errors.New("produce needs a change request: `factory produce \"<what to build>\"` or --request-file")
	}
	return strings.TrimSpace(text), nil
}

// address parses a loop/step flag. An empty value means the flag is not set.
func address(f *factory.Factory, flag, value string) (*factory.Address, error) {
	if value == "" {
		return nil, nil
	}
	loop, step, ok := strings.Cut(value, "/")
	addr := factory.Address{Loop: loop, Step: step}
	if !ok || !f.Has(addr) {
		return nil, fmt.Errorf("--%s %q is not a step of this factory; write it as loop/step", flag, value)
	}
	return &addr, nil
}

// protected is the list of paths no agent may change: the fixed list, plus
// the factory definition and the runner settings when they have other names.
func protected(workspace string, opts *options) []string {
	paths := slices.Clone(guard.Protected)
	for _, file := range []string{opts.factoryFile, opts.runnerFile} {
		rel, err := filepath.Rel(workspace, inWorkspace(workspace, file))
		if err != nil || !filepath.IsLocal(rel) {
			continue // outside the workspace, where the agent does not work
		}
		if rel = filepath.ToSlash(rel); !slices.Contains(paths, rel) {
			paths = append(paths, rel)
		}
	}
	return paths
}

func inWorkspace(workspace, file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(workspace, file)
}
