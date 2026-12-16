package main

import (
	"slices"
	"strings"
	"testing"

	"spec-as-code/internal/protocol"
	"spec-as-code/internal/specdoc"
)

const validPath = "specs/use-cases/UC-001-place-order.md"

const valid = `---
id: UC-001
title: Place an order
primary_actor: customer
---
# UC-001 Place an order

## Goal
The customer buys the items in the basket.

## Actors
- customer (primary)
- payment-provider

## Preconditions
- The basket holds at least one item.

## Main flow
1. The customer confirms the basket.
2. The shop confirms the order.

## Alternative flows
- 2a. Payment is declined: the shop asks for another payment method.

## Postconditions
- The order is recorded.

## Business rules
- BR-001
`

func run(path, src string) []protocol.Finding {
	return check([]*specdoc.Doc{specdoc.Parse(path, []byte(src))})
}

func rules(findings []protocol.Finding) []string {
	out := []string{}
	for _, f := range findings {
		out = append(out, f.Rule)
	}
	slices.Sort(out)
	return out
}

// replace fails the test when old is absent, so a typo cannot make a case pass vacuously.
func replace(t *testing.T, old, new string) string {
	t.Helper()
	if !strings.Contains(valid, old) {
		t.Fatalf("fixture does not contain %q", old)
	}
	return strings.Replace(valid, old, new, 1)
}

func TestAcceptsAUseCaseThatFollowsTheTemplate(t *testing.T) {
	if got := run(validPath, valid); len(got) != 0 {
		t.Errorf("findings = %+v, want none", got)
	}
}

func TestAlternativeFlowsSectionIsOptional(t *testing.T) {
	src := replace(t, "## Alternative flows\n- 2a. Payment is declined: the shop asks for another payment method.\n\n", "")

	if got := run(validPath, src); len(got) != 0 {
		t.Errorf("findings = %+v, want none", got)
	}
}

func TestReportsEachTemplateViolation(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		src      func(t *testing.T) string
		wantRule string
		wantLine int
		wantText string
	}{
		{
			name: "no front matter",
			src: func(t *testing.T) string {
				return replace(t, "---\nid: UC-001\ntitle: Place an order\nprimary_actor: customer\n---\n", "")
			},
			wantRule: "front-matter-missing",
			wantLine: 1,
		},
		{
			name:     "id in the wrong format",
			src:      func(t *testing.T) string { return replace(t, "id: UC-001", "id: UC-1") },
			wantRule: "id-format",
			wantLine: 2,
			wantText: "UC-1",
		},
		{
			name:     "id absent",
			src:      func(t *testing.T) string { return replace(t, "id: UC-001\n", "") },
			wantRule: "id-format",
		},
		{
			name:     "file name does not start with the id",
			path:     "specs/use-cases/UC-002-place-order.md",
			src:      func(t *testing.T) string { return valid },
			wantRule: "id-filename",
			wantLine: 2,
		},
		{
			name:     "title absent",
			src:      func(t *testing.T) string { return replace(t, "title: Place an order\n", "") },
			wantRule: "title-missing",
		},
		{
			name:     "primary actor empty",
			src:      func(t *testing.T) string { return replace(t, "primary_actor: customer", "primary_actor:") },
			wantRule: "primary-actor-missing",
			wantLine: 4,
		},
		{
			name:     "first heading does not start with the id",
			src:      func(t *testing.T) string { return replace(t, "# UC-001 Place an order", "# Place an order") },
			wantRule: "h1-id",
			wantLine: 6,
		},
		{
			name:     "required section absent",
			src:      func(t *testing.T) string { return replace(t, "## Postconditions\n- The order is recorded.\n\n", "") },
			wantRule: "missing-section",
			wantText: "Postconditions",
		},
		{
			name: "required sections out of order",
			src: func(t *testing.T) string {
				without := replace(t, "## Preconditions\n- The basket holds at least one item.\n\n", "")
				return strings.Replace(without, "## Postconditions", "## Preconditions\n- The basket holds at least one item.\n\n## Postconditions", 1)
			},
			wantRule: "section-order",
			wantText: "Preconditions",
		},
		{
			name: "main flow without numbered steps",
			src: func(t *testing.T) string {
				return replace(t, "1. The customer confirms the basket.\n2. The shop confirms the order.\n", "- The customer confirms the basket.\n")
			},
			wantRule: "main-flow-empty",
			wantLine: 19,
		},
		{
			name: "numbered lines only inside a code fence",
			src: func(t *testing.T) string {
				return replace(t, "1. The customer confirms the basket.\n2. The shop confirms the order.\n", "```\n1. The customer confirms the basket.\n```\n")
			},
			wantRule: "main-flow-empty",
			wantLine: 19,
		},
		{
			name: "alternative flows before the main flow",
			src: func(t *testing.T) string {
				alt := "## Alternative flows\n- 2a. Payment is declined: the shop asks for another payment method.\n\n"
				without := replace(t, alt, "")
				return strings.Replace(without, "## Main flow", alt+"## Main flow", 1)
			},
			wantRule: "section-order",
			wantLine: 18,
			wantText: "Alternative flows",
		},
		{
			name: "alternative flows after the postconditions",
			src: func(t *testing.T) string {
				alt := "## Alternative flows\n- 2a. Payment is declined: the shop asks for another payment method.\n\n"
				without := replace(t, alt, "")
				return strings.Replace(without, "## Business rules", alt+"## Business rules", 1)
			},
			wantRule: "section-order",
			wantText: "Alternative flows",
		},
		{
			name:     "a second first-level heading",
			src:      func(t *testing.T) string { return valid + "\n# Notes\n" },
			wantRule: "h1-extra",
			wantLine: 31,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.path
			if path == "" {
				path = validPath
			}

			got := run(path, tc.src(t))

			if len(got) != 1 {
				t.Fatalf("findings = %+v, want exactly one with rule %s", got, tc.wantRule)
			}
			f := got[0]
			if f.Rule != tc.wantRule {
				t.Errorf("rule = %s, want %s", f.Rule, tc.wantRule)
			}
			if f.Artifact != path {
				t.Errorf("artifact = %s, want %s", f.Artifact, path)
			}
			if tc.wantLine != 0 && f.Line != tc.wantLine {
				t.Errorf("line = %d, want %d", f.Line, tc.wantLine)
			}
			if !strings.Contains(f.Message, tc.wantText) {
				t.Errorf("message %q does not mention %q", f.Message, tc.wantText)
			}
		})
	}
}

func TestChecksEveryArtifactIndependently(t *testing.T) {
	good := specdoc.Parse(validPath, []byte(valid))
	bad := specdoc.Parse("specs/use-cases/UC-002-cancel-order.md", []byte("# Cancel an order\n"))

	got := check([]*specdoc.Doc{good, bad})

	for _, f := range got {
		if f.Artifact != bad.Path {
			t.Errorf("finding on %s, want findings only on %s", f.Artifact, bad.Path)
		}
	}
	if !slices.Contains(rules(got), "front-matter-missing") {
		t.Errorf("rules = %v, want front-matter-missing among them", rules(got))
	}
}
