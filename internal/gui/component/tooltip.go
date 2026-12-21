package component

import (
	"image/color"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

// Tooltip look.
const (
	tooltipGap      float32 = 6 // gap between object and bubble
	tooltipPadX     float32 = 10
	tooltipPadY     float32 = 6
	tooltipMargin   float32 = 8 // kept clear of the canvas edges
	tooltipMaxWidth float32 = 260
)

var tooltipBg = labInk

// One tooltip per canvas at a time — a new tooltip replaces the
// previous one.
var activeTooltips = struct {
	sync.Mutex
	tips map[fyne.Canvas]fyne.CanvasObject
}{tips: map[fyne.Canvas]fyne.CanvasObject{}}

// wrapTooltipText breaks text into lines that each fit maxWidth,
// measured with the theme's text metrics. Words longer than the
// maximum stay on their own line.
func wrapText(text string, textSize float32, style fyne.TextStyle, maxWidth float32) []string {

	words := strings.Fields(text)

	if len(words) == 0 {
		return []string{text}
	}

	lines := []string{}
	current := ""

	for _, word := range words {

		trial := word

		if current != "" {
			trial = current + " " + word
		}

		if current != "" &&
			fyne.MeasureText(trial, textSize, style).Width > maxWidth {

			lines = append(lines, current)
			current = word

			continue
		}

		current = trial
	}

	return append(lines, current)
}

// ShowTooltip displays a small bubble with text next to the given
// object — below it, flipped above near the bottom edge and clamped
// to the canvas sides. Only one tooltip shows per canvas at a time;
// HideTooltip removes it. Like the toasts, it draws in the
// registered floating layer and never blocks clicks. Call from the
// main goroutine.
func ShowTooltip(near fyne.CanvasObject, text string) {

	if near == nil || text == "" {
		return
	}

	cnv := fyne.CurrentApp().Driver().CanvasForObject(near)

	if cnv == nil {
		return
	}

	layer := floatingLayer(cnv)

	if layer == nil {
		// No non-blocking layer registered — nowhere to draw.
		return
	}

	// Bubble: dark rounded rectangle + white text, drawn like the
	// toasts with plain canvas objects — widgets in a WithoutLayout
	// container keep a stale size and spill. Wrapping is done by
	// measuring the words, so each line is an explicitly placed
	// canvas.Text.
	textSize := fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameText,
	)

	style := fyne.TextStyle{}

	lines := wrapText(text, textSize, style,
		tooltipMaxWidth-tooltipPadX*2,
	)

	lineHeight := fyne.MeasureText("Ag", textSize, style).Height
	lineStep := lineHeight + 2

	contentW := float32(0)

	for _, line := range lines {
		lineW := fyne.MeasureText(line, textSize, style).Width

		if lineW > contentW {
			contentW = lineW
		}
	}

	size := fyne.NewSize(
		contentW+tooltipPadX*2,
		float32(len(lines))*lineStep+tooltipPadY*2,
	)

	bg := canvas.NewRectangle(tooltipBg)
	bg.CornerRadius = labButtonRadius
	bg.Move(fyne.NewPos(0, 0))
	bg.Resize(size)

	bubble := container.NewWithoutLayout(bg)

	for i, line := range lines {
		lineText := canvas.NewText(line, color.White)
		lineText.TextSize = textSize
		lineText.TextStyle = style
		lineText.Move(fyne.NewPos(
			tooltipPadX,
			tooltipPadY+float32(i)*lineStep,
		))

		bubble.Add(lineText)
	}

	bubble.Resize(size)

	// Place below the object, above it when that would run off the
	// bottom, and clamp to the canvas sides.
	abs := fyne.CurrentApp().Driver().AbsolutePositionForObject(near)
	objectSize := near.Size()
	canvasSize := cnv.Size()

	x := abs.X
	y := abs.Y + objectSize.Height + tooltipGap

	if y+size.Height > canvasSize.Height-tooltipMargin {
		y = abs.Y - size.Height - tooltipGap

		if y < tooltipMargin {
			y = tooltipMargin
		}
	}

	if x+size.Width > canvasSize.Width-tooltipMargin {
		x = canvasSize.Width - size.Width - tooltipMargin
	}

	if x < tooltipMargin {
		x = tooltipMargin
	}

	bubble.Move(fyne.NewPos(x, y))

	// Replace any tooltip already showing on this canvas.
	activeTooltips.Lock()
	previous := activeTooltips.tips[cnv]
	activeTooltips.tips[cnv] = bubble
	activeTooltips.Unlock()

	if previous != nil {
		layer.Remove(previous)
	}

	layer.Add(bubble)
}

// HideTooltip removes the tooltip showing on the canvas the given
// object lives on, if any. Call from the main goroutine.
func HideTooltip(near fyne.CanvasObject) {

	if near == nil {
		return
	}

	cnv := fyne.CurrentApp().Driver().CanvasForObject(near)

	if cnv == nil {
		return
	}

	activeTooltips.Lock()
	tip := activeTooltips.tips[cnv]
	delete(activeTooltips.tips, cnv)
	activeTooltips.Unlock()

	if tip == nil {
		return
	}

	if layer := floatingLayer(cnv); layer != nil {
		layer.Remove(tip)
	}
}
