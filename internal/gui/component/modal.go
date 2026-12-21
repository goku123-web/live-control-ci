package component

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Modal look.
const (
	modalScrimAlpha   = 0x66 // dimming behind the card
	modalCardMinWidth = 380.0
	modalCardPad      = 24.0
	modalCardMargin   = 48.0 // kept clear on each side of the card
	modalCardRadius   = 12.0
)

// Web card tones: hairline border and muted message text.
var (
	modalCardBorder = color.NRGBA{R: 0xE4, G: 0xE7, B: 0xEC, A: 0xFF}
	modalMessageInk = color.NRGBA{R: 0x47, G: 0x54, B: 0x67, A: 0xFF}
)

// ModalButton describes one action of a modal dialog. Tapping the
// button closes the modal, then runs OnTapped.
type ModalButton struct {
	Text     string
	Variant  ButtonVariant
	OnTapped func()
}

// One modal per window — showing a new one replaces the previous,
// mirroring the active-notifications behaviour of the toasts.
var activeModals = map[fyne.Window]fyne.CanvasObject{}

// ShowModal opens a centered modal dialog over the window: a dimmed
// scrim with a card holding the title, a close ✕ at the top right,
// the message, and one button per ModalButton (right-aligned). The
// ✕, any button tap and a tap on the dimmed scrim outside the card
// all close the modal — the buttons run their handler afterwards,
// the ✕ and scrim run nothing. Only one modal is shown per window
// at a time — a new modal replaces the previous one.
//
// onDismiss, when non-nil, runs after the modal is closed by a
// local interaction — the ✕, a tap on the scrim, or an action
// button. It does not run when the returned dismiss function is
// used or the modal is replaced by a newer one, so callers can
// distinguish "the user dismissed it" from "closed from elsewhere".
//
// The returned dismiss function closes this modal again from
// elsewhere (e.g. a signal from the web side); it is a no-op once
// the modal has been replaced or already closed.
//
// Call from the main goroutine (or wrap in fyne.Do); the handler
// runs where the tap is processed, so background work still needs
// its own goroutine.
func ShowModal(window fyne.Window, title, message string, onDismiss func(), buttons ...ModalButton) func() {
	if window == nil || len(buttons) == 0 {
		return nil
	}

	// overlay is closed over by the button handlers below and only
	// tapped after this function has fully built it.
	var overlay *fyne.Container

	// closeModal removes the modal and reports whether it was still
	// the active one for this window.
	closeModal := func() bool {
		if activeModals[window] != fyne.CanvasObject(overlay) {
			return false
		}

		delete(activeModals, window)

		window.Canvas().Overlays().Remove(overlay)

		return true
	}

	// dismissLocally is every close the user performs on the modal
	// itself: it closes the modal and reports it through onDismiss.
	dismissLocally := func() {
		if closeModal() && onDismiss != nil {
			onDismiss()
		}
	}

	// Action row: buttons right-aligned, each closing the modal
	// before its handler runs.
	actions := container.NewHBox(layout.NewSpacer())

	for _, b := range buttons {
		actions.Add(NewLabButton(b.Text, nil, b.Variant, ButtonSizeMedium, func() {
			dismissLocally()

			if b.OnTapped != nil {
				b.OnTapped()
			}
		}))
	}

	// Card content: heading with a close ✕, wrapped message, action
	// row.
	titleText := canvas.NewText(title, labInk)
	titleText.TextStyle = fyne.TextStyle{Bold: true}
	titleText.TextSize = fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameHeadingText,
	)

	// ✕ at the card's top right — dismisses like the buttons, but
	// without running any action.
	closeButton := NewLabButton(
		"", theme.CancelIcon(), ButtonPrimary, ButtonSizeSmall, dismissLocally,
	)

	titleRow := container.NewBorder(
		nil, nil, nil,
		container.New(layout.NewCustomPaddedLayout(0, 0, 12, 0), closeButton),
		titleText,
	)

	// Card width: content-sized, at least the minimum, never wider
	// than the window. The message wraps into whatever width is
	// left inside the padding.
	textSize := fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameText,
	)

	textStyle := fyne.TextStyle{}

	messageWidth := fyne.MeasureText(message, textSize, textStyle).Width

	cardWidth := fyne.Max(
		titleRow.MinSize().Width,
		fyne.Max(messageWidth, actions.MinSize().Width),
	) + modalCardPad*2

	maxWidth := window.Canvas().Size().Width - modalCardMargin*2

	if maxWidth > modalCardMinWidth {
		cardWidth = fyne.Min(cardWidth, maxWidth)
	}

	cardWidth = fyne.Max(cardWidth, modalCardMinWidth)

	// Message as explicit wrapped lines in the web's muted tone —
	// plain canvas text, so color and layout are exact.
	messageBox := container.NewVBox()

	for _, line := range wrapText(message, textSize, textStyle,
		cardWidth-modalCardPad*2) {

		lineText := canvas.NewText(line, modalMessageInk)
		lineText.TextSize = textSize
		lineText.TextStyle = textStyle

		messageBox.Add(lineText)
	}

	content := container.NewVBox(
		titleRow,
		fixedGap(8),
		messageBox,
		fixedGap(20),
		actions,
	)

	cardBg := canvas.NewRectangle(color.White)
	cardBg.CornerRadius = modalCardRadius
	cardBg.StrokeColor = modalCardBorder
	cardBg.StrokeWidth = 1

	// CustomPaddedLayout insets the content an exact 24px on every
	// side and its MinSize accounts for it — the card fits the
	// content precisely, with no dead space below the buttons.
	card := container.NewStack(cardBg, container.New(
		layout.NewCustomPaddedLayout(
			modalCardPad, modalCardPad, modalCardPad, modalCardPad,
		),
		content,
	))

	cardSize := content.MinSize().Add(
		fyne.NewSize(modalCardPad*2, modalCardPad*2),
	)

	// The scrim dims the whole window and closes the modal when
	// tapped anywhere outside the card.
	scrim := newTapRect(color.NRGBA{A: modalScrimAlpha}, dismissLocally)

	// A transparent tap shield sits over the card so taps on its
	// blank areas (padding, labels) are swallowed instead of
	// falling through to the scrim beneath.
	shield := newTapRect(color.Transparent, nil)

	overlay = container.NewStack(
		scrim,
		container.NewCenter(container.NewGridWrap(cardSize,
			container.NewStack(shield, card),
		)),
	)

	// Replace any modal already open on this window.
	if previous := activeModals[window]; previous != nil {
		window.Canvas().Overlays().Remove(previous)
	}

	activeModals[window] = overlay

	window.Canvas().Overlays().Add(overlay)

	return func() {
		closeModal()
	}
}

