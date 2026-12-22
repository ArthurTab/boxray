// Package frontend holds the built page that boxray ui shows.
package frontend

import _ "embed"

// Page is one file, with its script, style and font inside. It is committed, so that
// building boxray never needs Node.
//
//go:embed dist/index.html
var Page []byte
