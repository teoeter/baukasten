// Package runner runs a change through the factory. For every step it starts
// an agent with the step brief, runs the step's gate and, when the gate
// fails, sends the findings back to the work.
//
// One rule covers both levels of iteration: a failed gate sends its findings
// back to the work of its step, and the work is repeated up to the step's
// attempt limit. The work of a plain step is one agent session. The work of a
// step that runs a loop is that loop.
package runner

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"software-factory-components/internal/agent"
	"software-factory-components/internal/apm"
	"software-factory-components/internal/factory"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/guard"
	"software-factory-components/internal/journal"
	"software-factory-components/internal/prompt"
	"software-factory-components/internal/report"
	"software-factory-components/internal/runcfg"
	"software-factory-components/internal/step"
)

// Runner holds what a run needs: the factory, its installed packages, the
// settings, and the programs that do the work and judge it.
type Runner struct {
	Workspace string
	Factory   *factory.Factory
	Packages  []apm.Package
	Config    *runcfg.Config
	Agent     agent.Agent
	Runners   gate.Runners
	// Protected are the workspace paths no agent may change.
	Protected []string
	// Log receives one line per event, for the person watching the run.
	Log io.Writer
}

// Options narrow a run to a part of the factory.
type Options struct {
	// From starts a new run at this step. Earlier steps are skipped: their
	// work is not done and their gates do not run.
	From *factory.Address
	// Until stops the run after the gate of this step passed.
	Until *factory.Address
}

// Run moves run through the factory until it completes, fails, waits for an
// approval or reaches Options.Until. The outcome is run.Status. The returned
// error is for problems of the host itself: a brief that cannot be resolved
// or a record that cannot be written.
//
// Run continues a run that was started before. Steps that passed are not
// repeated, and every other step gets a fresh attempt count. A step whose
// work was already done starts with its gate, because a person may have
// given an approval or repaired a file in the meantime.
func (r *Runner) Run(ctx context.Context, run *journal.Run, opts Options) error {
	e := &execution{Runner: r, ctx: ctx, run: run, until: opts.Until}

	if opts.From != nil {
		if err := e.skipBefore(*opts.From); err != nil {
			return err
		}
	}
	for _, s := range run.Steps {
		if s.Status != journal.StepPassed && s.Status != journal.StepSkipped {
			s.Status, s.Attempts = journal.StepTodo, 0
		}
	}
	run.Status, run.Reason, run.Message = journal.Running, "", ""
	if err := e.save(); err != nil {
		return err
	}

	done, err := e.loop(r.Factory.Entry, "")
	if err != nil {
		return err
	}
	if done {
		run.Status = journal.Completed
	}
	return e.save()
}

// execution is one call of Run.
type execution struct {
	*Runner
	ctx   context.Context
	run   *journal.Run
	until *factory.Address
}

