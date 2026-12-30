// Package ui holds the window's page, scripts, styles and fonts.
package ui

import "embed"

//go:embed index.html app.css icon.svg js fonts
var Files embed.FS
