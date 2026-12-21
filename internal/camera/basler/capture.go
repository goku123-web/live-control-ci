package basler

/*
// linux: the pylon SDK lives at a fixed /opt/pylon path. On Windows these
// flags are absent — build-exe.ps1 passes the SDK's include dir and import
// libs via CGO_CFLAGS/CGO_LDFLAGS instead (Windows lib names are versioned).
#cgo linux CFLAGS: -I/opt/pylon/include
#cgo linux LDFLAGS: -L/opt/pylon/lib -Wl,-rpath,/opt/pylon/lib -lpylonc -lpylonbase -lpylonutility

#include <stdlib.h>
#include <stdint.h>
#include <pylonc/PylonC.h>
*/
import "C"

import (
	"fmt"
	"image"
	"unsafe"
)

const streamBufferCount = 5

// Holds all resources required for continuous acquisition.
type streamState struct {
	grabber    C.PYLON_STREAMGRABBER_HANDLE
	waitObject C.PYLON_WAITOBJECT_HANDLE

	buffers       []unsafe.Pointer
	bufferHandles []C.PYLON_STREAMBUFFER_HANDLE

	payloadSize C.size_t

	streamOpened       bool
	prepared           bool
	streamingStarted   bool
	acquisitionStarted bool
}

// StartGrabbing starts continuous image acquisition.
func (c *Camera) StartGrabbing() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.initialized {
		return fmt.Errorf("Pylon SDK is not initialized")
	}

	if !c.connected || c.device == nil {
		return fmt.Errorf("camera is not connected")
	}

	if c.stream != nil {
		return nil
	}

	s := &streamState{}
	c.stream = s

	// If any setup operation fails, release resources already allocated.
	fail := func(message string, result C.GENAPIC_RESULT) error {
		cleanupErr := c.stopGrabbingLocked()

		if cleanupErr != nil {
			return fmt.Errorf(
				"%s: code %d; cleanup error: %v",
				message,
				int(result),
				cleanupErr,
			)
		}

		return fmt.Errorf("%s: code %d", message, int(result))
	}

	// 1. Pixel format: already negotiated in Connect() and stored in
	// c.pixelFormat. It must NOT be overridden here — the old code
	// forced Mono8, which silently discarded the color mode.

	// 2. Configure continuous acquisition mode.
	acquisitionMode := C.CString("AcquisitionMode")
	continuous := C.CString("Continuous")

	result := C.PylonDeviceFeatureFromString(
		c.device,
		acquisitionMode,
		continuous,
	)

	C.free(unsafe.Pointer(acquisitionMode))
	C.free(unsafe.Pointer(continuous))

	if int(result) != 0 {
		return fail("could not configure AcquisitionMode", result)
	}

	// 3. Check stream-grabber channels.
	var streamCount C.size_t

	result = C.PylonDeviceGetNumStreamGrabberChannels(
		c.device,
		&streamCount,
	)

	if int(result) != 0 {
		return fail("could not get stream-grabber channels", result)
	}

	if streamCount == 0 {
		_ = c.stopGrabbingLocked()
		return fmt.Errorf("camera has no stream-grabber channels")
	}

	// 4. Get stream grabber.
	result = C.PylonDeviceGetStreamGrabber(
		c.device,
		0,
		&s.grabber,
	)

	if int(result) != 0 {
		return fail("could not get stream grabber", result)
	}

	// 5. Open stream grabber.
	result = C.PylonStreamGrabberOpen(s.grabber)

	if int(result) != 0 {
		return fail("could not open stream grabber", result)
	}

	s.streamOpened = true

	// 6. Get wait object.
	result = C.PylonStreamGrabberGetWaitObject(
		s.grabber,
		&s.waitObject,
	)

	if int(result) != 0 {
		return fail("could not get wait object", result)
	}

	// 7. Get image payload size.
	result = C.PylonStreamGrabberGetPayloadSize(
		c.device,
		s.grabber,
		&s.payloadSize,
	)

	if int(result) != 0 {
		return fail("could not get payload size", result)
	}

	if s.payloadSize == 0 {
		_ = c.stopGrabbingLocked()
		return fmt.Errorf("invalid camera payload size")
	}

	// 8. Configure stream-grabber buffers.
	result = C.PylonStreamGrabberSetMaxNumBuffer(
		s.grabber,
		C.size_t(streamBufferCount),
	)

	if int(result) != 0 {
		return fail("could not set maximum buffer count", result)
	}

	result = C.PylonStreamGrabberSetMaxBufferSize(
		s.grabber,
		s.payloadSize,
	)

	if int(result) != 0 {
		return fail("could not set maximum buffer size", result)
	}

	// 9. Prepare stream grabber.
	result = C.PylonStreamGrabberPrepareGrab(s.grabber)

	if int(result) != 0 {
		return fail("could not prepare stream grabber", result)
	}

	s.prepared = true

	// 10. Allocate, register and queue buffers.
	for i := 0; i < streamBufferCount; i++ {

		buffer := C.malloc(s.payloadSize)

		if buffer == nil {
			_ = c.stopGrabbingLocked()
			return fmt.Errorf("could not allocate stream buffer %d", i)
		}

		var bufferHandle C.PYLON_STREAMBUFFER_HANDLE

		result = C.PylonStreamGrabberRegisterBuffer(
			s.grabber,
			buffer,
			s.payloadSize,
			&bufferHandle,
		)

		if int(result) != 0 {
			C.free(buffer)
			return fail("could not register stream buffer", result)
		}

		// Keep the C-allocated memory and its handle.
		s.buffers = append(s.buffers, buffer)
		s.bufferHandles = append(s.bufferHandles, bufferHandle)

		// Queue buffer for camera acquisition.
		result = C.PylonStreamGrabberQueueBuffer(
			s.grabber,
			bufferHandle,
			nil,
		)

		if int(result) != 0 {
			return fail("could not queue stream buffer", result)
		}
	}

	// 11. Start stream engine.
	result = C.PylonStreamGrabberStartStreamingIfMandatory(
		s.grabber,
	)

	if int(result) != 0 {
		return fail("could not start stream engine", result)
	}

	s.streamingStarted = true

	// 12. Start camera acquisition.
	startCommand := C.CString("AcquisitionStart")

	result = C.PylonDeviceExecuteCommandFeature(
		c.device,
		startCommand,
	)

	C.free(unsafe.Pointer(startCommand))

	if int(result) != 0 {
		return fail("could not start camera acquisition", result)
	}

	s.acquisitionStarted = true

	return nil
}

