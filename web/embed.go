// Package web holds the doctor-facing UI assets. They are embedded
// into the binary at build time so it runs without a ./web folder
// beside it.
package web

import "embed"

// Files serves the UI root: index.html, js/, css/ and images/.
//
//go:embed index.html js css images
var Files embed.FS
