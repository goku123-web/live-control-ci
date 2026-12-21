package streaming

import (
	"context"
	"errors"
	"image"
	"testing"
)

// fakeSource replaces a real camera for Switcher and CameraSource
// tests.
type fakeSource struct {
	startErr error
	readErr  error

	// onRead, when set, produces the frame for the nth RetrieveFrame
	// call (1-based). startErr/readErr are ignored while it is set.
	onRead func(call int) (image.Image, error)

	starts int
	reads  int
	stops  int
}

func (f *fakeSource) StartGrabbing() error {
	f.starts++
	return f.startErr
}

func (f *fakeSource) RetrieveFrame() (image.Image, error) {
	f.reads++
	if f.onRead != nil {
		return f.onRead(f.reads)
	}
	if f.readErr != nil {
		return nil, f.readErr
	}
	return grayFrame(64), nil
}

func (f *fakeSource) StopGrabbing() error {
	f.stops++
	return nil
}

func grayFrame(size int) *image.Gray {
	return &image.Gray{
		Pix:    make([]byte, size*size),
		Stride: size,
		Rect:   image.Rect(0, 0, size, size),
	}
}

func TestSwitcherDefaultsToBasler(t *testing.T) {
	basler, webcam := &fakeSource{}, &fakeSource{}

	s := NewSwitcher(basler, webcam)

	if s.ActiveName() != "basler" {
		t.Errorf("ActiveName = %q, want basler", s.ActiveName())
	}
	if s.Active() != FrameSource(basler) {
		t.Error("Active() does not return the Basler source")
	}
}

func TestSwitcherToggleRoundTrip(t *testing.T) {
	basler, webcam := &fakeSource{}, &fakeSource{}
	s := NewSwitcher(basler, webcam)

	name, err := s.Toggle()
	if err != nil {
		t.Fatalf("Toggle to webcam: %v", err)
	}
	if name != "webcam" {
		t.Fatalf("Toggle = %q, want webcam", name)
	}
	if webcam.starts != 1 {
		t.Errorf("webcam StartGrabbing calls = %d, want 1", webcam.starts)
	}
	// The Basler keeps grabbing while the webcam is live (GUI feed
	// and autofocus still use it).
	if basler.stops != 0 {
		t.Errorf("basler StopGrabbing calls = %d, want 0", basler.stops)
	}

	name, err = s.Toggle()
	if err != nil {
		t.Fatalf("Toggle back to basler: %v", err)
	}
	if name != "basler" {
		t.Errorf("Toggle = %q, want basler", name)
	}
	if webcam.stops != 1 {
		t.Errorf("webcam StopGrabbing calls = %d, want 1", webcam.stops)
	}
}

func TestSwitcherToggleFailsWhenWebcamCannotStart(t *testing.T) {
	basler, webcam := &fakeSource{}, &fakeSource{startErr: errors.New("device busy")}
	s := NewSwitcher(basler, webcam)

	if _, err := s.Toggle(); err == nil {
		t.Fatal("Toggle with failing webcam: want error, got nil")
	}
	if s.ActiveName() != "basler" {
		t.Errorf("ActiveName after failed toggle = %q, want basler", s.ActiveName())
	}
	if webcam.reads != 0 {
		t.Errorf("webcam RetrieveFrame calls = %d, want 0", webcam.reads)
	}
}

func TestFramePixels(t *testing.T) {
	gray, pix, stride, w, h, err := framePixels(&image.Gray{
		Pix:    []byte{1, 2, 3, 4},
		Stride: 2,
		Rect:   image.Rect(0, 0, 2, 2),
	})
	if err != nil {
		t.Fatalf("gray frame: %v", err)
	}
	if !gray || len(pix) != 4 || stride != 2 || w != 2 || h != 2 {
		t.Errorf("gray = %v, len(pix) = %d, stride = %d, size = %dx%d", gray, len(pix), stride, w, h)
	}

	// Row padding (pylon PaddingX): stride may exceed the packed
	// row size.
	_, _, stride, _, _, err = framePixels(&image.Gray{
		Pix:    make([]byte, 6),
		Stride: 3,
		Rect:   image.Rect(0, 0, 2, 2),
	})
	if err != nil {
		t.Fatalf("padded gray frame: %v", err)
	}
	if stride != 3 {
		t.Errorf("padded stride = %d, want 3", stride)
	}

	gray, _, _, _, _, err = framePixels(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatalf("rgba frame: %v", err)
	}
	if gray {
		t.Error("rgba frame reported as grayscale")
	}

	if _, _, _, _, _, err := framePixels(image.NewNRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Error("unsupported frame type: want error, got nil")
	}
}

