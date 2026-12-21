package basler

/*
// linux: the pylon SDK lives at a fixed /opt/pylon path. On Windows these
// flags are absent — build-exe.ps1 passes the SDK's include dir and import
// libs via CGO_CFLAGS/CGO_LDFLAGS instead (Windows lib names are versioned).
#cgo linux CFLAGS: -I/opt/pylon/include
#cgo linux LDFLAGS: -L/opt/pylon/lib -Wl,-rpath,/opt/pylon/lib -lpylonc -lpylonbase -lpylonutility
#cgo windows CFLAGS: -IC:/pylonSDK/Development/include
#cgo windows LDFLAGS: -LC:/pylonSDK/Development/Lib/x64 -LC:/pylonSDK/Development/Lib -LC:/pylonSDK/Runtime/x64 -LC:/pylonSDK/Runtime -lpylonc

#include <pylonc/PylonC.h>

static void terminate_pylon_runtime(void) {
    PylonTerminate((_Bool)1);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
)

var ErrNoCameraFound = errors.New("no Basler camera detected")

type Camera struct {
	mu          sync.Mutex
	device      C.PYLON_DEVICE_HANDLE
	initialized bool
	connected   bool

	pixelFormatConfigured bool

	// pixelFormat is the format the camera is actually running in
	// (read back from the device). Frame decoding depends on it.
	pixelFormat string

	stream *streamState
}

// New initializes the Pylon SDK.
func New() (*Camera, error) {

	os.Setenv("PYLON_CAMEMU", "1")

	result := C.PylonInitialize()

	if int(result) != 0 {
		return nil, fmt.Errorf(
			"Pylon initialization failed: code %d",
			int(result),
		)
	}

	return &Camera{
		initialized: true,
	}, nil
}

// Connect detects and opens the first available camera.
func (c *Camera) Connect() error {

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.initialized {
		return errors.New("Pylon SDK is not initialized")
	}

	if c.connected {
		return nil
	}

	// Step 1: Enumerate available cameras.
	var deviceCount C.size_t

	result := C.PylonEnumerateDevices(&deviceCount)

	if int(result) != 0 {
		return fmt.Errorf(
			"camera enumeration failed: code %d",
			int(result),
		)
	}

	if deviceCount == 0 {
		return ErrNoCameraFound
	}

	// Step 2: Create the first camera device.
	result = C.PylonCreateDeviceByIndex(
		0,
		&c.device,
	)

	if int(result) != 0 {
		c.device = nil

		return fmt.Errorf(
			"camera device creation failed: code %d",
			int(result),
		)
	}

	// Step 3: Open camera for control and streaming.
	accessMode := C.int(
		C.PYLONC_ACCESS_MODE_CONTROL |
			C.PYLONC_ACCESS_MODE_STREAM,
	)

	result = C.PylonDeviceOpen(
		c.device,
		accessMode,
	)

	if int(result) != 0 {

		// Release the created device if opening fails.
		C.PylonDestroyDevice(c.device)
		c.device = nil

		return fmt.Errorf(
			"camera opening failed: code %d",
			int(result),
		)
	}

	c.connected = true

	// connectFail releases the device and returns the error.
	// Connect already holds c.mu, so the public Close/Disconnect
	// methods (which re-lock the mutex) must never be called here —
	// doing so deadlocks and the GUI stays on "Connecting..." forever.
	connectFail := func(step string, err error) error {
		C.PylonDeviceClose(c.device)
		C.PylonDestroyDevice(c.device)
		c.device = nil
		c.connected = false
		return fmt.Errorf("%s: %w", step, err)
	}

	// Pixel format: BGR8 (color). If the camera rejects it, fall
	// back to grayscale Mono8. The chosen format is stored because
	// RetrieveFrame decodes the buffer by it.
	if err := c.setStringFeature("PixelFormat", "BGR8"); err != nil {

		log.Println("PixelFormat BGR8 failed, trying Mono8:", err)

		if err := c.setStringFeature("PixelFormat", "Mono8"); err != nil {
			return connectFail("set PixelFormat Mono8", err)
		}

		c.pixelFormat = "Mono8"

	} else {
		c.pixelFormat = "BGR8"
	}

	log.Println("Active PixelFormat:", c.pixelFormat)

	if err := c.setStringFeature("AcquisitionFrameRateEnable", "true"); err != nil {
		return connectFail("set AcquisitionFrameRateEnable", err)
	}

	if err := c.setFloatFeature("AcquisitionFrameRate", 30.0); err != nil {
		return connectFail("set AcquisitionFrameRate", err)
	}

	if err := c.setStringFeature("ExposureAuto", "Continuous"); err != nil {
		return connectFail("set ExposureAuto", err)
	}

	if err := c.setBooleanFeature("ReverseY", true); err != nil {
		log.Println("ReverseY not supported by this camera:", err)
	}

	return nil
}

// Disconnect closes and destroys the camera device.
func (c *Camera) Disconnect() error {
	// Stop continuous acquisition first.
	if err := c.StopGrabbing(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.device != nil {
		C.PylonDeviceClose(c.device)
		C.PylonDestroyDevice(c.device)
		c.device = nil
	}

	c.connected = false

	return nil
}

// IsConnected returns the current connection state.
func (c *Camera) IsConnected() bool {

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.connected
}

// Close releases camera resources and terminates Pylon.
func (c *Camera) Close() error {
	disconnectErr := c.Disconnect()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.initialized {
		C.terminate_pylon_runtime()
		c.initialized = false
		c.pixelFormatConfigured = false
		c.pixelFormat = ""
		c.device = nil
		c.connected = false
	}

	return disconnectErr
}
