package gui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/live-control/internal/camera/basler"
	"github.com/live-control/internal/gui/component"
	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/session"
)

func NewMicroscopeControls(
	window fyne.Window,
	controller *microscope.Controller,
	camera *basler.Camera,
	sessions *session.Manager,
) fyne.CanvasObject {

	status := widget.NewLabel("Microscope disconnected")
	ownerLabel := widget.NewLabel("")
	position := widget.NewLabel("Position: --")

	takeControlButton := component.NewLabButton("Take Control", nil, component.ButtonSecondary, component.ButtonSizeMedium, nil)
	takeControlButton.Tooltip = "Take the microscope back from the doctor"
	takeControlButton.Hide()

	releaseButton := component.NewLabButton("Release Control", nil, component.ButtonError, component.ButtonSizeMedium, nil)
	releaseButton.Tooltip = "Hand the microscope to the doctor"
	releaseButton.Show()

	stepEntry := widget.NewEntry()
	stepEntry.SetText("10")

	xEntry := widget.NewEntry()
	xEntry.SetText("0")

	yEntry := widget.NewEntry()
	yEntry.SetText("0")

	zEntry := widget.NewEntry()
	zEntry.SetText("0")

	connectButton := component.NewLabButton("Connect Microscope", nil, component.ButtonPrimary, component.ButtonSizeMedium, nil)

	// Run serial operations in a background goroutine.
	runOperation := func(operation func() (string, error)) {
		go func() {
			if sessions.Owner() != "" {
				fyne.Do(func() {
					status.SetText("Control is with the doctor — take control first")

					component.ShowNotification(window,
						component.NotificationWarning,
						"Control is with the doctor — take control first",
					)
				})
				return
			}

			response, err := operation()

			fyne.Do(func() {
				if err != nil {
					status.SetText("Error: " + err.Error())

					component.ShowNotification(window,
						component.NotificationError,
						err.Error(),
					)

					return
				}

				status.SetText("Command successful: " + response)
			})
		}()
	}

	// Connect / Disconnect.
	connectButton.OnTapped = func() {
		if controller.IsConnected() {
			go func() {
				if sessions.Owner() != "" {
					fyne.Do(func() {
						status.SetText("Control is with the doctor — take control first")
					})
					return
				}

				err := controller.Disconnect()

				fyne.Do(func() {
					if err != nil {
						status.SetText("Disconnect error: " + err.Error())

						component.ShowNotification(window,
							component.NotificationError,
							"Microscope disconnect error",
						)

						return
					}

					status.SetText("Microscope disconnected")
					connectButton.SetText("Connect Microscope")
					position.SetText("Position: --")

					component.ShowNotification(window,
						component.NotificationSuccess,
						"Microscope disconnected",
					)
				})
			}()

			return
		}

		go func() {
			if sessions.Owner() != "" {
				fyne.Do(func() {
					status.SetText("Control is with the doctor — take control first")
				})
				return
			}

			err := controller.Connect()

			fyne.Do(func() {
				if err != nil {
					status.SetText("Connection error: " + err.Error())

					component.ShowNotification(window,
						component.NotificationError,
						"Microscope connection error",
					)

					return
				}

				status.SetText("Microscope connected")
				connectButton.SetText("Disconnect Microscope")

				component.ShowNotification(window,
					component.NotificationSuccess,
					"Microscope connected",
				)
			})

			if err == nil {
				pos, posErr := controller.GetPosition()

				fyne.Do(func() {
					if posErr != nil {
						status.SetText("Connected, but position read failed: " + posErr.Error())
						return
					}

					position.SetText("Position: " + pos)
				})
			}
		}()
	}

	// Parse relative movement step.
	getStep := func() (float64, error) {
		step, err := strconv.ParseFloat(stepEntry.Text, 64)
		if err != nil {
			return 0, fmt.Errorf("enter a valid movement step")
		}

		return step, nil
	}

	// Relative movement buttons.
	move := func(axis string, direction float64) {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		step, err := getStep()
		if err != nil {
			status.SetText(err.Error())
			return
		}

		step *= direction

		runOperation(func() (string, error) {
			switch axis {
			case "X":
				return controller.MoveX(step)
			case "Y":
				return controller.MoveY(step)
			case "Z":
				return controller.MoveZ(step)
			}

			return "", fmt.Errorf("unknown axis: %s", axis)
		})
	}

	// Stage and lens pads — icon-only chevron buttons like the web
	// design: arrows around a home button. Tooltips carry the
	// meaning the icons alone do not. Directions match the web: the
	// up chevron sends −1, the down chevron +1.
	xMinus := component.NewLabButton("", component.ChevronLeftIcon, component.ButtonPrimary, component.ButtonSizeMedium, func() {
		move("X", -1)
	})
	xMinus.Tooltip = "Move stage left (X −)"

	xPlus := component.NewLabButton("", component.ChevronRightIcon, component.ButtonPrimary, component.ButtonSizeMedium, func() {
		move("X", 1)
	})
	xPlus.Tooltip = "Move stage right (X +)"

	yUp := component.NewLabButton("", component.ChevronUpIcon, component.ButtonPrimary, component.ButtonSizeMedium, func() {
		move("Y", -1)
	})
	yUp.Tooltip = "Move stage up (Y −)"

	yDown := component.NewLabButton("", component.ChevronDownIcon, component.ButtonPrimary, component.ButtonSizeMedium, func() {
		move("Y", 1)
	})
	yDown.Tooltip = "Move stage down (Y +)"

	zUp := component.NewLabButton("", component.ChevronUpIcon, component.ButtonPrimary, component.ButtonSizeMedium, func() {
		move("Z", -1)
	})
	zUp.Tooltip = "Move Z up (Z −)"

	zDown := component.NewLabButton("", component.ChevronDownIcon, component.ButtonPrimary, component.ButtonSizeMedium, func() {
		move("Z", 1)
	})
	zDown.Tooltip = "Move Z down (Z +)"

	// Absolute positioning.
	gotoAxis := func(axis string, entry *widget.Entry) {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		target, err := strconv.ParseFloat(entry.Text, 64)
		if err != nil {
			status.SetText("Enter a valid " + axis + " position")
			return
		}

		runOperation(func() (string, error) {
			switch axis {
			case "X":
				return controller.GotoX(target)
			case "Y":
				return controller.GotoY(target)
			case "Z":
				return controller.GotoZ(target)
			}

			return "", fmt.Errorf("unknown axis: %s", axis)
		})
	}

	gotoXButton := widget.NewButton("Go To X", func() {
		gotoAxis("X", xEntry)
	})

	gotoYButton := widget.NewButton("Go To Y", func() {
		gotoAxis("Y", yEntry)
	})

	gotoZButton := widget.NewButton("Go To Z", func() {
		gotoAxis("Z", zEntry)
	})

	// Read current position.
	getPositionButton := widget.NewButton("Get Position", func() {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		runOperation(func() (string, error) {
			pos, err := controller.GetPosition()

			if err == nil {
				fyne.Do(func() {
					position.SetText("Position: " + pos)
				})
			}

			return pos, err
		})
	})

	// Home microscope: Z first, then XY.
	homeButton := component.NewLabButton("", theme.HomeIcon(), component.ButtonSecondary, component.ButtonSizeMedium, func() {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		status.SetText("Homing microscope...")

		runOperation(func() (string, error) {
			responseZ, err := controller.HomeZ()
			if err != nil {
				return "", err
			}

			responseXY, err := controller.HomeXY()
			if err != nil {
				return "", err
			}

			return responseZ + " " + responseXY, nil
		})
	})
	homeButton.Tooltip = "Home stage — Z first, then XY"

	// Home Z microscope : Only z position set home
	homezButton := component.NewLabButton("", theme.HomeIcon(), component.ButtonSecondary, component.ButtonSizeMedium, func() {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		status.SetText("Homing microscope...")

		runOperation(func() (string, error) {
			responseZ, err := controller.HomeZ()
			if err != nil {
				return "", err
			}

			return responseZ, nil
		})
	})
	homezButton.Tooltip = "Home Z only"

	// Capture overview image using Task2.
	captureButton := widget.NewButton("Capture", func() {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		status.SetText("Capturing overview...")

		go func() {
			if sessions.Owner() != "" {
				fyne.Do(func() {
					status.SetText("Control is with the doctor — take control first")
				})
				return
			}

			err := controller.Task2()

			fyne.Do(func() {
				if err != nil {
					status.SetText("Capture error: " + err.Error())
					return
				}

				status.SetText("Overview captured successfully")
			})
		}()
	})

	// Autofocus: coarse finds the tissue plane over the configured window,
	// fine sharpens around the current Z. Frames come from the live Basler
	// preview stream - it keeps running, so the sweep is visible live.
	grabFrame := func() (image.Image, error) {
		return camera.RetrieveFrame()
	}

	courseFocusButton := component.NewLabButton("Coarse Focus", nil, component.ButtonPrimary, component.ButtonSizeMedium, nil)
	fineFocusButton := component.NewLabButton("Fine Focus", nil, component.ButtonPrimary, component.ButtonSizeMedium, nil)

	runFocus := func(focus func() (float64, error)) {
		if !controller.IsConnected() {
			status.SetText("Connect microscope first")
			return
		}

		courseFocusButton.Disable()
		fineFocusButton.Disable()
		status.SetText("Focusing...")

		go func() {
			if sessions.Owner() != "" {
				fyne.Do(func() {
					courseFocusButton.Enable()
					fineFocusButton.Enable()
					status.SetText("Control is with the doctor — take control first")
				})
				return
			}

			bestZ, err := focus()

			fyne.Do(func() {
				courseFocusButton.Enable()
				fineFocusButton.Enable()

				if err != nil {
					status.SetText("Focus error: " + err.Error())
					return
				}

				status.SetText(fmt.Sprintf("Focused at Z %.0f", bestZ))
			})
		}()
	}

	courseFocusButton.OnTapped = func() {
		runFocus(func() (float64, error) {
			return controller.CourseFocus(grabFrame)
		})
	}

	fineFocusButton.OnTapped = func() {
		runFocus(func() (float64, error) {
			return controller.FineFocus(grabFrame)
		})
	}

	// Lock the whole panel while the doctor holds control; Take
	// Control hands it back to the technician.
	controlButtons := []component.ControlButton{
		connectButton,
		captureButton,
		homeButton,
		homezButton,
		courseFocusButton,
		fineFocusButton,
		xMinus, xPlus, yUp, yDown, zUp, zDown,
		gotoXButton, gotoYButton, gotoZButton,
		getPositionButton,
	}

	apply := func(owner string) {
		if owner == "" {
			ownerLabel.Hide()
			takeControlButton.Hide()

			for _, b := range controlButtons {
				b.Enable()
			}

			// Doctor connected but technician holds control —
			// offer to hand it over.
			if sessions.IsActive() {
				releaseButton.Show()
			} else {
				releaseButton.Hide()
			}

			return
		}

		ownerLabel.SetText("Controlled by: " + owner)
		ownerLabel.Show()
		takeControlButton.Show()
		releaseButton.Hide()

		for _, b := range controlButtons {
			b.Disable()
		}
	}

	// Owner changes arrive from server goroutines.
	sessions.AddGUINotifier(func(owner string) {
		fyne.Do(func() {
			apply(owner)
		})
	})

	apply(sessions.Owner())

	takeControlButton.OnTapped = func() {
		go sessions.TakeControl()
	}

	releaseButton.OnTapped = func() {
		go func() {
			if err := sessions.ReleaseControl(); err != nil {
				fyne.Do(func() {
					status.SetText(err.Error())

					component.ShowNotification(window,
						component.NotificationError,
						err.Error(),
					)
				})
			}
		}()
	}

	// ---------------------------------------------------------
	// Control section layout — mirrors the web controls card:
	//   Top:    connect / disconnect microscope.
	//   Middle: focus toolbar row; stage pad beside the lens (Z)
	//           stack in its gray well.
	//   Last:   owner, take / return control, disconnect.
	// Previous UI that is not part of the new layout stays
	// commented out below — logic is unchanged.
	// ---------------------------------------------------------

	// Panel width — the web sidebar's ~28% column.
	const panelMinWidth = 400.0

	// Top section: connect / disconnect microscope. The camera has
	// no control here — it connects automatically with the app.
	// VBox stretches it to the full panel width.
	topRow := connectButton

	// Focus section: heading on top, the two buttons side by side
	// below it at equal widths — the same shape as the other
	// sections.
	focusSection := container.NewVBox(
		component.NewLabHeading("Focus"),
		container.NewGridWithColumns(2, courseFocusButton, fineFocusButton),
	)

	// Stage pad — up / left / home / right / down.
	stagePad := container.NewGridWithColumns(3,
		layout.NewSpacer(), yUp, layout.NewSpacer(),
		xMinus, homeButton, xPlus,
		layout.NewSpacer(), yDown, layout.NewSpacer(),
	)

	// Lens (Z) pad inside the web's gray well (.z-stack): soft
	// gray rounded box so the shorter column reads as a group
	// instead of leftover space.
	lensWell := canvas.NewRectangle(
		color.NRGBA{R: 0xF5, G: 0xF6, B: 0xF8, A: 0xFF},
	)
	lensWell.StrokeColor = color.NRGBA{R: 0xE0, G: 0xE4, B: 0xEA, A: 0xFF}
	lensWell.StrokeWidth = 1
	lensWell.CornerRadius = 12

	// VBox keeps the two Z buttons square at their natural size —
	// the pad is never stretched by its container.
	lensPad := container.NewVBox(zUp, zDown)

	lensStack := container.NewStack(
		lensWell,
		container.NewPadded(lensPad),
	)

	// Stage pad at the left, lens well at the right — both at
	// their natural widths, headings aligned at the top.
	padRow := container.NewHBox(
		container.NewVBox(
			component.NewLabHeading("Stage (X/Y)"),
			stagePad,
		),
		layout.NewSpacer(),
		container.NewVBox(
			component.NewLabHeading("Lens (Z-axis)"),
			lensStack,
		),
	)

	// Last section: take / return control + disconnect.
	// Take Control spans the full width; Release Control (error
	// variant) sits below it — only one of the two is ever shown.
	controlRow := container.NewVBox(takeControlButton, releaseButton)

	disconnectButton := component.NewLabButton("Disconnect", nil, component.ButtonError, component.ButtonSizeMedium, nil)

	disconnectButton.OnTapped = func() {
		go func() {
			// Ends the doctor's web session: the browser is told,
			// the socket drops, and ownership falls back to the
			// technician through the manager's notifier.
			sessions.DisconnectDoctor("")
		}()
	}

	// Plain top-aligned stack: the Control heading, then the groups
	// in order with normal spacing.

	// Previous movement forms, kept out of the new layout:
	//
	// relativeControls := container.NewVBox(
	// 	widget.NewLabel("Relative Movement"),
	// 	widget.NewForm(
	// 		widget.NewFormItem("Movement Step", stepEntry),
	// 	),
	// 	container.NewGridWithColumns(2, xMinus, xPlus),
	// 	container.NewGridWithColumns(2, yDown, yUp),
	// 	container.NewGridWithColumns(2, zUp, zDown),
	// )
	//
	// absoluteControls := container.NewVBox(
	// 	widget.NewLabel("Absolute Position"),
	// 	widget.NewForm(
	// 		widget.NewFormItem("X Position", xEntry),
	// 		widget.NewFormItem("Y Position", yEntry),
	// 		widget.NewFormItem("Z Position", zEntry),
	// 	),
	// 	container.NewGridWithColumns(
	// 		3,
	// 		gotoXButton,
	// 		gotoYButton,
	// 		gotoZButton,
	// 	),
	// )

	// Fixed breathing room — the CSS margin-bottom between the
	// groups. (layout.NewSpacer would be flexible; this one stays
	// constant.)
	sectionGap := func(px float32) fyne.CanvasObject {
		return container.NewGridWrap(
			fyne.NewSize(1, px),
			canvas.NewRectangle(color.Transparent),
		)
	}

	// Three cards like the web side column: connect, movement
	// (focus + stage + lens), session.
	connectCard := component.NewLabCard("Connect", topRow)

	movementCard := component.NewLabCard("", container.NewVBox(
		focusSection,
		sectionGap(30),
		padRow,
	))

	sessionCard := component.NewLabCard("Session", container.NewVBox(
		ownerLabel,
		controlRow,
		disconnectButton,
	))

	// Width spacer: keeps the panel at the web sidebar's width even
	// when the content is narrower.
	widthSpacer := container.NewGridWrap(
		fyne.NewSize(panelMinWidth, 1),
		canvas.NewRectangle(color.Transparent),
	)

	panel := container.NewStack(
		canvas.NewRectangle(component.LivePageBg),
		container.New(
			layout.NewCustomPaddedLayout(16, 16, 16, 16),
			container.NewBorder(
				nil, widthSpacer, nil, nil,
				container.NewVBox(
					connectCard,
					sectionGap(18),

					movementCard,
					sectionGap(18),

					sessionCard,

					// --- Previous UI, not part of the new layout ---
					// status,
					// container.NewGridWithColumns(
					// 	3,
					// 	captureButton,
					// 	homeButton,
					// 	homezButton,
					// ),
					// relativeControls,
					// absoluteControls,
					// getPositionButton,
					// position,
				),
			),
		),
	)

	return panel
}
