// Package apispec carries the public contract into the binary. It lives beside
// openapi.yaml because go:embed cannot reach into a parent directory.
package apispec

import _ "embed"

// OpenAPI is the content of openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte
