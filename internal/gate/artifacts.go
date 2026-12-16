package gate

// Artifacts returns the files under workspace that match any of a check's
// patterns, in the order and form a gate hands them to the check. A command
// that acts on a check outside a gate run, such as recording an approval,
// uses it to see exactly the files the gate will see.
func Artifacts(workspace string, patterns []string) ([]string, error) {
	return expand(workspace, patterns)
}
