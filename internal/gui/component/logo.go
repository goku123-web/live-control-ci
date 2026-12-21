package component

import (
	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
)

// micalys-logo.png is the same artwork as the web UI's
// web/images/logo512.png, embedded at build time so the binary
// runs without the file beside it.
//
//go:embed micalys-logo.png
var micalysLogoPNG []byte

// MicalysLogo is the app's navbar logo artwork.
var MicalysLogo = fyne.NewStaticResource(
	"micalys-logo.png", micalysLogoPNG,
)

// NewMicalysLogo renders the logo in a height x height box — the
// artwork (774x864) is contained, so its aspect ratio is kept.
func NewMicalysLogo(height float32) fyne.CanvasObject {

	logo := canvas.NewImageFromResource(MicalysLogo)
	logo.FillMode = canvas.ImageFillContain
	logo.ScaleMode = canvas.ImageScaleSmooth

	return container.NewGridWrap(
		fyne.NewSize(height, height),
		logo,
	)
}
