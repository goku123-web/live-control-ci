package basler

import (
	"errors"
	"image"
	"testing"
)

// Tests on a zero-value Camera: every guard below returns before
// any Pylon call, so they run without the SDK being initialized.
func TestConnectWithoutInit(t *testing.T) {
	c := &Camera{}

	if err := c.Connect(); err == nil {
		t.Fatal("Connect on uninitialized camera: want error, got nil")
	}
}

func TestStartGrabbingWithoutInit(t *testing.T) {
	c := &Camera{}

	if err := c.StartGrabbing(); err == nil {
		t.Fatal("StartGrabbing on uninitialized camera: want error, got nil")
	}
}

func TestRetrieveFrameWithoutStream(t *testing.T) {
	c := &Camera{}

	if _, err := c.RetrieveFrame(); err == nil {
		t.Fatal("RetrieveFrame without acquisition: want error, got nil")
	}
}

func TestStopGrabbingWithoutStreamIsNoop(t *testing.T) {
	c := &Camera{}

	if err := c.StopGrabbing(); err != nil {
		t.Errorf("StopGrabbing on idle camera = %v, want nil", err)
	}
}

func TestCloseWithoutInitIsNoop(t *testing.T) {
	c := &Camera{}

	if err := c.Close(); err != nil {
		t.Errorf("Close on uninitialized camera = %v, want nil", err)
	}
	if c.IsConnected() {
		t.Error("IsConnected = true, want false")
	}
}

// TestCameraLifecycle runs the full connect → grab → stop cycle
// against the Pylon camera emulator that New() enables
// (PYLON_CAMEMU=1). It skips when no emulated or physical device
// shows up.
func TestCameraLifecycle(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if c.IsConnected() {
		t.Error("IsConnected before Connect = true, want false")
	}
	if err := c.StartGrabbing(); err == nil {
		t.Fatal("StartGrabbing before Connect: want error, got nil")
	}

	if err := c.Connect(); err != nil {
		if errors.Is(err, ErrNoCameraFound) {
			t.Skip("no camera (emulated or physical) available")
		}
		t.Fatalf("Connect: %v", err)
	}
	defer c.Close()

	if !c.IsConnected() {
		t.Fatal("IsConnected after Connect = false, want true")
	}

	// Connect is idempotent: reconnecting on a live camera is a
	// no-op, not an error.
	if err := c.Connect(); err != nil {
		t.Fatalf("second Connect: %v", err)
	}

	if err := c.StartGrabbing(); err != nil {
		t.Fatalf("StartGrabbing: %v", err)
	}

	// A few frames exercise the buffer requeue path, not just the
	// first grab.
	for i := range 3 {
		frame, err := c.RetrieveFrame()
		if err != nil {
			t.Fatalf("RetrieveFrame %d: %v", i, err)
		}

		b := frame.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			t.Fatalf("frame %d size = %dx%d, want non-zero", i, b.Dx(), b.Dy())
		}

		// RetrieveFrame decodes by the negotiated pixel format.
		if c.pixelFormat == "Mono8" {
			if _, ok := frame.(*image.Gray); !ok {
				t.Fatalf("frame %d type = %T, want *image.Gray for %s", i, frame, c.pixelFormat)
			}
		} else if _, ok := frame.(*image.RGBA); !ok {
			t.Fatalf("frame %d type = %T, want *image.RGBA for %s", i, frame, c.pixelFormat)
		}
	}

	if err := c.StopGrabbing(); err != nil {
		t.Fatalf("StopGrabbing: %v", err)
	}

	if _, err := c.RetrieveFrame(); err == nil {
		t.Error("RetrieveFrame after StopGrabbing: want error, got nil")
	}
	if err := c.Disconnect(); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if c.IsConnected() {
		t.Error("IsConnected after Disconnect = true, want false")
	}
}
