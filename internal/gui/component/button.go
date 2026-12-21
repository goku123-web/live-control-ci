package component

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// ButtonVariant selects the visual role of a LabButton.
type ButtonVariant int

const (
	// ButtonPrimary is the outlined action used for most buttons
	// (arrow pads, home): white body, black ink, purple on hover.
	ButtonPrimary ButtonVariant = iota

	// ButtonSecondary is the filled purple action (take / return
	// control, add & generate code).
	ButtonSecondary

	// ButtonError is the red outlined destructive action
	// (disconnect, revoke).
	ButtonError
)

// Icon tints that the stock palette has no equivalent for;
// resolved by labTheme.
const (
	labIconInk        fyne.ThemeColorName = "labIconInk"        // black
	labIconOnPrimary  fyne.ThemeColorName = "labIconOnPrimary"  // white
	labIconError      fyne.ThemeColorName = "labIconError"      // light red
	labIconMuted      fyne.ThemeColorName = "labIconMuted"      // disabled gray
	labIconSlate      fyne.ThemeColorName = "labIconSlate"      // web resting icon #475467
	labIconAccentDark fyne.ThemeColorName = "labIconAccentDark" // web hover icon #6D28D9
	labIconDisabled   fyne.ThemeColorName = "labIconDisabled"   // slate at web's 45% opacity
)

// Interaction states of the button.
type labButtonState int

const (
	labStateNormal labButtonState = iota
	labStateHovered
	labStatePressed
	labStateDisabled
)

// tooltipDelay is how long the pointer must rest on a button
// before its tooltip appears.
const tooltipDelay = 500 * time.Millisecond

// labButtonStyle is the look of one variant in one state. A nil
// ring hides the focus ring.
type labButtonStyle struct {
	background color.Color
	stroke     color.Color
	strokeW    float32
	text       color.Color
	icon       fyne.ThemeColorName
	ring       color.Color
}

// Design palette — the web UI's button tokens (style.css).
var (
	labInk        = color.NRGBA{R: 0x3A, G: 0x3A, B: 0x40, A: 0xFF}
	labAccentSoft = color.NRGBA{R: 0xFA, G: 0xF9, B: 0xFF, A: 0xFF} // web hover bg
	labPurpleDeep = color.NRGBA{R: 0x6D, G: 0x28, B: 0xD9, A: 0xFF} // web --accent-dark
	labRingPurple = color.NRGBA{R: 0xA7, G: 0x8B, B: 0xFA, A: 0xFF} // web hover border

	labWebBorder = color.NRGBA{R: 0xD0, G: 0xD5, B: 0xDD, A: 0xFF} // web button border
	labWebInk    = color.NRGBA{R: 0x1D, G: 0x29, B: 0x39, A: 0xFF} // web label ink

	labRedSoft   = color.NRGBA{R: 0xF2, G: 0x6E, B: 0x6E, A: 0xFF} // light red text
	labRedDark   = color.NRGBA{R: 0xC1, G: 0x39, B: 0x3E, A: 0xFF} // dark red border
	labRedBgSoft = color.NRGBA{R: 0xFD, G: 0xEC, B: 0xEC, A: 0xFF} // light red bg
	labRingRed   = color.NRGBA{R: 0xF5, G: 0xB5, B: 0xB8, A: 0xFF} // red focus ring

	labMutedText   = labDisabledTx
	labDisabledBg  = color.NRGBA{R: 0xF0, G: 0xF0, B: 0xF4, A: 0xFF}
	labDisabledBrd = color.NRGBA{R: 0xD8, G: 0xD8, B: 0xDE, A: 0xFF}
	labDisabledTx  = color.NRGBA{R: 0xA6, G: 0xA6, B: 0xB0, A: 0xFF}
)

// The web dims disabled buttons to 45% opacity (button[disabled]);
// the buttons sit on white cards, so alpha over white copies that.
var labDisabledStyle = labButtonStyle{
	background: color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 115},
	stroke:     color.NRGBA{R: 0xD0, G: 0xD5, B: 0xDD, A: 115},
	strokeW:    1,
	text:       color.NRGBA{R: 0x47, G: 0x54, B: 0x67, A: 115},
	icon:       labIconDisabled,
}

