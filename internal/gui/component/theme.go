package component

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// labTheme pins the app to the design's light palette so the UI no
// longer flips when the desktop switches between light and dark.
type labTheme struct {
	fyne.Theme
}

// NewLabTheme returns the fixed light theme of the lab UI.
func NewLabTheme() fyne.Theme {
	return &labTheme{Theme: theme.DefaultTheme()}
}

// Color always resolves the light variant — the desktop dark /
// light setting is ignored — and swaps the default blue primary
// for the design's purple accent.
func (t *labTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNamePrimary:
		return LiveAccentColor
	case theme.ColorNameError:
		return labRedDark
	case labIconInk:
		return labInk
	case labIconOnPrimary:
		return color.White
	case labIconError:
		return labRedSoft
	case labIconNavIdle:
		return labNavIdleTx
	case labIconMuted:
		return labMutedText
	case labIconSlate:
		return color.NRGBA{R: 0x47, G: 0x54, B: 0x67, A: 0xFF}
	case labIconAccentDark:
		return labPurpleDeep
	case labIconDisabled:
		return color.NRGBA{R: 0x47, G: 0x54, B: 0x67, A: 115}
	case theme.ColorNameInputBackground:
		return color.White
	}

	// Every other color comes from the light palette.
	return t.Theme.Color(name, theme.VariantLight)
}
