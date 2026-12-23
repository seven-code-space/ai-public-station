package web

import "embed"

// Files embeds templates and first-party static assets into the server binary.
//
//go:embed templates/*.gohtml static/css/*.css static/js/*.js
var Files embed.FS
