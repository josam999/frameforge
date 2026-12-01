// Package web holds the dashboard assets. They are compiled into the binary,
// so a release is still a single executable with no files to copy.
package web

import "embed"

// Dashboard is the single-page dashboard shell.
//
//go:embed dashboard.html
var Dashboard []byte

// AppJS is the core dashboard script.
//
//go:embed app.js
var AppJS []byte

// StyleCSS is the design system stylesheet.
//
//go:embed style.css
var StyleCSS []byte

// Logo is the app icon used in the header and as the favicon.
//
//go:embed logo.svg
var Logo []byte

// UIFiles holds one ui_<feature>.js per extra feature. They are concatenated
// and served as /static/ui.js after app.js.
//
//go:embed ui_*.js
var UIFiles embed.FS
