// Package ui holds the window's page, scripts, styles, fonts and logos.
package ui

import "embed"

//go:embed index.html app.css icon.svg js fonts logos
var Files embed.FS
