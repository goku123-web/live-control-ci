package component

import "fyne.io/fyne/v2"

// Chevron icons matching the web UI's dpad / z-stack chevrons.
// They are filled paths with no fill attribute — Fyne's themed
// resources colorize exactly that shape (strokes and polylines are
// dropped or left untinted), so LabButton tints them per state
// like the stock theme icons.
var (
	ChevronUpIcon = fyne.NewStaticResource("chevron-up.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M7.41 15.41 12 10.83l4.59 4.58L18 14l-6-6-6 6z"/></svg>`,
	))

	ChevronDownIcon = fyne.NewStaticResource("chevron-down.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M7.41 8.59 12 13.17l4.59-4.58L18 10l-6 6-6-6z"/></svg>`,
	))

	ChevronLeftIcon = fyne.NewStaticResource("chevron-left.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M15.41 7.41 14 6l-6 6 6 6 1.41-1.41L10.83 12z"/></svg>`,
	))

	ChevronRightIcon = fyne.NewStaticResource("chevron-right.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M10 6 8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z"/></svg>`,
	))
)
