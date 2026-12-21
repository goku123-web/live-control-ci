package component

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Icon tint for idle (unselected) sidebar entries; resolved by
// labTheme.
const labIconNavIdle fyne.ThemeColorName = "labIconNavIdle"

// Idle sidebar text color.
var labNavIdleTx = color.NRGBA{R: 0x5E, G: 0x5E, B: 0x68, A: 0xFF}

// LabNavItem is a sidebar entry: icon + label with a rounded
// highlight on the selected tab, matching the design.
type LabNavItem struct {
	widget.BaseWidget

	Text     string
	Icon     fyne.Resource
	Selected bool
	OnTapped func()

	hovered bool
}

var (
	_ fyne.Tappable      = (*LabNavItem)(nil)
	_ desktop.Hoverable  = (*LabNavItem)(nil)
	_ desktop.Cursorable = (*LabNavItem)(nil)
)

// NewLabNavItem creates a sidebar nav entry.
func NewLabNavItem(text string, icon fyne.Resource, tapped func()) *LabNavItem {
	n := &LabNavItem{
		Text:     text,
		Icon:     icon,
		OnTapped: tapped,
	}

	n.ExtendBaseWidget(n)

	return n
}

// style returns the look for the current state. A nil background
// keeps the nav item transparent.
func (n *LabNavItem) style() labButtonStyle {
	if n.Selected {
		return labButtonStyle{
			background: labAccentSoft,
			text:       LiveAccentColor,
			icon:       theme.ColorNamePrimary,
		}
	}

	if n.hovered {
		return labButtonStyle{
			background: labDisabledBg,
			text:       labNavIdleTx,
			icon:       labIconNavIdle,
		}
	}

	return labButtonStyle{
		text: labNavIdleTx,
		icon: labIconNavIdle,
	}
}

// ---- Pointer interaction ----

func (n *LabNavItem) MouseIn(*desktop.MouseEvent) {
	n.hovered = true
	n.Refresh()
}

// MouseMoved is unused — hover is binary for this nav item.
func (n *LabNavItem) MouseMoved(*desktop.MouseEvent) {}

func (n *LabNavItem) MouseOut() {
	n.hovered = false
	n.Refresh()
}

func (n *LabNavItem) Tapped(*fyne.PointEvent) {
	if n.OnTapped != nil {
		n.OnTapped()
	}
}

// Cursor shows the pointer hand while hovering the nav item.
func (n *LabNavItem) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

// ---- Renderer ----

func (n *LabNavItem) CreateRenderer() fyne.WidgetRenderer {
	r := &labNavItemRenderer{
		n:     n,
		bg:    canvas.NewRectangle(color.Transparent),
		icon:  canvas.NewImageFromResource(theme.NewColoredResource(n.Icon, labIconNavIdle)),
		label: canvas.NewText(n.Text, color.Transparent),
	}

	r.bg.CornerRadius = labButtonRadius
	r.label.Alignment = fyne.TextAlignLeading

	r.Refresh()

	return r
}

type labNavItemRenderer struct {
	n     *LabNavItem
	bg    *canvas.Rectangle
	icon  *canvas.Image
	label *canvas.Text
}

// Layout keeps the content on the leading edge, like the design.
func (r *labNavItemRenderer) Layout(size fyne.Size) {
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)

	x := labButtonPadX

	r.icon.Resize(fyne.NewSquareSize(labButtonIconSize))
	r.icon.Move(fyne.NewPos(x, (size.Height-labButtonIconSize)/2))
	x += labButtonIconSize + labButtonGap

	labelSize := r.label.MinSize()
	r.label.Resize(labelSize)
	r.label.Move(fyne.NewPos(x, (size.Height-labelSize.Height)/2))
}

func (r *labNavItemRenderer) MinSize() fyne.Size {
	w := labButtonPadX*2 + labButtonIconSize + labButtonGap +
		r.label.MinSize().Width

	return fyne.NewSize(w, labButtonMinHeight)
}

func (r *labNavItemRenderer) Refresh() {
	style := r.n.style()

	if style.background == nil {
		r.bg.FillColor = color.Transparent
	} else {
		r.bg.FillColor = style.background
	}

	r.label.Text = r.n.Text
	r.label.Color = style.text
	r.label.TextSize = fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameText,
	)

	r.icon.Resource = theme.NewColoredResource(r.n.Icon, style.icon)

	r.bg.Refresh()
	r.icon.Refresh()
	r.label.Refresh()
}

func (r *labNavItemRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.icon, r.label}
}

// Destroy — nothing to release.
func (r *labNavItemRenderer) Destroy() {}
