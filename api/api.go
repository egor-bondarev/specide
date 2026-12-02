// Package api holds the OpenAPI contract of Spec IDE and the Bruno collection
// that exercises it.
package api

import _ "embed"

// Spec is the OpenAPI document, embedded so tests and the server can read it.
//
//go:embed openapi.yaml
var Spec []byte

//go:generate go tool oapi-codegen -config oapi-codegen.server.yaml openapi.yaml
//go:generate go tool oapi-codegen -config oapi-codegen.client.yaml openapi.yaml