// loop runs the steps of a loop in order. rework is the report of the gate
// that sent the loop back to work, or empty on its first pass. It reports
// whether every step passed; when not, the run's status says why.
func (e *execution) loop(loopID, rework string) (bool, error) {
	for _, def := range e.Factory.Loops[loopID].Steps {
		ok, err := e.step(factory.Address{Loop: loopID, Step: def.ID}, def, rework)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// step does the work of one step and runs its gate, again and again until
// the gate passes or the attempts are used up.
func (e *execution) step(addr factory.Address, def factory.Step, rework string) (bool, error) {
	st := e.run.Step(addr)
	if st == nil {
		return false, fmt.Errorf("run %s has no record of step %s: it was started with a different factory", e.run.ID, addr)
	}
	if st.Status == journal.StepPassed || st.Status == journal.StepSkipped {
		return true, nil
	}

	settings := e.Config.For(addr)
	plan := gate.Resolve(addr, e.Packages)
	findings := "" // why the previous attempt did not pass
	hasWork := true

	for {
		if e.ctx.Err() != nil {
			e.run.Status, e.run.Message = journal.Stopped, "interrupted at step "+addr.String()
			return false, e.save()
		}

		attempt := e.attempt(addr)

		if !st.WorkDone {
			if st.Attempts >= settings.MaxAttempts {
				// The work was done, only not well enough. A resumed run
				// starts with the gate, in case a person repaired the result.
				st.WorkDone = true
				return false, e.fail(st, journal.ReasonGate, fmt.Sprintf("step %s did not pass its gate in %d attempt(s)", addr, settings.MaxAttempts))
			}

			if def.Loop != "" {
				st.Attempts++
				if st.Attempts > 1 {
					e.logf("loop %s: pass %d of %d, sent back by gate %s", def.Loop, st.Attempts, settings.MaxAttempts, addr)
					e.restart(def.Loop)
				}
				ok, err := e.loop(def.Loop, cmp.Or(findings, rework))
				if err != nil || !ok {
					return false, err
				}
				st.WorkDone = true
				// The loop's steps recorded their attempts in the meantime;
				// this step's gate comes after them.
				attempt = e.attempt(addr)
			} else {
				outcome, err := e.work(addr, def, st, settings, plan, &attempt, rework, findings)
				if err != nil {
					return false, err
				}
				switch outcome {
				case halted:
					return false, nil
				case retry:
					findings = "The previous agent session ended before it finished its work: " + attempt.Agent.Error
					continue
				case nothing:
					hasWork = false
				}
				st.WorkDone = true
			}
		}
		attempt.Attempt = st.Attempts

		result := gate.Run(e.ctx, e.Workspace, plan, e.Runners)
		if e.ctx.Err() != nil {
			// The checks were cut off, so their verdict says nothing.
			e.run.Status, e.run.Message = journal.Stopped, "interrupted at gate "+addr.String()
			return false, e.save()
		}
		attempt.Gate = &result
		var text strings.Builder
		report.Text(&text, result)
		fmt.Fprint(e.Log, text.String())
		if raw, err := json.MarshalIndent(result, "", "  "); err == nil {
			if err := e.run.WriteFile(attempt.Dir+"/gate.json", string(raw)+"\n"); err != nil {
				return false, err
			}
		}
		e.run.Attempts = append(e.run.Attempts, attempt)

		switch result.Status {
		case gate.StatusPass:
			st.Status = journal.StepPassed
			if e.until != nil && *e.until == addr {
				e.run.Status, e.run.Message = journal.Stopped, "stopped after step "+addr.String()+", as asked"
				return false, e.save()
			}
			return true, e.save()

		case gate.StatusPending:
			st.Status = journal.StepAwaiting
			e.run.Status = journal.Awaiting
			e.run.Message = fmt.Sprintf("gate %s waits for approval: run `factory approve`, then `factory produce --resume %s`", addr, e.run.ID)
			return false, e.save()
		}

		// The gate failed: the findings go back to the work.
		if !hasWork {
			return false, e.fail(st, journal.ReasonGate, fmt.Sprintf("gate %s failed and no installed package gives guidance to this step, so no agent can repair it", addr))
		}
		st.WorkDone, st.Report = false, ""
		findings = text.String()
		if err := e.save(); err != nil {
			return false, err
		}
	}
}

// attempt starts the record of the next thing that happens at addr. Records
// are numbered in the order they happen, across all steps.
func (e *execution) attempt(addr factory.Address) journal.Attempt {
	seq := len(e.run.Attempts) + 1
	return journal.Attempt{Seq: seq, Loop: addr.Loop, Step: addr.Step, Dir: fmt.Sprintf("%03d-%s-%s", seq, addr.Loop, addr.Step)}
}

// What an attempt at a plain step's work led to.
type workOutcome int

const (
	done    workOutcome = iota // the agent finished; run the gate
	nothing                    // the step has no guidance, so there is no work; run the gate
	retry                      // the agent session failed; try again
	halted                     // the run cannot go on; its status says why
)

// work starts one agent session for a plain step. A step without guidance
// has no work: the factory ships no features of its own, so no agent starts.
func (e *execution) work(addr factory.Address, def factory.Step, st *journal.Step, settings runcfg.Settings, plan gate.Plan, attempt *journal.Attempt, rework, findings string) (workOutcome, error) {
	brief, err := step.Resolve(e.Factory, e.Workspace, e.Packages, addr)
	if err != nil {
		return halted, err
	}
	if len(brief.Instructions)+len(brief.Skills) == 0 {
		e.logf("step %s: no guidance installed, no agent started", addr)
		return nothing, nil
	}

	budget := settings.BudgetUSD
	if limit := e.Config.BudgetUSD; limit > 0 {
		left := limit - e.run.CostUSD
		if left <= 0 {
			return halted, e.fail(st, journal.ReasonBudget, fmt.Sprintf("the run's budget of $%.2f is used up ($%.2f spent) before step %s", limit, e.run.CostUSD, addr))
		}
		if budget == 0 || left < budget {
			budget = left
		}
	}

	st.Attempts++
	in := prompt.Input{
		Addr:        addr,
		Description: def.Description,
		Request:     e.run.Request,
		Brief:       brief,
		Plan:        plan,
		Protected:   e.Protected,
		Tools:       settings.Tools,
		Attempt:     st.Attempts,
		MaxAttempts: settings.MaxAttempts,
		Reports:     e.reports(addr),
		Findings:    findings,
		Rework:      rework,
	}
	task := agent.Task{
		Workspace: e.Workspace,
		System:    prompt.System(in),
		Prompt:    prompt.Task(in),
		Model:     settings.Model,
		Tools:     settings.Tools,
		Protected: e.Protected,
		BudgetUSD: budget,
		Timeout:   settings.Timeout,
	}
	if err := e.run.WriteFile(attempt.Dir+"/system.md", task.System); err != nil {
		return halted, err
	}
	if err := e.run.WriteFile(attempt.Dir+"/task.md", task.Prompt); err != nil {
		return halted, err
	}
	if err := e.save(); err != nil {
		return halted, err
	}

	// Nothing of the host may write below the protected paths between the
	// two snapshots: a difference is then the agent's doing.
	before, err := guard.Take(e.Workspace, e.Protected)
	if err != nil {
		return halted, err
	}
	e.logf("step %s: agent started, attempt %d of %d", addr, st.Attempts, settings.MaxAttempts)
	result, agentErr := e.Agent.Run(e.ctx, task)
	after, err := guard.Take(e.Workspace, e.Protected)
	if err != nil {
		return halted, err
	}

	attempt.Attempt = st.Attempts
	attempt.Agent = &journal.AgentRecord{
		SessionID:  result.SessionID,
		CostUSD:    result.CostUSD,
		Turns:      result.Turns,
		Denied:     result.Denied,
		DurationMS: result.Duration.Milliseconds(),
	}
	e.run.CostUSD += result.CostUSD
	if err := e.run.WriteFile(attempt.Dir+"/report.md", result.Report); err != nil {
		return halted, err
	}

	if changed := guard.Diff(before, after); len(changed) > 0 {
		e.run.Attempts = append(e.run.Attempts, *attempt)
		return halted, e.fail(st, journal.ReasonIntegrity, fmt.Sprintf("the agent of step %s changed protected files: %s. Restore them, for example with `apm install`, before you trust a gate again", addr, strings.Join(changed, ", ")))
	}

	if agentErr != nil {
		attempt.Agent.Error = agentErr.Error()
		e.run.Attempts = append(e.run.Attempts, *attempt)
		e.logf("step %s: agent failed: %v", addr, agentErr)
		if e.ctx.Err() != nil {
			e.run.Status, e.run.Message = journal.Stopped, "interrupted at step "+addr.String()
			return halted, e.save()
		}
		return retry, e.save()
	}

	e.logf("step %s: agent finished: %d turn(s), $%.2f, %s", addr, result.Turns, result.CostUSD, result.Duration.Round(time.Second))
	if n := len(result.Denied); n > 0 {
		e.logf("step %s: %d tool call(s) outside the step's tools were refused; run.json names them", addr, n)
	}
	st.Report = result.Report
	return done, nil
}

// reports collects the reports of the steps that passed, for the agent of
// the step at addr.
func (e *execution) reports(addr factory.Address) []prompt.Report {
	var reports []prompt.Report
	for _, s := range e.run.Steps {
		if s.Status == journal.StepPassed && s.Report != "" && s.Address() != addr {
			reports = append(reports, prompt.Report{Step: s.Address().String(), Text: s.Report})
		}
	}
	return reports
}

// restart puts every step of a loop, and of the loops it runs, back to the
// start, so the loop can run again. What happened stays in the run's
// attempts.
func (e *execution) restart(loopID string) {
	for _, def := range e.Factory.Loops[loopID].Steps {
		if def.Loop != "" {
			e.restart(def.Loop)
		}
		if st := e.run.Step(factory.Address{Loop: loopID, Step: def.ID}); st != nil {
			*st = journal.Step{Loop: st.Loop, Step: st.Step, Status: journal.StepTodo}
		}
	}
}

// skipBefore marks every step that comes before from as skipped. A step
// that runs a loop starts with that loop, so its loop's steps are kept.
func (e *execution) skipBefore(from factory.Address) error {
	walk := e.Factory.Walk()
	at := slices.Index(walk, from)
	if at < 0 {
		return fmt.Errorf("this factory has no step %s", from)
	}
	start := at - e.gatesInside(from)
	for _, addr := range walk[:start] {
		if st := e.run.Step(addr); st != nil {
			st.Status = journal.StepSkipped
		}
	}
	return nil
}

// gatesInside counts the gates of the loop the step at addr runs, nested
// loops included. They come right before the step's own gate in walk order.
func (e *execution) gatesInside(addr factory.Address) int {
	for _, def := range e.Factory.Loops[addr.Loop].Steps {
		if def.ID != addr.Step || def.Loop == "" {
			continue
		}
		n := 0
		for _, inner := range e.Factory.Loops[def.Loop].Steps {
			n += 1 + e.gatesInside(factory.Address{Loop: def.Loop, Step: inner.ID})
		}
		return n
	}
	return 0
}

func (e *execution) fail(st *journal.Step, reason, message string) error {
	st.Status = journal.StepFailed
	e.run.Status, e.run.Reason, e.run.Message = journal.Failed, reason, message
	e.logf("run failed: %s", message)
	return e.save()
}

func (e *execution) save() error {
	e.run.UpdatedAt = time.Now().UTC()
	return e.run.Save()
}

func (e *execution) logf(format string, args ...any) {
	fmt.Fprintf(e.Log, format+"\n", args...)
}
