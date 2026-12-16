// Package report prints plans, step briefs and gate results for people and
// for machines.
package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"software-factory-components/internal/check"
	"software-factory-components/internal/contract"
	"software-factory-components/internal/gate"
	"software-factory-components/internal/step"
)

// Text prints one gate result: the verdict, then each check with its findings.
func Text(w io.Writer, r gate.Result) {
	fmt.Fprintf(w, "gate %s/%s: %s\n", r.Loop, r.Step, strings.ToUpper(r.Status))
	if len(r.Checks) == 0 {
		fmt.Fprintln(w, "  no checks attached")
		return
	}
	for _, c := range r.Checks {
		line := fmt.Sprintf("  %-7s %s/%s (%s, %s)", c.Status, c.Package, c.Check, c.Type, c.OnFail)
		if c.Score != nil {
			line += fmt.Sprintf(" score %.2f", *c.Score)
		}
		fmt.Fprintln(w, line)
		if c.Error != "" {
			fmt.Fprintf(w, "          %s\n", c.Error)
		}
		for _, f := range c.Findings {
			fmt.Fprintf(w, "          %s\n", finding(f))
		}
	}
}

func finding(f check.Finding) string {
	var b strings.Builder
	if f.Artifact != "" {
		b.WriteString(f.Artifact)
		if f.Line > 0 {
			fmt.Fprintf(&b, ":%d", f.Line)
		}
		b.WriteString(" ")
	}
	if label := cmp.Or(f.Rule, f.Criterion); label != "" {
		fmt.Fprintf(&b, "[%s] ", label)
	}
	b.WriteString(f.Message)
	return b.String()
}

// Plan prints what installed packages attach to one step: what the step
// loads before its work, then the checks at its gate in run order.
func Plan(w io.Writer, b *step.Brief, p gate.Plan) {
	fmt.Fprintln(w, p.Address)
	for _, e := range b.Instructions {
		fmt.Fprintf(w, "  loads instruction %s/%s\n", e.Package, e.Name)
	}
	for _, e := range b.Skills {
		fmt.Fprintf(w, "  loads skill %s/%s\n", e.Package, e.Name)
	}
	if len(p.Checks) == 0 {
		fmt.Fprintln(w, "  no checks attached")
		return
	}
	for i, c := range p.Checks {
		fmt.Fprintf(w, "  %d. %s/%s  %s  %s  %s\n", i+1, c.Package, c.ID, c.Check.Type, c.OnFail, how(c))
	}
}

// how describes what running the check does: the validator's command, the
// judge's rubric or the sign-off of a person.
func how(c gate.PlannedCheck) string {
	if c.Check.Type == contract.TypeApproval {
		return "sign-off by a person"
	}
	if c.Check.Type == contract.TypeJudge && c.Check.Judge != nil {
		return "rubric " + c.Check.Judge.Rubric
	}
	if c.Check.Run != nil {
		return strings.Join(c.Check.Run.Exec, " ")
	}
	return ""
}

type planCheckView struct {
	Package string `json:"package"`
	Check   string `json:"check"`
	Type    string `json:"type"`
	OnFail  string `json:"on_fail"`
	How     string `json:"how"`
}

type primitiveView struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	Path    string `json:"path"`
}

type planView struct {
	Loop         string          `json:"loop"`
	Step         string          `json:"step"`
	Instructions []primitiveView `json:"instructions"`
	Skills       []primitiveView `json:"skills"`
	Checks       []planCheckView `json:"checks"`
}

// PlanView converts one step's brief and gate plan to the shape printed by
// --json. It names what the step loads without the content.
func PlanView(b *step.Brief, p gate.Plan) any {
	view := planView{
		Loop:         p.Address.Loop,
		Step:         p.Address.Step,
		Instructions: primitives(b.Instructions),
		Skills:       primitives(b.Skills),
		Checks:       []planCheckView{},
	}
	for _, c := range p.Checks {
		view.Checks = append(view.Checks, planCheckView{Package: c.Package, Check: c.ID, Type: c.Check.Type, OnFail: c.OnFail, How: how(c)})
	}
	return view
}

func primitives(entries []step.Entry) []primitiveView {
	views := make([]primitiveView, 0, len(entries))
	for _, e := range entries {
		views = append(views, primitiveView{Package: e.Package, Name: e.Name, Path: e.Path})
	}
	return views
}

// Brief prints a step brief: every instruction, then every skill, each under
// a heading that names its package and path, followed by its content.
func Brief(w io.Writer, b *step.Brief) {
	if len(b.Instructions)+len(b.Skills) == 0 {
		fmt.Fprintf(w, "step %s/%s: no skills or instructions\n", b.Loop, b.Step)
		return
	}
	fmt.Fprintf(w, "step %s/%s: %d instruction(s), %d skill(s)\n", b.Loop, b.Step, len(b.Instructions), len(b.Skills))
	for _, e := range b.Instructions {
		primitive(w, "instruction", e)
	}
	for _, e := range b.Skills {
		primitive(w, "skill", e)
	}
}

func primitive(w io.Writer, kind string, e step.Entry) {
	fmt.Fprintf(w, "\n=== %s %s/%s (%s)\n%s\n", kind, e.Package, e.Name, e.Path, strings.TrimRight(e.Content, "\n"))
}

// JSON prints v as indented JSON.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
