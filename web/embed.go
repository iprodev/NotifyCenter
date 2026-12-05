// Package web embeds the admin panel and the browser SDK into the binary.
package web

import "embed"

// FS holds admin/ (the admin panel) and sdk/ (the browser SDK).
//
//go:embed admin sdk
var FS embed.FS
