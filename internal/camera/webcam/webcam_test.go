package webcam

import (
	"image"
	"os"
	"strconv"
	"testing"
)

func TestNewFromEnvDefaultsToOne(t *testing.T) {
	if c := NewFromEnv(); c.index != 1 {
		t.Errorf("index = %d, want default 1", c.index)
	}
}

func TestNewFromEnvParsesIndex(t *testing.T) {
	t.Setenv("WEBCAM_INDEX", "3")

	if c := NewFromEnv(); c.index != 3 {
		t.Errorf("index = %d, want 3", c.index)
	}
}

func TestNewFromEnvIgnoresInvalidIndex(t *testing.T) {
	t.Setenv("WEBCAM_INDEX", "not-a-number")

	if c := NewFromEnv(); c.index != 1 {
		t.Errorf("index = %d, want fallback 1", c.index)
	}
}

func TestRetrieveFrameRequiresGrabbing(t *testing.T) {
	c := NewFromEnv()

	if _, err := c.RetrieveFrame(); err == nil {
		t.Fatal("RetrieveFrame without StartGrabbing: want error, got nil")
	}
}

func TestStopGrabbingWhenStoppedIsNoop(t *testing.T) {
	c := NewFromEnv()

	if err := c.StopGrabbing(); err != nil {
		t.Errorf("StopGrabbing on idle camera = %v, want nil", err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("Close on idle camera = %v, want nil", err)
	}
}

// firstVideoIndex returns the index of the first /dev/video device,
// or false when none exists (CI containers, machines without a
// webcam).
func firstVideoIndex() (int, bool) {
	for i := range 16 {
		if _, err := os.Stat("/dev/video" + strconv.Itoa(i)); err == nil {
			return i, true
		}
	}
	return 0, false
}

func TestGrabLoopWithDevice(t *testing.T) {
	index, ok := firstVideoIndex()
	if !ok {
		t.Skip("no /dev/video device available")
	}

	c := &Camera{index: index}

	if err := c.StartGrabbing(); err != nil {
		// The node exists but is busy or is a metadata-only node.
		t.Skipf("video device %d not openable: %v", index, err)
	}
	defer c.Close()

	// StartGrabbing is idempotent: the stream switcher may call it
	// while the camera is already grabbing.
	if err := c.StartGrabbing(); err != nil {
		t.Fatalf("second StartGrabbing: %v", err)
	}

	var frame image.Image
	var err error

	// The first read after opening can fail while the camera warms
	// up, so retry a few times before giving up.
	for range 5 {
		frame, err = c.RetrieveFrame()
		if err == nil {
			break
		}
	}
	if err != nil {
		// Same semantics as the stream switcher: a device that
		// never delivers frames is unavailable, not a test bug.
		t.Skipf("video device %d delivered no frame: %v", index, err)
	}

	b := frame.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("frame size = %dx%d, want non-zero", b.Dx(), b.Dy())
	}

	if err := c.StopGrabbing(); err != nil {
		t.Fatalf("StopGrabbing: %v", err)
	}

	if _, err := c.RetrieveFrame(); err == nil {
		t.Error("RetrieveFrame after StopGrabbing: want error, got nil")
	}

	// A stop cycle must not leave the camera unusable.
	if err := c.StartGrabbing(); err != nil {
		t.Fatalf("StartGrabbing after stop: %v", err)
	}
}
