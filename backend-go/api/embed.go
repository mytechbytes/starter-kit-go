// Package api holds the description of the HTTP interface. A test keeps it and the routes in step.
package api

import _ "embed"

// OpenAPI is openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte
