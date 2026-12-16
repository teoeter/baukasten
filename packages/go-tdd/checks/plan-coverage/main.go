// Command plan-coverage checks that every use case is named in at least one
// plan, so nothing that was specified is left unplanned.
package main

import (
	"fmt"
	"maps"
	"slices"

	"go-tdd/internal/protocol"
	"go-tdd/internal/usecase"
)

func main() { protocol.Main(check) }

func check(req protocol.Request) ([]protocol.Finding, error) {
	useCases, plans := usecase.Defined(req.Artifacts)
	if len(plans) == 0 {
		return []protocol.Finding{{Rule: "no-plan", Message: "There is no plan: write one as plans/PLAN-<nnn>-<slug>.md."}}, nil
	}
	planned, err := usecase.Named(req.Workspace, plans)
	if err != nil {
		return nil, err
	}

	var findings []protocol.Finding
	for _, id := range slices.Sorted(maps.Keys(useCases)) {
		if !planned[id] {
			findings = append(findings, protocol.Finding{
				Artifact: useCases[id],
				Rule:     "unplanned-use-case",
				Message:  fmt.Sprintf("%s is not named in any plan under plans/.", id),
			})
		}
	}
	return findings, nil
}
