// Package schema validates YAML documents against JSON Schemas written in YAML.
package schema

import (
	"errors"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// Validate reports whether docYAML satisfies schemaYAML. The schema must
// declare a $id. The returned error lists every violation with its location.
func Validate(schemaYAML, docYAML []byte) error {
	var schema map[string]any
	if err := yaml.Unmarshal(schemaYAML, &schema); err != nil {
		return fmt.Errorf("parsing schema: %w", err)
	}
	id, _ := schema["$id"].(string)
	if id == "" {
		return errors.New("schema has no $id")
	}

	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(id, schema); err != nil {
		return fmt.Errorf("loading schema %s: %w", id, err)
	}
	compiled, err := compiler.Compile(id)
	if err != nil {
		return fmt.Errorf("compiling schema %s: %w", id, err)
	}

	var doc any
	if err := yaml.Unmarshal(docYAML, &doc); err != nil {
		return fmt.Errorf("parsing YAML: %w", err)
	}
	return compiled.Validate(doc)
}