// fixedGap is a fixed vertical gap inside the card — 4px VBox
// spacing alone crowds the title against the message and the
// message against the buttons.
func fixedGap(height float32) fyne.CanvasObject {
	return container.NewGridWrap(
		fyne.NewSize(1, height),
		canvas.NewRectangle(color.Transparent),
	)
}

// tapRect is a filled rectangle that reports taps. The modal uses
// it twice: with onTap set it is the clickable scrim (tap outside
// dismisses); with a nil onTap and a transparent fill it shields
// the card, swallowing taps so they do not fall through to the
// scrim beneath.
type tapRect struct {
	widget.BaseWidget
	fill  color.Color
	onTap func()
}

func newTapRect(fill color.Color, onTap func()) *tapRect {
	r := &tapRect{fill: fill, onTap: onTap}
	r.ExtendBaseWidget(r)

	return r
}

func (r *tapRect) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

func (r *tapRect) CreateRenderer() fyne.WidgetRenderer {
	return &tapRectRenderer{
		rect: r,
		bg:   canvas.NewRectangle(r.fill),
	}
}

type tapRectRenderer struct {
	rect *tapRect
	bg   *canvas.Rectangle
}

func (r *tapRectRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
}

func (r *tapRectRenderer) MinSize() fyne.Size {
	return fyne.NewSize(0, 0)
}

func (r *tapRectRenderer) Refresh() {
	r.bg.FillColor = r.rect.fill
	r.bg.Refresh()
}

func (r *tapRectRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg}
}

func (r *tapRectRenderer) Destroy() {}
