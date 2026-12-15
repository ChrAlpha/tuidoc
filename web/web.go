// Package web holds the console's page.
package web

import "embed"

// Assets is the page: index.html, app.css and the ES modules under js, at
// its root.
//
//go:embed index.html app.css js
var Assets embed.FS
