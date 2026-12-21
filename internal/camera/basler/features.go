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
	"unsafe"
)

// ======================================================
// GET INTEGER FEATURE
// ======================================================

// func (c *Camera) getIntFeature(name string) (int64, error) {

// 	cName := C.CString(name)
// 	defer C.free(unsafe.Pointer(cName))

// 	var value C.int64_t

// 	ret := C.PylonDeviceGetIntegerFeature(
// 		c.device,
// 		cName,
// 		&value,
// 	)

// 	if ret != C.GENAPI_E_OK {

// 		return 0, fmt.Errorf("get %s failed: 0x%x", name, uint32(ret))
// 	}

// 	return int64(value), nil
// }

// func (c *Camera) getFloatFeature(name string) (float64, error) {
// 	cName := C.CString(name)
// 	defer C.free(unsafe.Pointer(cName))

// 	var value C.double

// 	ret := C.PylonDeviceGetFloatFeature(
// 		c.device,
// 		cName,
// 		&value,
// 	)

// 	if ret != C.GENAPI_E_OK {
// 		return 0, fmt.Errorf(
// 			"get %s failed: 0x%x",
// 			name,
// 			uint32(ret),
// 		)
// 	}

// 	return float64(value), nil
// }

// ======================================================
// GET STRING FEATURE
// ======================================================

// func (c *Camera) getStringFeature(name string) (string, error) {

// 	cName := C.CString(name)
// 	defer C.free(unsafe.Pointer(cName))

// 	buf := make([]byte, 256)
// 	bufLen := C.size_t(len(buf))

// 	ret := C.PylonDeviceFeatureToString(
// 		c.device,
// 		cName,
// 		(*C.char)(unsafe.Pointer(&buf[0])),
// 		&bufLen,
// 	)

// 	if ret != C.GENAPI_E_OK {

// 		return "", fmt.Errorf("get %s failed: 0x%x", name, uint32(ret))
// 	}

// 	return string(buf[:bufLen]), nil
// }

// ======================================================
// SET STRING FEATURE
// ======================================================

func (c *Camera) setStringFeature(name string, value string) error {

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	cValue := C.CString(value)
	defer C.free(unsafe.Pointer(cValue))

	ret := C.PylonDeviceFeatureFromString(c.device, cName, cValue)

	if ret != C.GENAPI_E_OK {
		return fmt.Errorf("set %s=%s failed: 0x%x", name, value, uint32(ret))
	}

	return nil
}

// ======================================================
// SET FLOAT FEATURE
// ======================================================

func (c *Camera) setFloatFeature(name string, value float64) error {

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	ret := C.PylonDeviceSetFloatFeature(
		c.device,
		cName,
		C.double(value),
	)

	if ret != C.GENAPI_E_OK {

		return fmt.Errorf(
			"set %s=%f failed: 0x%x",
			name,
			value,
			uint32(ret),
		)
	}

	return nil
}

// func (c *Camera) setIntegerFeature(name string, value int64) error {

// 	cName := C.CString(name)
// 	defer C.free(unsafe.Pointer(cName))

// 	ret := C.PylonDeviceSetIntegerFeature(
// 		c.device,
// 		cName,
// 		C.int64_t(value),
// 	)

// 	if ret != C.GENAPI_E_OK {
// 		return fmt.Errorf(
// 			"set %s=%d failed: 0x%x",
// 			name,
// 			value,
// 			uint32(ret),
// 		)
// 	}

// 	return nil
// }

// ======================================================
// SET BOOLEAN FEATURE
// ======================================================

func (c *Camera) setBooleanFeature(name string, value bool) error {

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	ret := C.PylonDeviceSetBooleanFeature(
		c.device,
		cName,
		C._Bool(value),
	)

	if ret != C.GENAPI_E_OK {
		return fmt.Errorf(
			"set %s=%t failed: 0x%x",
			name,
			value,
			uint32(ret),
		)
	}

	return nil
}
