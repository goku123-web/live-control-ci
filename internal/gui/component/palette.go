package component

import "image/color"

// Shared design palette of the lab UI, matching the web UI's
// tokens (--accent #6347D3, --accent-dark #6D28D9). Shell colors
// are exported for the pages; component-internal tones stay
// unexported.
var (
	LiveAccentColor = color.NRGBA{R: 0x63, G: 0x47, B: 0xD3, A: 255} // purple accent
	LivePageBg      = color.NRGBA{R: 246, G: 246, B: 249, A: 255}    // page background
	LiveSidebarBg   = color.NRGBA{R: 255, G: 255, B: 255, A: 255}    // sidebar background
)
