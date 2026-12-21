package microscope

import (
	"math"
	"testing"
)

func TestBestFitPerfectLine(t *testing.T) {
	X := []float64{0, 1, 2, 3}
	Y := []float64{3, 5, 7, 9} // y = 2x + 3

	slope, intercept, err := bestFit(X, Y)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if math.Abs(slope-2) > 1e-9 {
		t.Errorf("slope = %v, want 2", slope)
	}
	if math.Abs(intercept-3) > 1e-9 {
		t.Errorf("intercept = %v, want 3", intercept)
	}
}

func TestBestFitErrors(t *testing.T) {
	cases := []struct {
		name string
		X, Y []float64
	}{
		{"different lengths", []float64{1, 2}, []float64{1}},
		{"single point", []float64{1}, []float64{1}},
		{"identical X values", []float64{2, 2, 2}, []float64{1, 2, 3}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := bestFit(tc.X, tc.Y); err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestPixelToMicro(t *testing.T) {
	got := PixelToMicro(100, 0.5, 10)
	if got != 60 {
		t.Errorf("PixelToMicro(100, 0.5, 10) = %v, want 60", got)
	}
}
