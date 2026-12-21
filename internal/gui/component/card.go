package component

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
)

// Web side-card chrome: hairline border, white body.
var labCardBorder = color.NRGBA{R: 0xE4, G: 0xE7, B: 0xEC, A: 0xFF}

// NewLabCard builds a white rounded card in the web side-card
// style: 12px radius, hairline border, an optional bold title, and
// the content inset an exact 16px on every side.
func NewLabCard(title string, content fyne.CanvasObject) fyne.CanvasObject {

	body := content

	if title != "" {
		body = container.NewVBox(
			NewLabHeading(title),
			fixedGap(8),
			content,
		)
	}

	bg := canvas.NewRectangle(color.White)
	bg.CornerRadius = 12
	bg.StrokeColor = labCardBorder
	bg.StrokeWidth = 1

	return container.NewStack(bg, container.New(
		layout.NewCustomPaddedLayout(16, 16, 16, 16),
		body,
	))
}
