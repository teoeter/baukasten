// Command use-case-tests checks that every use case is named in at least one
// test, so a reader can go from a requirement to the test that shows it.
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
	useCases, tests := usecase.Defined(req.Artifacts)
	tested, err := usecase.Named(req.Workspace, tests)
	if err != nil {
		return nil, err
	}

	var findings []protocol.Finding
	for _, id := range slices.Sorted(maps.Keys(useCases)) {
		if !tested[id] {
			findings = append(findings, protocol.Finding{
				Artifact: useCases[id],
				Rule:     "untested-use-case",
				Message:  fmt.Sprintf("%s is not named in any test under app/. Name it in a comment above the tests that show it.", id),
			})
		}
	}
	return findings, nil
}
