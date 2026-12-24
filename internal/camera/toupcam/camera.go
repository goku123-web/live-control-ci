package toupcam

/*
#cgo CFLAGS: -I/opt/toupcamsdk.20261205/inc
#cgo LDFLAGS: -ltoupcam -L/opt/toupcamsdk.20261205/linux/x86
#include <toupcam.h>
*/
import "C"

import (
	"errors"
	"sync"
)

type Camera struct {
	mu        sync.Mutex
	device    C.HToupcam
	connected bool
}

func Enumerate() (int, error) {
	var devices [C.TOUPCAM_MAX]C.ToupcamDeviceV2

	n := C.Toupcam_EnumV2(&devices[0])

	return int(n), nil
}

// IsAvailable checks whether a ToupCam camera is available.
func IsAvailable() (bool, string, string, error) {

	// Check native ToupTek SDK.
	n, err := Enumerate()
	if err != nil {
		return false, "", "", err
	}

	if n > 0 {
		return true, "ToupCam (ToupTek native)", "", nil
	}

	return false, "", "", nil
}

func (c *Camera) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return nil
	}

	return errors.New("ToupCam connection not implemented yet")
}

func (c *Camera) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil
	}

	c.connected = false
	c.device = nil

	return nil
}

func (c *Camera) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.connected
}

func (c *Camera) Close() error {
	return c.Disconnect()
}
