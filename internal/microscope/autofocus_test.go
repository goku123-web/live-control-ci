package microscope

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"gocv.io/x/gocv"
)

func flatImage(size int, c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.Set(x, y, c)
		}
	}
	return img
}

func checkerImage(size, block int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{}

	for y := range size {
		for x := range size {
			if (x/block+y/block)%2 == 0 {
				img.Set(x, y, white)
			} else {
				img.Set(x, y, black)
			}
		}
	}
	return img
}

func TestFrameToGray(t *testing.T) {
	gray, err := frameToGray(checkerImage(100, 10))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer gray.Close()

	if gray.Rows() != 50 || gray.Cols() != 50 {
		t.Errorf("size = %dx%d, want 50x50", gray.Cols(), gray.Rows())
	}
	if gray.Type() != gocv.MatTypeCV8UC1 {
		t.Errorf("type = %v, want single channel 8U", gray.Type())
	}
}

func TestSampleScore(t *testing.T) {
	flat, _ := frameToGray(flatImage(200, color.White))
	defer flat.Close()

	checker, _ := frameToGray(checkerImage(200, 10))
	defer checker.Close()

	if got := sampleScore(flat); got != 0 {
		t.Errorf("flat sample = %v, want 0", got)
	}
	if got := sampleScore(checker); got <= 0 {
		t.Errorf("checker sample = %v, want > 0", got)
	}
}

func TestSharpnessScore(t *testing.T) {
	flat, _ := frameToGray(flatImage(200, color.White))
	defer flat.Close()

	checker, _ := frameToGray(checkerImage(200, 10))
	defer checker.Close()

	if got := sharpnessScore(flat); got != 0 {
		t.Errorf("flat sharpness = %v, want 0", got)
	}
	if sharpnessScore(checker) <= sharpnessScore(flat) {
		t.Error("checker should score sharper than flat")
	}
}

func TestFineFocusPicksSharpestFrame(t *testing.T) {
	c, _ := newTestController("Ok\r\nx0.0 y0.0 z1000.0")

	calls := 0
	grab := func() (image.Image, error) {
		calls++
		if calls == 2 {
			return checkerImage(200, 10), nil
		}
		return flatImage(200, color.White), nil
	}

	z, err := c.FineFocus(grab)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Window is z +/- 400 with step 80: first stop 1400, second 1320.
	if z != 1320 {
		t.Errorf("FineFocus = %v, want 1320 (the sharp frame's Z)", z)
	}
}

func TestFineFocusGrabError(t *testing.T) {
	c, _ := newTestController("Ok\r\nx0.0 y0.0 z1000.0")

	grab := func() (image.Image, error) {
		return nil, errors.New("camera offline")
	}

	if _, err := c.FineFocus(grab); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestFineFocusBusyGuard(t *testing.T) {
	focusBusy.Store(true)
	defer focusBusy.Store(false)

	c, _ := newTestController("Ok\r\nx0.0 y0.0 z1000.0")

	grab := func() (image.Image, error) {
		return flatImage(10, color.White), nil
	}

	if _, err := c.FineFocus(grab); err == nil {
		t.Fatal("expected busy error, got nil")
	}
}

/*  Benchmark Testing Function
--> to measure the performance of code, execution time and memory allocations. */

func benchGray(b *testing.B) gocv.Mat {
	gray, err := frameToGray(checkerImage(1280, 16))
	if err != nil {
		b.Fatal(err)
	}
	return gray
}

// Autofocus hot path: one conversion per Z stop.
func BenchmarkFrameToGray(b *testing.B) {
	img := checkerImage(1280, 16)

	for b.Loop() {
		gray, err := frameToGray(img)
		if err != nil {
			b.Fatal(err)
		}
		gray.Close()
	}
}

func BenchmarkSampleScore(b *testing.B) {
	gray := benchGray(b)
	defer gray.Close()

	for b.Loop() {
		sampleScore(gray)
	}
}

func BenchmarkSharpnessScore(b *testing.B) {
	gray := benchGray(b)
	defer gray.Close()

	for b.Loop() {
		sharpnessScore(gray)
	}
}

// Pure Go: its heap usage is fully visible to -benchmem.
func BenchmarkCheckerImage(b *testing.B) {
	for b.Loop() {
		checkerImage(1280, 16)
	}
}
