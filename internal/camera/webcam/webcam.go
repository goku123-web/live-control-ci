package webcam

import (
	"fmt"
	"image"
	"os"
	"strconv"
	"sync"

	"gocv.io/x/gocv"
)

// Camera reads frames from a secondary USB webcam through OpenCV,
// the same capture path the overview capture uses.
type Camera struct {
	index int

	mu  sync.Mutex
	cap *gocv.VideoCapture
}

func NewFromEnv() *Camera {

	index := 0

	if i, err := strconv.Atoi(os.Getenv("WEBCAM_INDEX")); err == nil {
		index = i
	}

	return &Camera{index: index}
}

func (c *Camera) StartGrabbing() error {

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cap != nil {
		return nil
	}

	cap, err := gocv.OpenVideoCapture(c.index)

	if err != nil {
		return fmt.Errorf("overview camera (video index %d) : Could not be opened: another program is using it, or it is disconnected", c.index)
	}

	c.cap = cap

	return nil
}

func (c *Camera) RetrieveFrame() (image.Image, error) {

	// The mutex is held across the blocking Read so StopGrabbing
	// can never close the capture mid-read (same pattern as the
	// Basler camera).
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cap == nil {
		return nil, fmt.Errorf("webcam is not grabbing")
	}

	frame := gocv.NewMat()
	defer frame.Close()

	if ok := c.cap.Read(&frame); !ok {
		return nil, fmt.Errorf("webcam read failed")
	}

	if frame.Empty() {
		return nil, fmt.Errorf("webcam frame is empty")
	}

	return frame.ToImage()
}

func (c *Camera) StopGrabbing() error {

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cap == nil {
		return nil
	}

	err := c.cap.Close()
	c.cap = nil

	return err
}

func (c *Camera) Close() error {
	return c.StopGrabbing()
}
