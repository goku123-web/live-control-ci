package microscope

import (
	"fmt"
	"image"
	"sync/atomic"
	"time"

	"gocv.io/x/gocv"
)

type FrameSource func() (image.Image, error)

// focusBusy prevents two sweeps (coarse + fine buttons, or a chained
// refinement) from interleaving stage moves. One controller per app.
var focusBusy atomic.Bool

// fineSweepHalfRange is the +/- extent of the fine sweep around the current Z
const fineSweepHalfRange = 400.0

// CurrentZ reads the stage position and returns the Z axis in motor steps.
func (c *Controller) CurrentZ() (float64, error) {
	resp, err := c.GetPosition()
	if err != nil {
		return 0, err
	}

	z, ok := parseAxes(resp)["z"]
	if !ok {
		return 0, fmt.Errorf("could not parse Z from position response: %q", resp)
	}

	return z, nil
}

func frameToGray(img image.Image) (gocv.Mat, error) {
	rgba, err := gocv.ImageToMatRGBA(img)
	if err != nil {
		return gocv.Mat{}, err
	}
	defer rgba.Close()

	gray := gocv.NewMat()
	gocv.CvtColor(rgba, &gray, gocv.ColorRGBAToGray)

	small := gocv.NewMat()
	gocv.Resize(gray, &small, image.Point{}, 0.5, 0.5, gocv.InterpolationArea)
	gray.Close()

	return small, nil
}

func sampleScore(gray gocv.Mat) float64 {
	thresh := gocv.NewMat()
	defer thresh.Close()

	gocv.AdaptiveThreshold(gray, &thresh, 255, gocv.AdaptiveThresholdGaussian, gocv.ThresholdBinary, 199, 5)

	nonBlack := gocv.CountNonZero(thresh)
	if nonBlack == 0 {
		return 0
	}

	black := gray.Rows()*gray.Cols() - nonBlack
	return float64(black) / float64(nonBlack)
}

// sharpnessScore mirrors cv2.Laplacian(gray, cv2.CV_64F).var(): edge energy,
// precise near focus - picks the winner in the fine sweeps.
func sharpnessScore(gray gocv.Mat) float64 {
	lap := gocv.NewMat()
	defer lap.Close()

	// ksize 1, scale 1, delta 0 - the defaults of cv2.Laplacian(gray, CV_64F).
	gocv.Laplacian(gray, &lap, gocv.MatTypeCV64F, 1, 1, 0, gocv.BorderDefault)

	mean := gocv.NewMat()
	defer mean.Close()
	std := gocv.NewMat()
	defer std.Close()

	gocv.MeanStdDev(lap, &mean, &std)

	stdVal := std.GetDoubleAt(0, 0)
	return stdVal * stdVal
}

func (c *Controller) CourseFocus(grab FrameSource) (float64, error) {
	if !focusBusy.CompareAndSwap(false, true) {
		return 0, fmt.Errorf("a focus sweep is already running")
	}
	defer focusBusy.Store(false)

	cfg, err := loadConfig()
	TopZ := cfg.Focus.TopZ
	LowerZ := cfg.Focus.LowerZ
	if err != nil {
		return 0, err
	}

	stepZ := (TopZ - LowerZ) / 20
	fmt.Printf("Course focus: window %.0f..%.0f, step %.0f\n", TopZ, LowerZ, stepZ)

	var noteZ, noteSample []float64

	z := TopZ
	if _, err := c.GotoZ(z); err != nil {
		return 0, err
	}

	for z >= LowerZ-1 {
		sample, err := c.focusSample(grab)
		if err != nil {
			return 0, err
		}

		noteZ = append(noteZ, z)
		noteSample = append(noteSample, sample)
		fmt.Printf("Course focus: Z %.0f sample %.4f\n", z, sample)

		z -= stepZ
		if _, err := c.GotoZ(z); err != nil {
			return 0, err
		}
		time.Sleep(50 * time.Millisecond)

		// Early exit: sample visibility clearly peaked and is falling
		// (drop larger than 15% of the current value).
		// if n := len(noteSample); n >= 2 &&
		// 	noteSample[n-2] > noteSample[n-1] &&
		// 	noteSample[n-2]-noteSample[n-1] > 0.15*noteSample[n-1] {
		// 	break
		// }
	}

	bestZ, bestSample := noteZ[0], noteSample[0]
	for i := range noteSample {
		if noteSample[i] > bestSample {
			bestZ, bestSample = noteZ[i], noteSample[i]
			// fmt.Printf("Course focus check(true): sample %.4f at Z %.0f\n", noteSample[i], noteZ[i])
		}
		// fmt.Printf("Course focus check(false): sample %.4f at Z %.0f\n", noteSample[i], noteZ[i])
	}

	if _, err := c.GotoZ(bestZ); err != nil {
		return 0, err
	}
	fmt.Printf("Course focus done: best sample %.4f at Z %.0f\n", bestSample, bestZ)

	// Refine around the plane coarse just found (fineFocusCourse port:
	// +/-400 steps, step 20, early exit on sharpness alone).
	return c.fineSweep(grab, 20, false)
}

