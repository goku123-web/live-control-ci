package microscope

import (
	"fmt"
	"image"
	"math"
	"time"

	"gocv.io/x/gocv"
)

// Stage preparation
func (c *Controller) Task2ValueSet(data DataConfig) {
	cameraCentre := data.Position.CameraCentre0

	c.SuspendJoystick()

	c.HomeZ()
	time.Sleep(300 * time.Millisecond)

	if data.Task2.EnableXYHome == 1 {
		c.HomeXY()
		time.Sleep(time.Second)
	}

	c.SetBrightnessLED(data.LED.TopLED[0], data.LED.TopLED[1])
	c.SetBrightnessLED(data.LED.BottomMainLED[0], 1)

	c.GotoZ(cameraCentre[2])
	time.Sleep(300 * time.Millisecond)

	c.GotoXY(cameraCentre[0], cameraCentre[1])
	time.Sleep(300 * time.Millisecond)
}

// Gamma correction
func adjustGamma(src gocv.Mat, gamma float64) gocv.Mat {
	if gamma <= 0 {
		gamma = 1
	}

	table := make([]byte, 256)

	for i := 0; i < 256; i++ {
		value := 255 * math.Pow(float64(i)/255.0, 1.0/gamma)
		table[i] = uint8(value)
	}

	lut, err := gocv.NewMatFromBytes(1, 256, gocv.MatTypeCV8U, table)

	if err != nil {
		return src.Clone()
	}
	defer lut.Close()

	dst := gocv.NewMat()
	gocv.LUT(src, lut, &dst)

	return dst
}

// Single-slot overview capture
func (c *Controller) Task2() error {

	data, err := loadConfig()
	if err != nil {
		return err
	}

	// Stage preparation
	c.Task2ValueSet(data)

	// Open overview camera
	camIndex := 0 // Replace with camera index from usb_cam.json

	cap, err := gocv.OpenVideoCapture(camIndex)
	if err != nil {
		return fmt.Errorf("overview camera (video index %d) : Could not be opened: another program is using it, or it is disconnected", camIndex)
	}
	defer cap.Close()

	// Camera settings
	camera := data.Task2.Camera

	switch camera {
	case 4:
		// fourcc := int('M') | (int('J') << 8) | (int('P') << 16) | (int('G') << 24)
		// cap.Set(gocv.VideoCaptureFOURCC, float64(fourcc))
		// cap.Set(gocv.VideoCaptureFPS, 30)
		cap.Set(gocv.VideoCaptureFrameWidth, float64(data.Task2.ImageResolution[0]))
		cap.Set(gocv.VideoCaptureFrameHeight, float64(data.Task2.ImageResolution[1]))
		cap.Set(gocv.VideoCaptureBrightness, data.Task2.Brightness)
		cap.Set(gocv.VideoCaptureAutoExposure, 1)
		cap.Set(gocv.VideoCaptureExposure, data.Task2.Exposure)
		cap.Set(44, 0)
		cap.Set(gocv.VideoCaptureFocus, data.Task2.FocusValue)
		cap.Set(gocv.VideoCaptureAutoWB, 0)
		cap.Set(gocv.VideoCaptureWBTemperature, data.Task2.WhiteBalance)

	case 2, 3:
		cap.Set(gocv.VideoCaptureFrameWidth, 3264)
		cap.Set(gocv.VideoCaptureFrameHeight, 2448)
		cap.Set(gocv.VideoCaptureBrightness, 60)

	default:
		cap.Set(gocv.VideoCaptureFrameWidth, 1920)
		cap.Set(gocv.VideoCaptureFrameHeight, 1080)
		cap.Set(gocv.VideoCaptureBrightness, data.Task2.Brightness)
	}

	frame := gocv.NewMat()
	defer frame.Close()

	// First frame
	cap.Read(&frame)

	// Camera warm-up: keep last frame
	for i := 0; i < data.Task2.FrameCount; i++ {
		cap.Read(&frame)
	}

	// Debug: save raw frame before crop
	rawPath := DataFilePath("ws_raw.jpg")
	if ok := gocv.IMWrite(rawPath, frame); !ok {
		fmt.Println("warning: failed to save ws_raw.jpg")
	}
	fmt.Println("Raw frame size:", frame.Cols(), "x", frame.Rows())

	// Crop and flip
	var cropped gocv.Mat

	switch camera {
	case 2:
		cropped = cropFrame(frame, data.Task2.FrameCrop2)

	case 3:
		gammaFrame := adjustGamma(frame, data.Task2.Gamma)
		cropped = cropFrame(gammaFrame, data.Task2.FrameCrop3)
		gammaFrame.Close()
		flipImage(&cropped)

	case 4:
		cropped = cropFrame(frame, data.Task2.FrameCrop4)
		flipImage(&cropped)

	default:
		cropped = cropFrame(frame, data.Task2.FrameCrop1)
		flipImage(&cropped)
	}

	defer cropped.Close()

	// Save images: INPUT/ locally, DATA_FOLDER in AppImage
	slotPath := DataFilePath("ws_slot1.jpg")
	wsPath := DataFilePath("ws.jpg")

	if ok := gocv.IMWrite(slotPath, cropped); !ok {
		return fmt.Errorf("failed to save ws_slot1.jpg")
	}

	if ok := gocv.IMWrite(wsPath, cropped); !ok {
		return fmt.Errorf("failed to save ws.jpg")
	}

	// Park stage and release
	c.SetBrightnessLED(data.LED.TopLED[0], 1)
	c.SetBrightnessLED(data.LED.BottomMainLED[0], 50)

	c.GotoXY(data.Position.SlideCentre[0], data.Position.SlideCentre[1])
	c.ResumeJoystick()

	fmt.Println("Finish task 2 (single-slot overview)")

	return nil
}

// Crop helper: coordinates are [y1, y2, x1, x2]
func cropFrame(frame gocv.Mat, crop []int) gocv.Mat {
	//   "frame_crop4": [650, 1660, 621, 3171],
	//   "frame_crop4": [745 1561 697 3210],  --> This Co-ordinates get from actual micalys device set data_move.json config.
	//   "frame_crop4": [606,1428,621,3171],
	rect := image.Rect(
		crop[2],
		crop[0],
		crop[3],
		crop[1],
	)

	return frame.Region(rect)
}

// Horizontal + vertical flip
func flipImage(frame *gocv.Mat) {
	dst := gocv.NewMat()
	gocv.Flip(*frame, &dst, -1)

	frame.Close()
	*frame = dst
}
