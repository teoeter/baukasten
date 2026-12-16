package specdoc

import (
	"reflect"
	"testing"
)

const useCase = `---
id: UC-001
title: "Place an order"
primary_actor: customer
---
# UC-001 Place an order

## Goal
The customer buys what is in the basket.

## Main flow
1. The customer confirms the basket.
2. The shop confirms the order.

## Postconditions
The order is recorded.
`

func TestParseReadsFrontMatterValuesAndLines(t *testing.T) {
	doc := Parse("specs/use-cases/UC-001-place-order.md", []byte(useCase))

	if !doc.HasFrontMatter {
		t.Fatal("HasFrontMatter = false, want true")
	}
	want := map[string]string{"id": "UC-001", "title": "Place an order", "primary_actor": "customer"}
	if !reflect.DeepEqual(doc.Meta, want) {
		t.Errorf("Meta = %v, want %v", doc.Meta, want)
	}
	if got := doc.MetaLine["title"]; got != 3 {
		t.Errorf("MetaLine[title] = %d, want 3", got)
	}
	if doc.Path != "specs/use-cases/UC-001-place-order.md" {
		t.Errorf("Path = %q", doc.Path)
	}
}

func TestParseWithoutFrontMatter(t *testing.T) {
	doc := Parse("x.md", []byte("# Title\n\ntext\n"))

	if doc.HasFrontMatter {
		t.Error("HasFrontMatter = true, want false")
	}
	if len(doc.Meta) != 0 {
		t.Errorf("Meta = %v, want empty", doc.Meta)
	}
}

func TestParseUnterminatedFrontMatterIsNotFrontMatter(t *testing.T) {
	doc := Parse("x.md", []byte("---\nid: UC-001\n# Title\n"))

	if doc.HasFrontMatter {
		t.Error("HasFrontMatter = true, want false")
	}
}

func TestParseCollectsHeadingsWithLineNumbers(t *testing.T) {
	doc := Parse("x.md", []byte(useCase))

	want := []Heading{
		{Level: 1, Text: "UC-001 Place an order", Line: 6},
		{Level: 2, Text: "Goal", Line: 8},
		{Level: 2, Text: "Main flow", Line: 11},
		{Level: 2, Text: "Postconditions", Line: 15},
	}
	if !reflect.DeepEqual(doc.Headings, want) {
		t.Errorf("Headings = %+v\nwant       %+v", doc.Headings, want)
	}
}

func TestParseIgnoresHeadingsInsideCodeFences(t *testing.T) {
	src := "# Real\n\n```\n## Not a heading\n```\n\n## Also real\n"

	doc := Parse("x.md", []byte(src))

	want := []Heading{{Level: 1, Text: "Real", Line: 1}, {Level: 2, Text: "Also real", Line: 7}}
	if !reflect.DeepEqual(doc.Headings, want) {
		t.Errorf("Headings = %+v, want %+v", doc.Headings, want)
	}
}

func TestSectionReturnsLinesUpToTheNextHeadingOfSameOrHigherLevel(t *testing.T) {
	doc := Parse("x.md", []byte(useCase))

	lines, start, ok := doc.Section("Main flow")

	if !ok {
		t.Fatal("ok = false, want true")
	}
	if start != 12 {
		t.Errorf("start = %d, want 12", start)
	}
	want := []string{"1. The customer confirms the basket.", "2. The shop confirms the order.", ""}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

func TestSectionMissing(t *testing.T) {
	doc := Parse("x.md", []byte(useCase))

	if _, _, ok := doc.Section("Preconditions"); ok {
		t.Error("ok = true for a section that does not exist")
	}
}

func TestParseDoesNotFlattenNestedFrontMatterKeys(t *testing.T) {
	doc := Parse("x.md", []byte("---\nmeta:\n  id: UC-001\ntitle: Place an order\n---\n"))

	want := map[string]string{"meta": "", "title": "Place an order"}
	if !reflect.DeepEqual(doc.Meta, want) {
		t.Errorf("Meta = %v, want %v", doc.Meta, want)
	}
}

func TestParseDropsATrailingCommentFromAnUnquotedValue(t *testing.T) {
	doc := Parse("x.md", []byte("---\nid: UC-001 # the first one\ntitle: \"Orders # and returns\"\n---\n"))

	want := map[string]string{"id": "UC-001", "title": "Orders # and returns"}
	if !reflect.DeepEqual(doc.Meta, want) {
		t.Errorf("Meta = %v, want %v", doc.Meta, want)
	}
}

func TestFencedReportsLinesInsideCodeFences(t *testing.T) {
	doc := Parse("x.md", []byte("# Real\n\n```\n1. inside\n```\n1. outside\n"))

	for line, want := range map[int]bool{1: false, 3: true, 4: true, 5: true, 6: false, 99: false} {
		if got := doc.Fenced(line); got != want {
			t.Errorf("Fenced(%d) = %v, want %v", line, got, want)
		}
	}
}
