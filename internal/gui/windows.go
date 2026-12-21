package gui

import (
	"fyne.io/fyne/v2"

	"github.com/live-control/internal/camera/basler"
	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/session"
)

func NewWindow(
	myApp fyne.App,
	camera *basler.Camera,
	microscopeController *microscope.Controller,
	sessions *session.Manager,
) fyne.Window {

	window := myApp.NewWindow("Micalys Live Control - Lab")

	window.Resize(fyne.NewSize(1280, 620))

	// Set dashboard as main window content.
	dashboard := NewDashboard(window, camera, microscopeController, sessions)

	window.SetContent(dashboard)

	return window
}
