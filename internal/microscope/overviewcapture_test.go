package microscope

import (
	"strings"
	"testing"

	"gocv.io/x/gocv"
)

func TestCropFrame(t *testing.T) {
	src := gocv.NewMatWithSize(100, 100, gocv.MatTypeCV8UC1)
	defer src.Close()
	src.SetUCharAt(15, 25, 200)

	cropped := cropFrame(src, []int{10, 30, 20, 50})
	defer cropped.Close()

	if cropped.Rows() != 20 || cropped.Cols() != 30 {
		t.Fatalf("size = %dx%d, want 30x20", cropped.Cols(), cropped.Rows())
	}
	if cropped.GetUCharAt(5, 5) != 200 {
		t.Errorf("pixel = %d, want 200", cropped.GetUCharAt(5, 5))
	}
}

func TestFlipImage(t *testing.T) {
	m := gocv.NewMatWithSize(2, 2, gocv.MatTypeCV8UC1)
	defer m.Close()

	m.SetUCharAt(0, 0, 1)
	m.SetUCharAt(0, 1, 2)
	m.SetUCharAt(1, 0, 3)
	m.SetUCharAt(1, 1, 4)

	flipImage(&m)

	want := [4]byte{4, 3, 2, 1}
	for i, w := range want {
		if got := m.GetUCharAt(i/2, i%2); got != w {
			t.Fatalf("pixel(%d,%d) = %d, want %d", i/2, i%2, got, w)
		}
	}
}

func TestTask2ValueSetCommands(t *testing.T) {
	c, p := newTestController("")

	cfg := DataConfig{
		Position: PositionConfig{CameraCentre0: []float64{10.5, 20.25, 100}},
		LED:      LEDConfig{TopLED: []int{1, 200}, BottomMainLED: []int{2, 5}},
	}

	c.Task2ValueSet(cfg)

	written := string(p.written)
	for _, want := range []string{
		"suspendjoystick",
		"home z",
		"setbrightness aled200",
		"setbrightness bled1",
		"goto z100",
		"goto x10.5 y20.25",
	} {
		if !strings.Contains(written, want) {
			t.Errorf("missing command %q in %q", want, written)
		}
	}
	if strings.Contains(written, "home x y") {
		t.Error("XY home must not run when enable_xyhome is 0")
	}
}
