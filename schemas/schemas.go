// Package schemas embeds the Federated Gate Contracts specifications.
package schemas

import _ "embed"

// Contract is the specification of a package's contract.yaml.
//
//go:embed contract.schema.yaml
var Contract []byte

// Factory is the specification of factory.yaml.
//
//go:embed factory.schema.yaml
var Factory []byte

// Runner is the specification of runner.yaml, the settings of the reference
// host's runner. It is not part of the Federated Gate Contracts format.
//
//go:embed runner.schema.yaml
var Runner []byte