// labButtonStyles[variant][state].
var labButtonStyles = map[ButtonVariant][4]labButtonStyle{
	// Outlined, web .dpad-btn / .z-btn / .focus-action-btn: white
	// body, soft border, slate ink — purple once active.
	ButtonPrimary: {
		labStateNormal:   {background: color.White, stroke: labWebBorder, strokeW: 1, text: labWebInk, icon: labIconSlate},
		labStateHovered:  {background: labAccentSoft, stroke: labRingPurple, strokeW: 1, text: labPurpleDeep, icon: labIconAccentDark},
		labStatePressed:  {background: labAccentSoft, stroke: labRingPurple, strokeW: 1, text: labPurpleDeep, icon: labIconAccentDark, ring: labRingPurple},
		labStateDisabled: labDisabledStyle,
	},
	// Filled, web .dpad-home / .request-btn: accent body, white
	// ink; accent-dark on hover.
	ButtonSecondary: {
		labStateNormal:   {background: LiveAccentColor, stroke: LiveAccentColor, strokeW: 1, text: color.White, icon: labIconOnPrimary},
		labStateHovered:  {background: labPurpleDeep, stroke: labPurpleDeep, strokeW: 1, text: color.White, icon: labIconOnPrimary},
		labStatePressed:  {background: LiveAccentColor, stroke: LiveAccentColor, strokeW: 1, text: color.White, icon: labIconOnPrimary, ring: labRingPurple},
		labStateDisabled: labDisabledStyle,
	},
	// Outlined red.
	ButtonError: {
		labStateNormal:   {background: color.White, stroke: labRedDark, strokeW: 1, text: labRedSoft, icon: labIconError},
		labStateHovered:  {background: labRedBgSoft, stroke: labRedDark, strokeW: 1, text: labRedSoft, icon: labIconError},
		labStatePressed:  {background: color.White, stroke: labRedDark, strokeW: 1, text: labRedSoft, icon: labIconError, ring: labRingRed},
		labStateDisabled: labDisabledStyle,
	},
}

// Geometry. padX / padY / minHeight / iconSize are the fixed
// legacy values — LabNavItem still uses them; LabButton uses
// labButtonSizes instead.
const (
	labButtonRadius    float32 = 10 // web buttons round at 9–10px
	labButtonGap       float32 = 8
	labButtonPadX      float32 = 16
	labButtonPadY      float32 = 10
	labButtonMinHeight float32 = 36
	labButtonIconSize  float32 = 18
	labButtonRingWidth float32 = 4
)

// ButtonSize selects a named density for a LabButton — fixed
// height, padding and icon size per variant, Discord-style.
type ButtonSize int

const (
	// ButtonSizeMedium — the default action size. It is the zero
	// value, so an unset Density always falls back to medium.
	ButtonSizeMedium ButtonSize = iota

	// ButtonSizeSmall — compact rows and inline actions.
	ButtonSizeSmall

	// ButtonSizeLarge — prominent call-to-action.
	ButtonSizeLarge
)

// labButtonMetrics is the fixed geometry of one size variant.
// Width stays content-driven; only height is fixed.
type labButtonMetrics struct {
	height   float32
	padX     float32
	padY     float32
	iconSize float32
}

var labButtonSizes = map[ButtonSize]labButtonMetrics{
	// Medium matches the web control buttons' density (.z-btn is
	// 40×40 with an 18px icon, .dpad-btn 42×42).
	ButtonSizeSmall:  {height: 28, padX: 12, padY: 6, iconSize: 14},
	ButtonSizeMedium: {height: 40, padX: 16, padY: 11, iconSize: 18},
	ButtonSizeLarge:  {height: 44, padX: 18, padY: 12, iconSize: 22},
}

// ControlButton is the shared Enable/Disable surface of the stock
// Fyne buttons and the custom LabButton.
type ControlButton interface {
	fyne.CanvasObject
	Enable()
	Disable()
}