// RetrieveFrame waits for the next frame from continuous acquisition.
func (c *Camera) RetrieveFrame() (image.Image, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.stream == nil {
		return nil, fmt.Errorf("continuous acquisition is not running")
	}

	s := c.stream

	// 1. Wait until a frame is available.
	var ready C._Bool

	result := C.PylonWaitObjectWait(
		s.waitObject,
		C.uint32_t(1000),
		&ready,
	)

	if int(result) != 0 {
		return nil, fmt.Errorf("Pylon wait failed: code %d", int(result))
	}

	if !bool(ready) {
		return nil, fmt.Errorf("frame retrieval timeout")
	}

	// 2. Retrieve completed buffer.
	var grabResult C.PylonGrabResult_t
	ready = false

	result = C.PylonStreamGrabberRetrieveResult(
		s.grabber,
		&grabResult,
		&ready,
	)

	if int(result) != 0 {
		return nil, fmt.Errorf("could not retrieve frame: code %d", int(result))
	}

	if !bool(ready) {
		return nil, fmt.Errorf("no completed frame available")
	}

	// 3. Validate frame.
	width := int(grabResult.SizeX)
	height := int(grabResult.SizeY)

	// Bytes per pixel of the active camera format: BGR8 = 3, Mono8 = 1.
	bpp := 1
	if c.pixelFormat != "Mono8" {
		bpp = 3
	}

	stride := width*bpp + int(grabResult.PaddingX)

	var frame image.Image
	var frameErr error

	if grabResult.Status != C.Grabbed {
		frameErr = fmt.Errorf("camera returned an unsuccessful frame")
	} else if width <= 0 || height <= 0 {
		frameErr = fmt.Errorf("invalid frame dimensions: %dx%d", width, height)

	} else {
		requiredSize := stride * height

		if C.size_t(requiredSize) > s.payloadSize {
			frameErr = fmt.Errorf("frame size exceeds camera payload")
		} else {
			// 4. Copy camera memory into Go-owned memory.
			// The camera buffer must be requeued after this copy.
			buffer := make([]byte, requiredSize)

			source := unsafe.Slice(
				(*byte)(grabResult.pBuffer),
				requiredSize,
			)

			copy(buffer, source)

			if c.pixelFormat == "Mono8" {
				// Grayscale: 1 byte per pixel maps directly.
				frame = &image.Gray{
					Pix:    buffer,
					Stride: stride,
					Rect:   image.Rect(0, 0, width, height),
				}
			} else {
				// BGR8 -> RGBA: expand 3 bytes per pixel to 4,
				// swap blue/red order, add full alpha.
				rgba := image.NewRGBA(
					image.Rect(0, 0, width, height),
				)

				for y := 0; y < height; y++ {

					for x := 0; x < width; x++ {

						src := y*stride + x*3
						dst := rgba.PixOffset(x, y)

						rgba.Pix[dst+0] = buffer[src+2] // R
						rgba.Pix[dst+1] = buffer[src+1] // G
						rgba.Pix[dst+2] = buffer[src]   // B
						rgba.Pix[dst+3] = 0xFF
					}
				}

				frame = rgba
			}
		}
	}

	// 5. Requeue the buffer so the camera can use it again.
	result = C.PylonStreamGrabberQueueBuffer(
		s.grabber,
		grabResult.hBuffer,
		grabResult.Context,
	)

	if int(result) != 0 {
		return nil, fmt.Errorf("could not requeue camera buffer: code %d", int(result))
	}

	if frameErr != nil {
		return nil, frameErr
	}

	return frame, nil
}

