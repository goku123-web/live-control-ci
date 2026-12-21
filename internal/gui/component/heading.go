package component

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
)

// NewLabHeading renders the bold section heading used above
// control groups (Focus, Stage, Z) — one style for all of them.
// The concrete text is returned so callers can restyle it (e.g.
// center it in a table column).
func NewLabHeading(text string) *canvas.Text {
	t := canvas.NewText(text, labInk)
	t.TextStyle = fyne.TextStyle{Bold: true}
	t.TextSize = fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameText,
	)

	return t
}