// LabButton is the lab UI button: fixed design palette with
// primary / secondary / error variants and explicit normal,
// hovered, pressed and disabled states. The pressed state also
// draws a focus ring around the button.
type LabButton struct {
	widget.DisableableWidget

	Text     string
	Icon     fyne.Resource
	Variant  ButtonVariant
	Density  ButtonSize
	OnTapped func()

	// Tooltip, when set, is shown in a small bubble near the button
	// after the pointer rests on it for a short delay. Set it as a
	// plain field:
	//
	//	button.Tooltip = "What this button does"
	Tooltip string

	hovered      bool
	pressed      bool
	tooltipTimer *time.Timer
}

// metrics returns the geometry for the button's size, falling
// back to medium.
func (b *LabButton) metrics() labButtonMetrics {
	if m, ok := labButtonSizes[b.Density]; ok {
		return m
	}

	return labButtonSizes[ButtonSizeMedium]
}

var (
	_ fyne.Widget        = (*LabButton)(nil)
	_ fyne.Disableable   = (*LabButton)(nil)
	_ fyne.Tappable      = (*LabButton)(nil)
	_ desktop.Hoverable  = (*LabButton)(nil)
	_ desktop.Mouseable  = (*LabButton)(nil)
	_ desktop.Cursorable = (*LabButton)(nil)
)

// NewLabButton creates a lab button with the given text and/or
// icon. Either may be empty — an empty text makes an icon-only
// button with a square touch target of the size's height.
func NewLabButton(
	text string,
	icon fyne.Resource,
	variant ButtonVariant,
	size ButtonSize,
	tapped func(),
) *LabButton {
	b := &LabButton{
		Text:     text,
		Icon:     icon,
		Variant:  variant,
		Density:  size,
		OnTapped: tapped,
	}

	b.ExtendBaseWidget(b)

	return b
}

// SetText updates the button label.
func (b *LabButton) SetText(text string) {
	if b.Text == text {
		return
	}

	b.Text = text
	b.Refresh()
}

// state maps the interaction flags onto the palette row to use.
func (b *LabButton) state() labButtonState {
	if b.Disabled() {
		return labStateDisabled
	}

	if b.pressed {
		return labStatePressed
	}

	if b.hovered {
		return labStateHovered
	}

	return labStateNormal
}

func (b *LabButton) style() labButtonStyle {
	return labButtonStyles[b.Variant][b.state()]
}

// ---- Pointer interaction ----

func (b *LabButton) MouseIn(*desktop.MouseEvent) {
	if b.Disabled() {
		return
	}

	b.hovered = true
	b.scheduleTooltip()
	b.Refresh()
}

// MouseMoved is unused — hover state is binary for this button.
func (b *LabButton) MouseMoved(*desktop.MouseEvent) {}

func (b *LabButton) MouseOut() {
	b.hovered = false
	b.pressed = false
	b.cancelTooltip()
	b.Refresh()
}

func (b *LabButton) MouseDown(*desktop.MouseEvent) {
	if b.Disabled() {
		return
	}

	b.cancelTooltip()
	b.pressed = true
	b.Refresh()
}

// scheduleTooltip arms the hover-delay timer that shows the
// tooltip bubble. Runs on the main goroutine.
func (b *LabButton) scheduleTooltip() {
	b.cancelTooltip()

	if b.Tooltip == "" {
		return
	}

	b.tooltipTimer = time.AfterFunc(tooltipDelay, func() {
		fyne.Do(func() {
			ShowTooltip(b, b.Tooltip)
		})
	})
}

// cancelTooltip drops a pending or visible tooltip. Runs on the
// main goroutine.
func (b *LabButton) cancelTooltip() {
	if b.tooltipTimer != nil {
		b.tooltipTimer.Stop()
		b.tooltipTimer = nil
	}

	HideTooltip(b)
}

func (b *LabButton) MouseUp(*desktop.MouseEvent) {
	if !b.pressed {
		return
	}

	b.pressed = false
	b.Refresh()
}

func (b *LabButton) Tapped(*fyne.PointEvent) {
	if b.Disabled() || b.OnTapped == nil {
		return
	}

	b.OnTapped()
}

// Cursor shows the pointer hand while hovering the button.
func (b *LabButton) Cursor() desktop.Cursor {
	if b.Disabled() {
		return desktop.DefaultCursor
	}

	return desktop.PointerCursor
}

// ---- Renderer ----