func (c *Controller) FineFocus(grab FrameSource) (float64, error) {
	if !focusBusy.CompareAndSwap(false, true) {
		return 0, fmt.Errorf("a focus sweep is already running")
	}
	defer focusBusy.Store(false)

	return c.fineSweep(grab, 80, true)
}

// focusSample grabs one frame and returns its sample score.
func (c *Controller) focusSample(grab FrameSource) (float64, error) {
	img, err := grab()
	if err != nil {
		return 0, fmt.Errorf("focus frame failed: %w", err)
	}

	gray, err := frameToGray(img)
	if err != nil {
		return 0, err
	}
	defer gray.Close()

	return sampleScore(gray), nil
}

// fineSweep walks from z+400 down to z-400 (z = current Z) in stepZ
// increments, settling 50 ms at every stop, and parks at the sharpest Z.
// requireSampleAgree additionally demands the sample score fall together with
// the sharpness before exiting early - the only behavioural difference
// between Python's fineFocus and fineFocusCourse besides the step size.
func (c *Controller) fineSweep(grab FrameSource, stepZ float64, requireSampleAgree bool) (float64, error) {
	currentZ, err := c.CurrentZ()
	if err != nil {
		return 0, err
	}

	lowerZ := currentZ - fineSweepHalfRange
	topZ := currentZ + fineSweepHalfRange
	fmt.Printf("Fine focus: window %.0f..%.0f, step %.0f\n", topZ, lowerZ, stepZ)

	var noteZ, noteSample, noteSharp []float64

	z := topZ
	for z >= lowerZ-1 {
		if _, err := c.GotoZ(z); err != nil {
			return 0, err
		}
		time.Sleep(50 * time.Millisecond)

		img, err := grab()
		if err != nil {
			return 0, fmt.Errorf("focus frame failed: %w", err)
		}

		gray, err := frameToGray(img)
		if err != nil {
			return 0, err
		}
		sample := sampleScore(gray)
		sharp := sharpnessScore(gray)
		gray.Close()

		if z < lowerZ {
			// Trailing stop below the window: never scored (Python parity).
			break
		}

		noteZ = append(noteZ, z)
		noteSample = append(noteSample, sample)
		noteSharp = append(noteSharp, sharp)
		fmt.Printf("Fine focus: Z %.0f sharpness %.1f sample %.4f\n", z, sharp, sample)

		z -= stepZ

		// Early exit: sharpness dropped more than 1.5% of its previous value.
		if !requireSampleAgree {
			if n := len(noteSharp); n >= 2 && noteSharp[n-2] > noteSharp[n-1] &&
				noteSharp[n-2]-noteSharp[n-1] > 0.015*noteSharp[n-2] {
				break
			}
		} else {
			if n := len(noteSharp); n >= 2 && noteSharp[n-2] > noteSharp[n-1] &&
				noteSharp[n-2]-noteSharp[n-1] > 0.015*noteSharp[n-2] && noteSample[n-2] > noteSample[n-1] {
				break
			}
		}
	}

	if len(noteSharp) == 0 {
		return 0, fmt.Errorf("fine focus sampled no frames")
	}

	bestZ, bestSharp := noteZ[0], noteSharp[0]
	for i := range noteSharp {
		if noteSharp[i] > bestSharp {
			bestZ, bestSharp = noteZ[i], noteSharp[i]
		}
	}

	if _, err := c.GotoZ(bestZ); err != nil {
		return 0, err
	}
	fmt.Printf("Fine focus done: best sharpness %.1f at Z %.0f\n", bestSharp, bestZ)

	return bestZ, nil
}
