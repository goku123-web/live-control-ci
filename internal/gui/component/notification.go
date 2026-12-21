package component

import (
	"image/color"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

// NotificationType selects the visual role of a toast.
type NotificationType int

const (
	// NotificationSuccess confirms an action worked.
	NotificationSuccess NotificationType = iota

	// NotificationError reports a failure.
	NotificationError

	// NotificationInfo carries neutral information.
	NotificationInfo

	// NotificationWarning flags something risky.
	NotificationWarning
)

// Toast look + timing.
const (
	notificationDuration         = 3 * time.Second
	notificationHeight   float32 = 44
	notificationIconSize float32 = 18
	notificationPadX     float32 = 16
	notificationGap      float32 = 10
	notificationMargin   float32 = 16
	notificationTop      float32 = 76 // clears the header
)

var (
	notificationSuccessBg = color.NRGBA{R: 0x2F, G: 0x9E, B: 0x63, A: 0xFF}
	notificationInfoBg    = color.NRGBA{R: 0x3D, G: 0x6F, B: 0xE0, A: 0xFF}
	notificationWarnBg    = color.NRGBA{R: 0xE0, G: 0x9A, B: 0x2D, A: 0xFF}
)

var notificationStyles = map[NotificationType]struct {
	background color.Color
	icon       fyne.Resource
}{
	NotificationSuccess: {notificationSuccessBg, theme.ConfirmIcon()},
	NotificationError:   {labRedDark, theme.ErrorIcon()},
	NotificationInfo:    {notificationInfoBg, theme.InfoIcon()},
	NotificationWarning: {notificationWarnBg, theme.WarningIcon()},
}

// Toast layers per canvas. A toast must not block input, but
// everything in the canvas overlay stack is modal in Fyne — so the
// dashboard registers a plain layer above its shell for toasts to
// live in. Canvas objects in it match no input handlers, so clicks
// pass through to the UI below. Tooltips draw into the same layer.
var toastLayers = struct {
	sync.Mutex
	layers map[fyne.Canvas]*fyne.Container
}{layers: map[fyne.Canvas]*fyne.Container{}}

// RegisterToastLayer pins the layer ShowNotification draws toasts
// into for this window. Call once after building the window content
// — the layer must sit above the shell in a container.NewStack.
// Windows without a registered layer fall back to the (blocking)
// overlay stack.
func RegisterToastLayer(window fyne.Window, layer *fyne.Container) {

	toastLayers.Lock()
	defer toastLayers.Unlock()

	toastLayers.layers[window.Canvas()] = layer
}

// floatingLayer returns the registered non-blocking layer for the
// canvas an object lives on, or nil when there is none.
func floatingLayer(canvas fyne.Canvas) *fyne.Container {

	toastLayers.Lock()
	defer toastLayers.Unlock()

	return toastLayers.layers[canvas]
}

// Active toast per window — a new notification replaces the
// previous one. The object is tracked with the parent it was added
// to (toast layer or overlay stack) so removal hits the right one.
type activeToast struct {
	obj     fyne.CanvasObject
	inLayer bool
}

var activeNotifications = struct {
	sync.Mutex
	toasts map[fyne.Window]activeToast
}{toasts: map[fyne.Window]activeToast{}}

// removeToast takes a toast off whichever parent holds it.
func removeToast(window fyne.Window, toast activeToast) {

	if toast.inLayer {

		if layer := floatingLayer(window.Canvas()); layer != nil {
			layer.Remove(toast.obj)
		}

		return
	}

	window.Canvas().Overlays().Remove(toast.obj)
}

// ShowNotification displays a toast message over the window (top
// right) and auto-dismisses it. Safe to call from any goroutine;
// a new notification replaces the active one. With a registered
// toast layer (see RegisterToastLayer) the toast does not block
// clicks on the UI below.
func ShowNotification(window fyne.Window, ntype NotificationType, message string) {
	if window == nil {
		return
	}

	style := notificationStyles[ntype]

	label := canvas.NewText(message, color.White)
	label.TextSize = fyne.CurrentApp().Settings().Theme().Size(
		theme.SizeNameText,
	)

	width := notificationPadX*2 + notificationIconSize + notificationGap +
		label.MinSize().Width

	// Toast body: colored rounded bar + icon + message.
	toast := container.NewWithoutLayout()

	bg := canvas.NewRectangle(style.background)
	bg.CornerRadius = labButtonRadius
	bg.Move(fyne.NewPos(0, 0))
	bg.Resize(fyne.NewSize(width, notificationHeight))
	toast.Add(bg)

	icon := canvas.NewImageFromResource(
		theme.NewColoredResource(style.icon, labIconOnPrimary),
	)
	icon.Resize(fyne.NewSquareSize(notificationIconSize))
	icon.Move(fyne.NewPos(
		notificationPadX,
		(notificationHeight-notificationIconSize)/2,
	))
	toast.Add(icon)

	label.Move(fyne.NewPos(
		notificationPadX+notificationIconSize+notificationGap,
		(notificationHeight-label.MinSize().Height)/2,
	))
	toast.Add(label)

	// Position: top right, below the header.
	canvas := window.Canvas()

	canvasSize := canvas.Size()
	toast.Move(fyne.NewPos(
		canvasSize.Width-width-notificationMargin,
		notificationTop,
	))
	toast.Resize(fyne.NewSize(width, notificationHeight))

	// Prefer the non-blocking toast layer; the overlay stack is the
	// fallback for windows without one.
	layer := floatingLayer(window.Canvas())

	var current activeToast

	if layer != nil {
		current = activeToast{obj: toast, inLayer: true}
	} else {
		current = activeToast{obj: container.NewWithoutLayout(toast)}
	}

	// Replace any active toast on this window.
	activeNotifications.Lock()
	previous := activeNotifications.toasts[window]
	activeNotifications.toasts[window] = current
	activeNotifications.Unlock()

	if previous.obj != nil {
		removeToast(window, previous)
	}

	if current.inLayer {
		layer.Add(current.obj)
	} else {
		canvas.Overlays().Add(current.obj)
	}

	// Auto-dismiss — only if still the active toast.
	time.AfterFunc(notificationDuration, func() {
		fyne.Do(func() {
			activeNotifications.Lock()
			latest := activeNotifications.toasts[window]

			if latest != current {
				activeNotifications.Unlock()
				return
			}

			delete(activeNotifications.toasts, window)
			activeNotifications.Unlock()

			removeToast(window, latest)
		})
	})
}
