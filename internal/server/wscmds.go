package server

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"github.com/live-control/internal/microscope"
)

func (s *Server) RunControlCommand(command string, value *float64, x, y *float64) (string, error) {

	// Camera switching works without the microscope serial link.
	if command == "switch-camera" {

		if s.Switcher == nil {
			return "", fmt.Errorf("camera switcher is not available")
		}

		name, err := s.Switcher.Toggle()

		if err != nil {
			return "", err
		}

		if name == "webcam" {
			s.Microscope.SetBrightnessLED(1, 100)
		} else {
			s.Microscope.SetBrightnessLED(1, 0)
		}

		return "camera: " + name, nil
	}

	if s.Microscope == nil {
		return "", fmt.Errorf("microscope controller is not available")
	}

	// The instrument-side operator connects the serial link from
	// the desktop GUI; the web client only rides along.
	if !s.Microscope.IsConnected() {
		return "", fmt.Errorf(
			"microscope is not connected on the instrument",
		)
	}

	switch command {

	// Relative stage movement: value is the signed step
	// (step size from the web UI, sign from the +/- button).
	case "move-x", "move-y", "move-z":

		if value == nil || *value == 0 {
			return "", fmt.Errorf(
				"move command needs a non-zero step value",
			)
		}

		if command == "move-x" {
			return s.Microscope.MoveX(*value)
		}

		if command == "move-y" {
			return s.Microscope.MoveY(*value)
		}

		return s.Microscope.MoveZ(*value)

	// Autofocus sweeps the stage and reports the Z it settled on.
	// Frames come from the live camera feed. Concurrent sweeps are
	// rejected inside the microscope package (focusBusy).
	case "coarse-focus", "fine-focus":

		if s.Camera == nil {
			return "", fmt.Errorf("camera is not available for autofocus")
		}

		focus := s.Microscope.CourseFocus

		if command == "fine-focus" {
			focus = s.Microscope.FineFocus
		}

		z, err := focus(s.Camera.RetrieveFrame)

		if err != nil {
			return "", err
		}

		return fmt.Sprintf("focused at Z %.0f", z), nil

	// Home Z first, then XY — same order as the desktop GUI.
	case "home":

		responseZ, err := s.Microscope.HomeZ()

		if err != nil {
			return "", fmt.Errorf("home Z: %w", err)
		}

		responseXY, err := s.Microscope.HomeXY()

		if err != nil {
			return "", fmt.Errorf("home XY: %w", err)
		}

		return responseZ + " " + responseXY, nil

	// Overview capture: preps the stage, drives the overview
	// camera and saves ws_slot1.jpg on the instrument. The slowest
	// command here — the busy guard keeps other commands out
	// while it runs.
	case "capture-overview":

		if s.Switcher != nil && s.Switcher.ActiveName() == "webcam" {
			_, err := s.Switcher.Toggle()

			if err != nil {
				return "", err
			}
		}

		if err := s.Microscope.Task2(); err != nil {
			return "", err
		}

		return "overview captured", nil

	// Click-to-move: the web UI reports the click in slide-map
	// pixels; the calibration fit turns that into an absolute
	// stage move. The stage's slide-map position rides back to
	// the UI on the control-response (see WebSocketHandler).
	case "gotopx-XY":

		if x == nil || y == nil {
			return "", fmt.Errorf(
				"gotopx-XY needs pixel coordinates",
			)
		}

		stageX, stageY, err := s.Microscope.ConvertPXtoUM(*x, *y)

		if err != nil {
			return "", err
		}

		return fmt.Sprintf(
			"moved to X %.0f Y %.0f", stageX, stageY,
		), nil

	// Position readback — no movement, just lets the UI place
	// the stage marker on the slide map.
	case "position":

		stageX, stageY, err := s.Microscope.CurrentXY()

		if err != nil {
			return "", err
		}

		return fmt.Sprintf("X %.0f Y %.0f", stageX, stageY), nil
	}

	return "", fmt.Errorf("unknown command: %s", command)
}

func (s *Server) SlideImage() (string, error) {

	data, err := os.ReadFile(microscope.DataFilePath("ws.jpg"))

	if err != nil {
		// Second location: the seeded template copy rather than the
		// DATA_FOLDER write dir.
		data, err = os.ReadFile(filepath.Join(microscope.InputFolder(), "ws.jpg"))
	}

	if err != nil {
		return "", fmt.Errorf(
			"no slide image yet — capture an overview first",
		)
	}

	return "data:image/jpeg;base64," +
		base64.StdEncoding.EncodeToString(data), nil
}