func (b *LabButton) CreateRenderer() fyne.WidgetRenderer {
	r := &labButtonRenderer{
		b:    b,
		ring: canvas.NewRectangle(color.Transparent),
		bg:   canvas.NewRectangle(color.Transparent),
	}

	r.ring.CornerRadius = labButtonRadius
	r.bg.CornerRadius = labButtonRadius

	if b.Icon != nil {
		r.icon = canvas.NewImageFromResource(
			theme.NewColoredResource(b.Icon, b.style().icon),
		)
	}

	r.label = canvas.NewText(b.Text, color.Transparent)
	r.label.Alignment = fyne.TextAlignCenter

	r.applyStyle()

	return r
}

type labButtonRenderer struct {
	b     *LabButton
	ring  *canvas.Rectangle
	bg    *canvas.Rectangle
	icon  *canvas.Image
	label *canvas.Text
}

func (r *labButtonRenderer) Layout(size fyne.Size) {
	// The ring sits behind the body and bleeds outside the
	// bounds by half its stroke — Fyne does not clip to the
	// widget, so the halo stays visible.
	r.ring.Move(fyne.NewPos(0, 0))
	r.ring.Resize(size)

	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)

	m := r.b.metrics()

	contentW := float32(0)

	if r.icon != nil {
		contentW += m.iconSize
	}

	if r.b.Text != "" {
		if r.icon != nil {
			contentW += labButtonGap
		}

		contentW += r.label.MinSize().Width
	}

	x := (size.Width - contentW) / 2

	if x < 0 {
		x = 0
	}

	if r.icon != nil {
		r.icon.Resize(fyne.NewSquareSize(m.iconSize))
		r.icon.Move(fyne.NewPos(x, (size.Height-m.iconSize)/2))
		x += m.iconSize
	}

	if r.b.Text != "" {
		if r.icon != nil {
			x += labButtonGap
		}

		labelSize := r.label.MinSize()
		r.label.Resize(labelSize)
		r.label.Move(
			fyne.NewPos(x, (size.Height-labelSize.Height)/2),
		)
	}
}

func (r *labButtonRenderer) MinSize() fyne.Size {
	m := r.b.metrics()

	w := float32(0)
	h := float32(0)

	if r.icon != nil {
		w += m.iconSize
		h = m.iconSize
	}

	if r.b.Text != "" {
		if r.icon != nil {
			w += labButtonGap
		}

		labelMin := r.label.MinSize()
		w += labelMin.Width
		h = fyne.Max(h, labelMin.Height)
	}

	w += m.padX * 2
	h += m.padY * 2

	// Icon-only buttons keep a square touch target of the size's
	// height.
	if r.b.Text == "" {
		return fyne.NewSize(fyne.Max(w, m.height), fyne.Max(h, m.height))
	}

	return fyne.NewSize(w, fyne.Max(h, m.height))
}

func (r *labButtonRenderer) Refresh() {
	r.label.Text = r.b.Text

	if r.icon != nil && r.b.Icon != nil {
		r.icon.Resource = theme.NewColoredResource(
			r.b.Icon, r.b.style().icon,
		)
	}

	r.applyStyle()
}

func (r *labButtonRenderer) applyStyle() {
	style := r.b.style()

	// Focus ring — drawn only in the pressed state.
	if style.ring == nil {
		r.ring.StrokeWidth = 0
	} else {
		r.ring.StrokeColor = style.ring
		r.ring.StrokeWidth = labButtonRingWidth
	}

	r.bg.FillColor = style.background
	r.bg.StrokeColor = style.stroke
	r.bg.StrokeWidth = style.strokeW

	r.label.Color = style.text
	r.label.TextSize = fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameText,
	)

	r.ring.Refresh()
	r.bg.Refresh()
	r.label.Refresh()

	if r.icon != nil {
		r.icon.Refresh()
	}
}

func (r *labButtonRenderer) BackgroundColor() color.Color {
	return color.Transparent
}

func (r *labButtonRenderer) Objects() []fyne.CanvasObject {
	objects := []fyne.CanvasObject{r.ring, r.bg}

	if r.icon != nil {
		objects = append(objects, r.icon)
	}

	return append(objects, r.label)
}

// Destroy — nothing to release.
func (r *labButtonRenderer) Destroy() {}
