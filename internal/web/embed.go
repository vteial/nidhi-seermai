package web

import "embed"

// Templates embeds HTML templates from the templates directory.
//
//go:embed templates
var Templates embed.FS

// Static embeds static assets from the static directory.
//
//go:embed static
var Static embed.FS
