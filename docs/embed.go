// Package docs embeds the API reference, the OpenAPI description and the
// guide for AI assistants, which the server serves at /docs,
// /openapi.json, /llms.txt and /llms-full.txt.
package docs

import _ "embed"

// API is the API reference in Markdown.
//
//go:embed API.md
var API string

// OpenAPI is the OpenAPI 3.1 description of the API.
//
//go:embed openapi.json
var OpenAPI []byte

// LLMs is the short guide for AI assistants. "{base}" stands for the URL
// of the server.
//
//go:embed llms.txt
var LLMs string
