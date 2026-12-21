package microscope

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Relative movement.
func (c *Controller) MoveX(step float64) (string, error) {
	return c.Send(fmt.Sprintf("move x%g", step))
}

func (c *Controller) MoveY(step float64) (string, error) {
	return c.Send(fmt.Sprintf("move y%g", step))
}

func (c *Controller) MoveZ(step float64) (string, error) {
	return c.Send(fmt.Sprintf("move z%g", step))
}

// Absolute positioning.
func (c *Controller) GotoX(target float64) (string, error) {
	return c.Send(fmt.Sprintf("goto x%g", target))
}

func (c *Controller) GotoY(target float64) (string, error) {
	return c.Send(fmt.Sprintf("goto y%g", target))
}

func (c *Controller) GotoZ(target float64) (string, error) {
	return c.Send(fmt.Sprintf("goto z%g", target))
}

func (c *Controller) GotoXY(x float64, y float64) (string, error) {
	return c.Send(fmt.Sprintf("goto x%g y%g", x, y))
}

func (c *Controller) HomeZ() (string, error) {
	return c.Send("home z")
}

func (c *Controller) HomeXY() (string, error) {
	return c.Send("home x y")
}

func (c *Controller) SetBrightnessLED(types int, val int) (string, error) {
	var led string

	switch types {
	case 1:
		led = "aled"
	case 2:
		led = "bled"
	case 3:
		led = "cled"
	default:
		return "", fmt.Errorf("invalid LED type: %d", types)
	}

	cmd := "setbrightness " + led + strconv.Itoa(val)

	return c.Send(cmd)
}

func (c *Controller) SuspendJoystick() (string, error) {
	return c.Send("suspendjoystick")
}

func (c *Controller) ResumeJoystick() (string, error) {
	return c.Send("resumejoystick")
}

const (
	getPosMaxAbs   = 1000000
	getPosAttempts = 3
)

func (c *Controller) GetPosition() (string, error) {
	var last string

	for attempt := 1; attempt <= getPosAttempts; attempt++ {
		resp, err := c.Send("getpos")
		if err != nil {
			return "", err
		}

		resp = strings.TrimSpace(resp)
		last = resp

		axes := parseAxes(resp)

		var bad []string
		for _, axis := range []string{"x", "y", "z"} {
			if v, ok := axes[axis]; ok && math.Abs(v) > getPosMaxAbs {
				bad = append(bad, fmt.Sprintf("%s=%g", axis, v))
			}
		}

		if len(bad) > 0 {
			fmt.Printf("getpos: impossible value(s) %v - reading again\n", bad)
			continue
		}

		// The keys can only be x, y, z, so three entries means the reply
		// carried every axis.
		if len(axes) < 3 {
			fmt.Printf("getpos: incomplete response %q - reading again\n", resp)
			continue
		}

		return resp, nil
	}

	return last, fmt.Errorf(
		"getpos: no usable position after %d attempts: %q", getPosAttempts, last,
	)
}

var posAxisRe = regexp.MustCompile(`[xyz](-?\d+\.\d+)`)

// parseAxes extracts the x/y/z axis values from a getpos response.
func parseAxes(resp string) map[string]float64 {
	axes := make(map[string]float64)
	for _, m := range posAxisRe.FindAllStringSubmatch(resp, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			axes[m[0][:1]] = v
		}
	}
	return axes
}