func TestCameraSourceRunFailsToStart(t *testing.T) {
	camera := &fakeSource{startErr: errors.New("device busy")}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))

	if err := runCollecting(source)(context.Background()); err == nil {
		t.Fatal("Run with failing camera: want error, got nil")
	}
}

func TestCameraSourceRunRejectsFirstFrame(t *testing.T) {
	camera := &fakeSource{readErr: errors.New("sensor failure")}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))

	err := runCollecting(source)(context.Background())
	if err == nil {
		t.Fatal("Run with failing first frame: want error, got nil")
	}
}

func TestCameraSourceRunRejectsUnknownFrameType(t *testing.T) {
	camera := &fakeSource{onRead: func(int) (image.Image, error) {
		return image.NewNRGBA(image.Rect(0, 0, 64, 64)), nil
	}}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))

	if err := runCollecting(source)(context.Background()); err == nil {
		t.Fatal("Run with unsupported frame type: want error, got nil")
	}
}

func TestCameraSourceRunEncodesFrames(t *testing.T) {
	skipWithoutX264(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	camera := &fakeSource{}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))
	source.FPS = 100 // keeps the pacing delay out of the test

	samples, err := runUntilSamples(source, ctx, cancel, 2)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(samples) < 2 {
		t.Fatalf("encoded %d samples, want at least 2", len(samples))
	}
	for i, s := range samples {
		if len(s) == 0 {
			t.Errorf("sample %d is empty", i)
		}
	}
}

func TestCameraSourceRunStopsOnFrameError(t *testing.T) {
	skipWithoutX264(t)

	camera := &fakeSource{onRead: func(call int) (image.Image, error) {
		if call == 1 {
			return grayFrame(64), nil
		}
		return nil, errors.New("camera unplugged")
	}}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))
	source.FPS = 100

	err := runCollecting(source)(context.Background())
	if err == nil {
		t.Fatal("Run with failing camera mid-stream: want error, got nil")
	}
}

func TestCameraSourceRunToleratesTimeouts(t *testing.T) {
	skipWithoutX264(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// A timeout between healthy frames must not end the stream.
	camera := &fakeSource{onRead: func(call int) (image.Image, error) {
		if call == 2 {
			return nil, errors.New("frame retrieval timeout")
		}
		return grayFrame(64), nil
	}}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))
	source.FPS = 100

	samples, err := runUntilSamples(source, ctx, cancel, 2)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(samples) < 2 {
		t.Fatalf("encoded %d samples after a timeout, want at least 2", len(samples))
	}
	if camera.reads < 3 {
		t.Errorf("RetrieveFrame calls = %d, want the loop to continue past the timeout", camera.reads)
	}
}

func TestCameraSourceRunRejectsFormatChange(t *testing.T) {
	skipWithoutX264(t)

	camera := &fakeSource{onRead: func(call int) (image.Image, error) {
		if call == 1 {
			return grayFrame(64), nil
		}
		return image.NewRGBA(image.Rect(0, 0, 64, 64)), nil
	}}
	source := NewCameraSource(NewSwitcher(camera, &fakeSource{}))
	source.FPS = 100

	if err := runCollecting(source)(context.Background()); err == nil {
		t.Fatal("Run with changed pixel format: want error, got nil")
	}
}

// runCollecting runs a CameraSource and discards its samples.
func runCollecting(source *CameraSource) func(context.Context) error {
	return func(ctx context.Context) error {
		return source.Run(ctx, func([]byte) error { return nil })
	}
}

// runUntilSamples runs a CameraSource until want samples are
// encoded, then cancels the context so Run returns.
func runUntilSamples(source *CameraSource, ctx context.Context, cancel context.CancelFunc, want int) ([][]byte, error) {
	var samples [][]byte

	err := source.Run(ctx, func(b []byte) error {
		samples = append(samples, append([]byte(nil), b...))
		if len(samples) >= want {
			cancel()
		}
		return nil
	})

	return samples, err
}
