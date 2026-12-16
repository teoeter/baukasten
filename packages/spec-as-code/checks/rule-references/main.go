// Command rule-references is the validator behind the rule-references check.
// It verifies that every business rule a use case cites is defined by exactly
// one file in a business-rules directory, and that every citation is written
// as BR- followed by three digits.
package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"spec-as-code/internal/protocol"
	"spec-as-code/internal/specdoc"
)

var (
	ruleIDPattern = regexp.MustCompile(`^BR-\d{3}$`)
	// citationPattern finds everything written like a rule id, in any case and
	// with any number of characters, so a malformed citation is reported
	// instead of being skipped.
	citationPattern = regexp.MustCompile(`(?i)\bBR-[a-z0-9]+\b`)
)

func main() {
	protocol.Main(check)
}

func check(docs []*specdoc.Doc) []protocol.Finding {
	var findings []protocol.Finding
	// citing holds every file that is not a rule file. Those are held to
	// their citations.
	var citing []*specdoc.Doc

	// definedIn maps a rule id to the first file that defines it.
	definedIn := map[string]string{}
	for _, doc := range docs {
		if !isRuleFile(doc) {
			citing = append(citing, doc)
			continue
		}
		id := doc.Meta["id"]
		if !ruleIDPattern.MatchString(id) {
			findings = append(findings, protocol.Finding{
				Artifact: doc.Path,
				Line:     doc.MetaLine["id"],
				Rule:     "rule-id-format",
				Message:  fmt.Sprintf("A business rule needs an id of BR- followed by three digits; found %q.", id),
			})
			continue
		}
		if first, duplicate := definedIn[id]; duplicate {
			findings = append(findings, protocol.Finding{
				Artifact: doc.Path,
				Line:     doc.MetaLine["id"],
				Rule:     "duplicate-rule-id",
				Message:  fmt.Sprintf("%s is already defined in %s.", id, first),
			})
			continue
		}
		definedIn[id] = doc.Path
	}

	for _, doc := range citing {
		for i, line := range doc.Lines {
			reported := map[string]bool{}
			for _, ref := range citationPattern.FindAllString(line, -1) {
				if reported[ref] {
					continue
				}
				reported[ref] = true
				switch _, defined := definedIn[ref]; {
				case !ruleIDPattern.MatchString(ref):
					findings = append(findings, protocol.Finding{
						Artifact: doc.Path,
						Line:     i + 1,
						Rule:     "citation-format",
						Message:  fmt.Sprintf("%q is not a business rule id. Write BR- followed by three digits, for example BR-001.", ref),
					})
				case !defined:
					findings = append(findings, protocol.Finding{
						Artifact: doc.Path,
						Line:     i + 1,
						Rule:     "unknown-rule",
						Message:  fmt.Sprintf("%s is cited here but no business rule file defines it.", ref),
					})
				}
			}
		}
	}
	return findings
}

// isRuleFile reports whether doc defines a business rule. Only a file in a
// business-rules directory does: an id alone, on a file somewhere else, does
// not make that file a rule.
func isRuleFile(doc *specdoc.Doc) bool {
	return strings.Contains("/"+filepath.ToSlash(doc.Path), "/business-rules/")
}
