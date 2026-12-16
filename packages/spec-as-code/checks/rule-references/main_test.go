package main

import (
	"strings"
	"testing"

	"spec-as-code/internal/specdoc"
)

func useCase(cited ...string) *specdoc.Doc {
	src := "---\nid: UC-001\ntitle: Place an order\nprimary_actor: customer\n---\n# UC-001 Place an order\n\n## Business rules\n"
	for _, id := range cited {
		src += "- " + id + "\n"
	}
	return specdoc.Parse("specs/use-cases/UC-001-place-order.md", []byte(src))
}

func rule(file, id string) *specdoc.Doc {
	src := "---\nid: " + id + "\ntitle: A rule\n---\n# " + id + " A rule\n\n## Statement\nSee also BR-777.\n"
	return specdoc.Parse("specs/business-rules/"+file, []byte(src))
}

func TestAcceptsUseCasesWhoseCitedRulesAllExist(t *testing.T) {
	docs := []*specdoc.Doc{
		useCase("BR-001", "BR-002"),
		rule("BR-001-minimum-order-value.md", "BR-001"),
		rule("BR-002-payment-before-dispatch.md", "BR-002"),
	}

	if got := check(docs); len(got) != 0 {
		t.Errorf("findings = %+v, want none", got)
	}
}

func TestReportsARuleThatIsCitedButNotDefined(t *testing.T) {
	docs := []*specdoc.Doc{
		useCase("BR-001", "BR-009"),
		rule("BR-001-minimum-order-value.md", "BR-001"),
	}

	got := check(docs)

	if len(got) != 1 {
		t.Fatalf("findings = %+v, want exactly one", got)
	}
	f := got[0]
	if f.Rule != "unknown-rule" || f.Artifact != "specs/use-cases/UC-001-place-order.md" || f.Line != 10 {
		t.Errorf("finding = %+v, want unknown-rule on the use case at line 10", f)
	}
	if !strings.Contains(f.Message, "BR-009") {
		t.Errorf("message %q does not name BR-009", f.Message)
	}
}

func TestIgnoresRuleIdsMentionedInsideRuleFiles(t *testing.T) {
	// rule() mentions BR-777 in its body; only use cases are held to their citations.
	docs := []*specdoc.Doc{useCase("BR-001"), rule("BR-001-minimum-order-value.md", "BR-001")}

	if got := check(docs); len(got) != 0 {
		t.Errorf("findings = %+v, want none", got)
	}
}

func TestReportsTwoRuleFilesWithTheSameId(t *testing.T) {
	docs := []*specdoc.Doc{
		rule("BR-001-minimum-order-value.md", "BR-001"),
		rule("BR-001-copy.md", "BR-001"),
	}

	got := check(docs)

	if len(got) != 1 || got[0].Rule != "duplicate-rule-id" || got[0].Artifact != "specs/business-rules/BR-001-copy.md" {
		t.Errorf("findings = %+v, want one duplicate-rule-id on the second file", got)
	}
}

func TestReportsABusinessRuleFileWithoutAValidId(t *testing.T) {
	docs := []*specdoc.Doc{rule("notes.md", "rule-one")}

	got := check(docs)

	if len(got) != 1 || got[0].Rule != "rule-id-format" {
		t.Errorf("findings = %+v, want one rule-id-format", got)
	}
}

func TestARuleIdOutsideBusinessRulesDoesNotDefineARule(t *testing.T) {
	stray := specdoc.Parse("specs/use-cases/stray.md", []byte("---\nid: BR-009\ntitle: A rule\n---\n# A rule\n"))
	docs := []*specdoc.Doc{useCase("BR-009"), stray}

	got := check(docs)

	found := false
	for _, f := range got {
		if f.Rule == "unknown-rule" && f.Artifact == "specs/use-cases/UC-001-place-order.md" {
			found = true
		}
	}
	if !found {
		t.Errorf("findings = %+v, want unknown-rule on the use case: a file outside business-rules/ defines no rule", got)
	}
}

func TestReportsACitationThatIsNotBRAndThreeDigits(t *testing.T) {
	for _, cited := range []string{"BR-12", "BR-0010", "br-009"} {
		t.Run(cited, func(t *testing.T) {
			got := check([]*specdoc.Doc{useCase(cited)})

			if len(got) != 1 || got[0].Rule != "citation-format" || got[0].Line != 9 {
				t.Fatalf("findings = %+v, want one citation-format at line 9", got)
			}
			if !strings.Contains(got[0].Message, cited) {
				t.Errorf("message %q does not quote %s", got[0].Message, cited)
			}
		})
	}
}
