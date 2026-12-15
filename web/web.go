// Package web holds the console's page.
package web

import "embed"

// Assets is the page: index.html, app.js and app.css at its root.
//
//go:embed index.html app.js app.css
var Assets embed.FS
