package streaming

import (
	"strings"
	"testing"
)

// skipWithoutX264 skips the test when libx264 is not available in
// libavcodec (the encoder is an optional system dependency).
func skipWithoutX264(t *testing.T) {
	t.Helper()

	e, err := newH264Encoder(64, 64, 30, true, func([]byte) error { return nil })
	if err != nil {
		t.Skipf("libx264 unavailable: %v", err)
	}
	closeH264Encoder(e)
}

func TestH264EncoderEncodeGrayFrame(t *testing.T) {
	skipWithoutX264(t)

	var samples []int

	e, err := newH264Encoder(64, 64, 30, true, func(b []byte) error {
		samples = append(samples, len(b))
		return nil
	})
	if err != nil {
		t.Fatalf("newH264Encoder: %v", err)
	}
	defer closeH264Encoder(e)

	frame := make([]byte, 64*64)

	// Two frames so the second uses an incremented pts.
	if err := encodeH264Frame(e, frame, 64); err != nil {
		t.Fatalf("encode frame 1: %v", err)
	}
	if err := encodeH264Frame(e, frame, 64); err != nil {
		t.Fatalf("encode frame 2: %v", err)
	}

	if len(samples) == 0 {
		t.Fatal("no access unit emitted")
	}
	for i, n := range samples {
		if n == 0 {
			t.Errorf("sample %d is empty", i)
		}
	}
}

func TestH264EncoderEncodePaddedRGBAStride(t *testing.T) {
	skipWithoutX264(t)

	const (
		width    = 64
		height   = 64
		rowBytes = width * 4
		stride   = rowBytes + 16 // padded rows, as pylon delivers them
	)

	var emitted int

	e, err := newH264Encoder(width, height, 30, false, func([]byte) error {
		emitted++
		return nil
	})
	if err != nil {
		t.Fatalf("newH264Encoder: %v", err)
	}
	defer closeH264Encoder(e)

	// Padded rows are consumed as-is: only the last row is short.
	frame := make([]byte, stride*(height-1)+rowBytes)

	if err := encodeH264Frame(e, frame, stride); err != nil {
		t.Fatalf("encode padded frame: %v", err)
	}
	if emitted == 0 {
		t.Error("no access unit emitted for padded frame")
	}
}

func TestH264EncoderRejectsSmallStride(t *testing.T) {
	skipWithoutX264(t)

	e, err := newH264Encoder(64, 64, 30, false, func([]byte) error { return nil })
	if err != nil {
		t.Fatalf("newH264Encoder: %v", err)
	}
	defer closeH264Encoder(e)

	err = encodeH264Frame(e, make([]byte, 64*64*4), 64*4-1)
	if err == nil || !strings.Contains(err.Error(), "stride") {
		t.Errorf("encode with small stride = %v, want stride error", err)
	}
}

func TestH264EncoderRejectsShortFrame(t *testing.T) {
	skipWithoutX264(t)

	e, err := newH264Encoder(64, 64, 30, false, func([]byte) error { return nil })
	if err != nil {
		t.Fatalf("newH264Encoder: %v", err)
	}
	defer closeH264Encoder(e)

	err = encodeH264Frame(e, make([]byte, 100), 64*4)
	if err == nil || !strings.Contains(err.Error(), "short frame") {
		t.Errorf("encode with truncated frame = %v, want short-frame error", err)
	}
}

func TestH264EncoderCloseIsIdempotent(t *testing.T) {
	skipWithoutX264(t)

	e, err := newH264Encoder(64, 64, 30, true, func([]byte) error { return nil })
	if err != nil {
		t.Fatalf("newH264Encoder: %v", err)
	}

	closeH264Encoder(e)
	closeH264Encoder(e) // must not double-free or panic

	closeH264Encoder(nil) // nil must be a no-op
}
