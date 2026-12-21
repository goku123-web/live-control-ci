package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/streaming"
)

func TestRunControlCommandErrors(t *testing.T) {
	cases := []struct {
		name    string
		server  *Server
		command string
		wantErr string
	}{
		{
			name:    "no microscope",
			server:  &Server{},
			command: "move-x",
			wantErr: "microscope controller is not available",
		},
		{
			name:    "microscope not connected",
			server:  &Server{Microscope: &microscope.Controller{}},
			command: "move-x",
			wantErr: "microscope is not connected on the instrument",
		},
		{
			name:    "no switcher",
			server:  &Server{Microscope: &microscope.Controller{}},
			command: "switch-camera",
			wantErr: "camera switcher is not available",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.server.RunControlCommand(tc.command, nil, nil, nil)

			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

type fakeCam struct {
	starts, stops int
}

func (f *fakeCam) StartGrabbing() error {
	f.starts++
	return nil
}

func (f *fakeCam) RetrieveFrame() (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 4, 4)), nil
}

func (f *fakeCam) StopGrabbing() error {
	f.stops++
	return nil
}

func TestRunControlCommandSwitchCamera(t *testing.T) {
	webcam := &fakeCam{}

	s := &Server{
		Microscope: &microscope.Controller{},
		Switcher:   streaming.NewSwitcher(&fakeCam{}, webcam),
	}

	msg, err := s.RunControlCommand("switch-camera", nil, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg != "camera: webcam" {
		t.Errorf("first switch = %q, want %q", msg, "camera: webcam")
	}
	if webcam.starts != 1 {
		t.Errorf("webcam StartGrabbing calls = %d, want 1", webcam.starts)
	}

	msg, err = s.RunControlCommand("switch-camera", nil, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg != "camera: basler" {
		t.Errorf("second switch = %q, want %q", msg, "camera: basler")
	}
	if webcam.stops != 1 {
		t.Errorf("webcam StopGrabbing calls = %d, want 1", webcam.stops)
	}
}

func TestSlideImageMissing(t *testing.T) {
	t.Setenv("INPUT_FOLDER", t.TempDir())

	s := &Server{}

	if _, err := s.SlideImage(); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSlideImageReturnsDataURL(t *testing.T) {
	dir := t.TempDir()
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3}

	if err := os.WriteFile(filepath.Join(dir, "ws.jpg"), jpeg, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("INPUT_FOLDER", dir)

	s := &Server{}

	dataURL, err := s.SlideImage()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	const prefix = "data:image/jpeg;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		t.Fatalf("data URL = %q, want prefix %q", dataURL, prefix)
	}

	decoded, err := base64.StdEncoding.DecodeString(
		strings.TrimPrefix(dataURL, prefix),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, jpeg) {
		t.Error("decoded bytes differ from the captured file")
	}
}