// StopGrabbing releases continuous-acquisition resources.
// The caller must hold c.mu.
func (c *Camera) stopGrabbingLocked() error {
	s := c.stream

	if s == nil {
		return nil
	}

	var firstError error

	recordError := func(operation string, result C.GENAPIC_RESULT) {
		if int(result) != 0 && firstError == nil {
			firstError = fmt.Errorf(
				"%s: code %d",
				operation,
				int(result),
			)
		}
	}

	// 1. Stop camera acquisition.
	if s.acquisitionStarted {
		command := C.CString("AcquisitionStop")

		result := C.PylonDeviceExecuteCommandFeature(
			c.device,
			command,
		)

		C.free(unsafe.Pointer(command))
		recordError("AcquisitionStop failed", result)

		s.acquisitionStarted = false
	}

	// 2. Stop stream engine.
	if s.streamingStarted {
		result := C.PylonStreamGrabberStopStreamingIfMandatory(
			s.grabber,
		)

		recordError("could not stop stream engine", result)
		s.streamingStarted = false
	}

	if s.prepared {
		// 3. Flush queued buffers.
		result := C.PylonStreamGrabberFlushBuffersToOutput(
			s.grabber,
		)

		recordError("could not flush stream buffers", result)

		// 4. Drain completed/canceled buffers.
		for {
			var grabResult C.PylonGrabResult_t
			var ready C._Bool

			result = C.PylonStreamGrabberRetrieveResult(
				s.grabber,
				&grabResult,
				&ready,
			)

			if int(result) != 0 {
				recordError("could not drain stream buffers", result)
				break
			}

			if !bool(ready) {
				break
			}
		}

		// 5. Deregister buffers and free their C memory.
		for i, handle := range s.bufferHandles {
			result = C.PylonStreamGrabberDeregisterBuffer(
				s.grabber,
				handle,
			)

			recordError("could not deregister stream buffer", result)

			C.free(s.buffers[i])
		}

		s.buffers = nil
		s.bufferHandles = nil

		// 6. Finish grab.
		result = C.PylonStreamGrabberFinishGrab(s.grabber)
		recordError("could not finish grab", result)

		s.prepared = false
	}

	// 7. Close stream grabber.
	if s.streamOpened {
		result := C.PylonStreamGrabberClose(s.grabber)
		recordError("could not close stream grabber", result)

		s.streamOpened = false
	}

	c.stream = nil

	return firstError
}

// StopGrabbing is the public, thread-safe stop method.
func (c *Camera) StopGrabbing() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.stopGrabbingLocked()
}
