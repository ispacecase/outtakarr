// Package web holds the page. It is plain HTML, CSS and JavaScript, so there is no build step.
package web

import "embed"

//go:embed *.html *.css *.js *.svg *.png *.webmanifest font
var Files embed.FS
