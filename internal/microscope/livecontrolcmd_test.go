package microscope

import "testing"

func TestParseAxes(t *testing.T) {
	cases := []struct {
		name string
		resp string
		want map[string]float64
	}{
		{"full response", "Ok\r\nx100.5 y-200.25 z0.0", map[string]float64{"x": 100.5, "y": -200.25, "z": 0}},
		{"missing axes", "Ok\r\nx12.5", map[string]float64{"x": 12.5}},
		{"no axes", "Ok\r\nnothing here", map[string]float64{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseAxes(tc.resp)

			if len(got) != len(tc.want) {
				t.Fatalf("parseAxes(%q) = %v, want %v", tc.resp, got, tc.want)
			}
			for axis, wantVal := range tc.want {
				if got[axis] != wantVal {
					t.Errorf("axis %q = %v, want %v", axis, got[axis], wantVal)
				}
			}
		})
	}
}

func TestCommandFormatting(t *testing.T) {
	cases := []struct {
		name string
		send func(c *Controller) error
		want string
	}{
		{"move x", func(c *Controller) error { _, err := c.MoveX(100); return err }, "move x100\r\n"},
		{"goto xy", func(c *Controller) error { _, err := c.GotoXY(10.5, -20); return err }, "goto x10.5 y-20\r\n"},
		{"home z", func(c *Controller) error { _, err := c.HomeZ(); return err }, "home z\r\n"},
		{"led", func(c *Controller) error { _, err := c.SetBrightnessLED(2, 55); return err }, "setbrightness bled55\r\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, p := newTestController("")

			if err := tc.send(c); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(p.written) != tc.want {
				t.Errorf("written %q, want %q", p.written, tc.want)
			}
		})
	}
}

func TestSetBrightnessLEDInvalidType(t *testing.T) {
	c, p := newTestController("")

	if _, err := c.SetBrightnessLED(9, 100); err == nil {
		t.Fatal("expected error, got nil")
	}
	if len(p.written) != 0 {
		t.Errorf("nothing should be written to the port, got %q", p.written)
	}
}

func TestCurrentXY(t *testing.T) {
	c, _ := newTestController("Ok\r\nx10.5 y20.25 z1.0")

	x, y, err := c.CurrentXY()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if x != 10.5 || y != 20.25 {
		t.Errorf("CurrentXY = (%v, %v), want (10.5, 20.25)", x, y)
	}
}
