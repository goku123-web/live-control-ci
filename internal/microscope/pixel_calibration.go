package microscope

import (
	"fmt"
)

func bestFit(X, Y []float64) (float64, float64, error) {

	if len(X) != len(Y) {
		return 0, 0, fmt.Errorf("X and Y must have the same length")
	}

	if len(X) < 2 {
		return 0, 0, fmt.Errorf("at least 2 points are required")
	}

	var sumX, sumY, sumXY, sumXX float64

	n := float64(len(X))

	for i := range X {
		sumX += X[i]
		sumY += Y[i]
		sumXY += X[i] * Y[i]
		sumXX += X[i] * X[i]
	}

	denominator := n*sumXX - sumX*sumX // denominator = \(n\sum(x_i^2) - (\sum x_i)^2\)

	if denominator == 0 {
		return 0, 0, fmt.Errorf("cannot calculate slope: all X values are identical")
	}

	slope := (n*sumXY - sumX*sumY) / denominator // slope = \(\frac{n\sum (x_{i}y_{i})-(\sum x_{i})(\sum y_{i})}{n\sum (x_{i}^{2})-(\sum x_{i})^{2}}\)
	intercept := (sumY - slope*sumX) / n         // intercept = \(\frac{\sum y_{i}-m\sum x_{i}}{n}\)

	fmt.Printf("best fit: stage = %f * pixel + %f\n", slope, intercept)

	return slope, intercept, nil
}

// PixelToMicro maps an overview (ws.jpg) pixel to stage X.
func PixelToMicro(val, slope, intercept float64) float64 {
	return float64(slope*val + intercept)
}

// GotoPXXY moves the stage to the clicked slide-map position.
// Clicks arrive in ws.jpg pixels — the same space the calibration
// points are measured in — so they map across unchanged.
func (c *Controller) GotoPXXY(px, py, slopeX, interceptX, slopeY, interceptY float64) error {

	x := PixelToMicro(px, slopeX, interceptX)
	y := PixelToMicro(py, slopeY, interceptY)

	_, err := c.GotoXY(x, y)
	return err
}

func (c *Controller) ConvertPXtoUM(px, py float64) (float64, float64, error) {

	cfg, err := loadConfig()
	if err != nil {
		return 0, 0, fmt.Errorf("click-to-move calibration: %w", err)
	}

	slopeX, interceptX, err := bestFit(cfg.PixelStageCalibration.PixelX, cfg.PixelStageCalibration.StageX)
	if err != nil {
		return 0, 0, fmt.Errorf("X calibration: %w", err)
	}

	slopeY, interceptY, err := bestFit(cfg.PixelStageCalibration.PixelY, cfg.PixelStageCalibration.StageY)
	if err != nil {
		return 0, 0, fmt.Errorf("Y calibration: %w", err)
	}

	if err := c.GotoPXXY(px, py, slopeX, interceptX, slopeY, interceptY); err != nil {
		return 0, 0, err
	}

	return c.CurrentXY()
}

func (c *Controller) CurrentXY() (float64, float64, error) {

	resp, err := c.GetPosition()
	if err != nil {
		return 0, 0, err
	}

	axes := parseAxes(resp)

	x, okX := axes["x"]
	y, okY := axes["y"]

	if !okX || !okY {
		return 0, 0, fmt.Errorf(
			"could not parse X/Y from position response: %q", resp,
		)
	}

	return x, y, nil
}

func (c *Controller) PixelPosition() (float64, float64, bool) {

	stageX, stageY, err := c.CurrentXY()
	if err != nil {
		return 0, 0, false
	}

	cfg, err := loadConfig()
	if err != nil {
		return 0, 0, false
	}

	slopeX, interceptX, err := bestFit(cfg.PixelStageCalibration.PixelX, cfg.PixelStageCalibration.StageX)
	if err != nil {
		return 0, 0, false
	}

	slopeY, interceptY, err := bestFit(cfg.PixelStageCalibration.PixelY, cfg.PixelStageCalibration.StageY)
	if err != nil {
		return 0, 0, false
	}

	px := (stageX - interceptX) / slopeX
	py := (stageY - interceptY) / slopeY

	return px, py, true
}
