package gui

import (
	"fmt"
	"image"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/live-control/internal/camera/basler"
	"github.com/live-control/internal/gui/component"
	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/session"
)

func NewDashboard(
	window fyne.Window,
	camera *basler.Camera,
	microscopeController *microscope.Controller,
	sessions *session.Manager,
) fyne.CanvasObject {

	title := widget.NewLabel("Micalys Live Control · Lab")
	title.TextStyle = fyne.TextStyle{Bold: true}
	status := widget.NewLabel("Camera Status: Connecting...")
	message := widget.NewLabel("Connecting to camera automatically...")

	// Initial placeholder image.
	placeholder := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 640; x++ {
			placeholder.Set(x, y, color.Black)
		}
	}

	preview := canvas.NewImageFromImage(placeholder)
	preview.FillMode = canvas.ImageFillContain

	// The camera connects automatically when the dashboard opens —
	// there is no manual connect / disconnect control for it.
	var streamStop chan struct{}

	// Control section of the live view page.
	microscopePanel := NewMicroscopeControls(
		window, microscopeController, camera, sessions,
	)

	// Display the disconnected state.
	showDisconnected := func(msg string) {
		status.SetText("Camera Status: Not Connected")
		message.SetText(msg)

		preview.Image = placeholder
		preview.Refresh()
	}

	// Start continuous camera feed.
	startStream := func() {

		// Start Pylon acquisition only once.
		if err := camera.StartGrabbing(); err != nil {
			camera.Disconnect()

			showDisconnected(
				fmt.Sprintf("Could not start camera stream: %v", err),
			)

			component.ShowNotification(window,
				component.NotificationError,
				"Could not start camera stream",
			)

			return
		}

		stop := make(chan struct{})
		streamStop = stop

		status.SetText("Camera Status: Connected")
		message.SetText("Continuous live feed running.")

		go func() {
			for {
				select {
				case <-stop:
					return
				default:
				}

				frame, err := camera.RetrieveFrame()

				if err != nil {
					// A timeout is not necessarily a camera failure.
					if err.Error() == "frame retrieval timeout" {
						continue
					}

					camera.Disconnect()

					fyne.Do(func() {
						if streamStop != stop {
							return
						}

						streamStop = nil

						showDisconnected(
							fmt.Sprintf("Camera stream error: %v", err),
						)

						component.ShowNotification(window,
							component.NotificationError,
							"Camera stream error",
						)
					})

					return
				}

				fyne.Do(func() {
					if streamStop != stop {
						return
					}

					preview.Image = frame
					preview.Refresh()
				})
			}
		}()
	}

	// ---------------------------------------------------------
	// Shell layout: header + collapsible sidebar + two pages.
	// Remote access opens by default; Live view is the second
	// sidebar entry. Old UI that is not part of the new layout
	// stays commented out below — logic is unchanged.
	// ---------------------------------------------------------

	// Header: app identity + camera status + technician info.
	// subtitle := widget.NewLabel("MedPrime Lab 1 · Micalys Scanner 1")

	// Micalys navbar logo, as on the web UI.
	appIcon := component.NewMicalysLogo(38)

	// avatarBg := canvas.NewRectangle(color.NRGBA{R: 226, G: 222, B: 250, A: 255})
	avatarText := canvas.NewText("T", component.LiveAccentColor)
	avatarText.TextStyle = fyne.TextStyle{Bold: true}
	avatarText.Alignment = fyne.TextAlignCenter
	// avatar := container.NewGridWrap(
	// 	fyne.NewSize(36, 36),
	// 	container.NewStack(avatarBg, avatarText),
	// )

	// technician := container.NewVBox(
	// 	widget.NewLabel("Technician Name"),
	// 	widget.NewLabel("Lab technician"),
	// )

	header := container.NewVBox(
		container.NewBorder(
			nil, nil, nil,
			// container.NewHBox(status, avatar, technician),
			container.NewHBox(status),
			// container.NewHBox(appIcon, container.NewVBox(title, subtitle)),
			container.NewHBox(appIcon, container.NewVBox(title)),
		),
		widget.NewSeparator(),
		// message is not part of the new layout — the connect /
		// disconnect logic still updates it, so it stays here
		// commented out:
		// message,
	)

	// Sidebar: Remote access (default) + Live view + Collapse.
	remoteNavButton := component.NewLabNavItem(
		"Remote access", theme.ComputerIcon(), nil,
	)
	liveNavButton := component.NewLabNavItem(
		"Live view", theme.MediaVideoIcon(), nil,
	)

	// Invisible spacer row that keeps the sidebar at a fixed width.
	sidebarWidth := container.NewGridWrap(
		fyne.NewSize(190, 1),
		canvas.NewRectangle(color.Transparent),
	)

	collapseButton := widget.NewButtonWithIcon("Collapse", theme.MenuIcon(), nil)
	expandButton := widget.NewButtonWithIcon("", theme.MenuIcon(), nil)

	sidebar := container.NewStack(
		canvas.NewRectangle(component.LiveSidebarBg),
		container.NewBorder(
			nil,
			container.NewVBox(sidebarWidth, widget.NewSeparator(), collapseButton),
			nil, nil,
			container.NewPadded(container.NewVBox(
				remoteNavButton,
				liveNavButton,
			)),
		),
	)

	collapsedSidebar := container.NewStack(
		canvas.NewRectangle(component.LiveSidebarBg),
		container.NewVBox(expandButton),
	)

	// Slot the sidebar sits in — Collapse swaps its content for the
	// narrow strip, Expand swaps it back.
	sidebarSlot := container.NewStack(sidebar)

	// Live view page: feed on the left, control section on the
	// right. The panel pins its session controls to the bottom and
	// scrolls its own movement groups — no outer scroll needed.
	liveView := container.NewBorder(
		nil, nil, nil,
		microscopePanel,
		preview,
	)

	livePage := container.NewStack(
		canvas.NewRectangle(component.LivePageBg),
		liveView,
	)

	// Remote access page: email + code generation + access table.
	remotePage := newRemoteAccessView(window, sessions)

	// A doctor's slide request from the web UI opens the
	// take-control modal over whatever page is showing; a revoke
	// from the web UI closes it again. Requests arrive on server
	// goroutines — fyne.Do schedules the modal work onto the UI
	// thread, so dismissRequestModal is only touched on the main
	// goroutine.
	var dismissRequestModal func()

	// notifyRequestClosed tells the browser the lab ended the
	// request cycle without the doctor revoking (✕, outside tap or
	// Take Control), so its toggle returns to "Request slide". The
	// write goes through the session manager; without a connected
	// doctor it is a no-op.
	notifyRequestClosed := func() {
		dismissRequestModal = nil

		go sessions.NotifyWeb("slide-request-closed", "")
	}

	sessions.AddSlideRequestNotifier(func(doctor string) {
		fyne.Do(func() {
			dismissRequestModal = component.ShowModal(window,
				"Slide request",
				doctor+" requests the slide. Take control of the microscope?",
				notifyRequestClosed,
				component.ModalButton{
					Text:    "Take Control",
					Variant: component.ButtonSecondary,
					OnTapped: func() {
						// Hands the microscope back to the
						// technician; the browser is told its
						// control was taken.
						go sessions.TakeControl()
					},
				},
			)
		})
	})

	sessions.AddSlideRevokeNotifier(func() {
		fyne.Do(func() {
			if dismissRequestModal == nil {
				return
			}

			dismissRequestModal()
			dismissRequestModal = nil
		})
	})

	views := container.NewStack(remotePage, livePage)

	var shell *fyne.Container

	toggleSidebar := func() {
		if sidebarSlot.Objects[0] == sidebar {
			sidebarSlot.Objects = []fyne.CanvasObject{collapsedSidebar}
		} else {
			sidebarSlot.Objects = []fyne.CanvasObject{sidebar}
		}

		sidebarSlot.Refresh()
	}

	collapseButton.OnTapped = toggleSidebar
	expandButton.OnTapped = toggleSidebar

	selectView := func(view string) {
		remoteNavButton.Selected = view == "remote"
		liveNavButton.Selected = view == "live"

		remoteNavButton.Refresh()
		liveNavButton.Refresh()

		if view == "remote" {
			remotePage.Show()
			livePage.Hide()

			return
		}

		remotePage.Hide()
		livePage.Show()
	}

	remoteNavButton.OnTapped = func() { selectView("remote") }
	liveNavButton.OnTapped = func() { selectView("live") }

	shell = container.NewBorder(header, nil, sidebarSlot, nil, views)

	// Remote access is open by default.
	selectView("remote")

	// Automatically connect when the dashboard opens.
	go func() {

		err := camera.Connect()

		fyne.Do(func() {

			if err != nil {
				showDisconnected(
					fmt.Sprintf("Camera not connected: %v", err),
				)

				component.ShowNotification(window,
					component.NotificationError,
					"Camera not connected",
				)

				return
			}

			// Automatically show live camera feed.
			startStream()
		})
	}()

	// Toast layer floats above the shell. It must live in the
	// content, not the overlay stack — overlays are modal in Fyne
	// and would block every button for the toast's lifetime.
	toastLayer := container.NewWithoutLayout()

	component.RegisterToastLayer(window, toastLayer)

	return container.NewStack(shell, toastLayer)
}
