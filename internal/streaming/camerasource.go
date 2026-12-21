package streaming

import (
	"context"
	"fmt"
	"image"
	"sync"
	"time"
)

// FrameSource is implemented by every camera the stream can show.
type FrameSource interface {
	StartGrabbing() error
	RetrieveFrame() (image.Image, error)
	StopGrabbing() error
}

// Switcher owns the camera the live stream shows. The Basler keeps
// grabbing while the webcam is live (GUI feed and autofocus still
// use it); the webcam is only open while it is active.
type Switcher struct {
	mu      sync.Mutex
	active  string
	sources map[string]FrameSource
}

func NewSwitcher(basler, webcam FrameSource) *Switcher {
	return &Switcher{
		active: "basler",
		sources: map[string]FrameSource{
			"basler": basler,
			"webcam": webcam,
		},
	}
}

func (s *Switcher) Active() FrameSource {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.sources[s.active]
}

func (s *Switcher) ActiveName() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.active
}

// Toggle switches between the two cameras. Switching to the webcam
// first proves it delivers a frame, so a missing camera leaves the
// stream untouched on the Basler.
func (s *Switcher) Toggle() (string, error) {

	s.mu.Lock()

	next := "basler"
	if s.active == "basler" {
		next = "webcam"
	}

	previous := s.active
	target := s.sources[next]

	s.mu.Unlock()

	if next == "webcam" {

		if err := target.StartGrabbing(); err != nil {
			return "", err
		}

		if _, err := target.RetrieveFrame(); err != nil {
			_ = target.StopGrabbing()
			return "", fmt.Errorf("webcam not available: %w", err)
		}
	}

	s.mu.Lock()
	s.active = next
	s.mu.Unlock()

	if previous == "webcam" {
		_ = s.sources["webcam"].StopGrabbing()
	}

	return next, nil
}

// CameraSource adapts the active camera to the EncodedSource
// interface consumed by Broadcaster:
//
//	camera grab loop → H.264 encoder → emit (access unit)
type CameraSource struct {
	Switcher *Switcher
	FPS      int
}

func NewCameraSource(switcher *Switcher) *CameraSource {
	return &CameraSource{Switcher: switcher, FPS: 30}
}

// Run encodes frames from the active camera. When the Switcher
// changes cameras, the loop restarts so the encoder is rebuilt for
// the new frame size — no WebRTC renegotiation is needed because
// the new encoder starts with a keyframe.
func (s *CameraSource) Run(ctx context.Context, emit func([]byte) error) error {

	for {

		camera := s.Switcher.Active()

		err := s.runCamera(ctx, camera, emit)

		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			return err
		}

		if s.Switcher.Active() == camera {
			return nil
		}
	}
}

func (s *CameraSource) runCamera(ctx context.Context, camera FrameSource, emit func([]byte) error) error {

	// StartGrabbing is idempotent: the GUI feed may already run it.
	if err := camera.StartGrabbing(); err != nil {
		return fmt.Errorf("start camera grabbing: %w", err)
	}

	// The first frame decides the encoder input layout.
	frame, err := camera.RetrieveFrame()

	if err != nil {
		return fmt.Errorf("read first camera frame: %w", err)
	}

	grayScale, pix, stride, width, height, err := framePixels(frame)

	if err != nil {
		return err
	}

	encoder, err := newH264Encoder(width, height, s.FPS, grayScale, emit)

	if err != nil {
		return fmt.Errorf("create H.264 encoder: %w", err)
	}

	defer closeH264Encoder(encoder)

	// Frame pacing: the camera may deliver faster than the
	// encoder fps. Dropping early frames keeps the H.264 timeline
	// real-time.
	minInterval := time.Second / time.Duration(s.FPS) * 9 / 10

	var lastFrame time.Time

	for {

		select {

		case <-ctx.Done():
			return nil

		default:
		}

		now := time.Now()

		if lastFrame.IsZero() || now.Sub(lastFrame) >= minInterval {

			if err := encodeH264Frame(encoder, pix, stride); err != nil {
				return err
			}

			lastFrame = now
		}

		frame, err = camera.RetrieveFrame()

		if err != nil {

			// The camera was switched away from and stopped.
			if s.Switcher.Active() != camera {
				return nil
			}

			// A timeout is not necessarily a camera failure.
			if err.Error() == "frame retrieval timeout" {
				continue
			}

			return fmt.Errorf("grab camera frame: %w", err)
		}

		if s.Switcher.Active() != camera {
			return nil
		}

		nextGray, nextPix, nextStride, _, _, err := framePixels(frame)

		if err != nil {
			return err
		}

		// The encoder layout is fixed after creation.
		if nextGray != grayScale {
			return fmt.Errorf("camera pixel format changed mid-stream")
		}

		pix = nextPix
		stride = nextStride
	}
}

// framePixels returns the raw bytes of a camera frame for the
// encoder, together with the row stride. The stride may exceed
// the packed row size when the camera pads rows (pylon PaddingX);
// the encoder consumes padded rows directly, so the bytes are
// never copied.
func framePixels(frame image.Image) (grayScale bool, pix []byte, stride, width, height int, err error) {

	switch f := frame.(type) {

	case *image.Gray:
		return true, f.Pix, f.Stride, f.Rect.Dx(), f.Rect.Dy(), nil

	case *image.RGBA:
		return false, f.Pix, f.Stride, f.Rect.Dx(), f.Rect.Dy(), nil
	}

	return false, nil, 0, 0, 0, fmt.Errorf("unsupported frame type %T", frame)
}
