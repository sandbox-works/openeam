// Package web holds the UI (index.html, app.js, style.css), embedded in the
// program. The server serves Files; layer server.
package web

import "embed"

// Files holds the embedded files of the UI.
//
//go:embed index.html app.js style.css
var Files embed.FS
