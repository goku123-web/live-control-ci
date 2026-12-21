package microscope

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
)

type Controller struct {
	port serial.Port
	mu   sync.Mutex
}

const (
	DefaultPort     = "/dev/ttyACM0"
	DefaultBaudRate = 38400
	MovementTimeout = 60 * time.Second
)

// portName: SERIAL_PORT overrides the stage port (Windows machines set a
// COM port, e.g. COM3 — ports above COM9 need \\.\COM10 syntax).
func portName() string {
	if p := os.Getenv("SERIAL_PORT"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		return "COM3"
	}
	return DefaultPort
}

// Connect opens the microscope serial connection.
func (c *Controller) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.port != nil {
		return nil
	}

	mode := &serial.Mode{
		BaudRate: DefaultBaudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}

	port, err := serial.Open(portName(), mode)
	if err != nil {
		return fmt.Errorf("serial connection failed: %w", err)
	}

	// port.SetReadTimeout(time.Second)
	port.SetReadTimeout(100 * time.Millisecond)

	c.port = port

	// Initial communication.
	response, err := c.sendRecvLocked("hello")
	if err != nil {
		_ = c.port.Close()
		c.port = nil
		return fmt.Errorf("microscope hello failed: %w", err)
	}

	returnResponse := strings.TrimSpace(response)
	if returnResponse == "" {
		_ = c.port.Close()
		c.port = nil
		return fmt.Errorf("microscope did not respond to hello")
	}

	return nil
}

// Disconnect closes the serial connection.
func (c *Controller) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.port == nil {
		return nil
	}

	err := c.port.Close()
	c.port = nil

	return err
}

// IsConnected checks whether the serial port is open.
func (c *Controller) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.port != nil
}

func (c *Controller) readAll() (string, error) {

	// Always restore the normal timeout and clear stale input.
	defer func() {
		_ = c.port.SetReadTimeout(100 * time.Millisecond)
		_ = c.port.ResetInputBuffer()
	}()

	var response strings.Builder
	buffer := make([]byte, 200)

	for {
		n, err := c.port.Read(buffer)

		if n > 0 {
			response.Write(buffer[:n])

			readBuffer := response.String()

			// Board acknowledged the command.
			if strings.Contains(readBuffer, "Ok") {
				if err := c.port.SetReadTimeout(MovementTimeout); err != nil {
					return readBuffer, fmt.Errorf("failed to set movement timeout: %w", err)
				}
			}

			// Movement completion response.
			if strings.Contains(readBuffer, "Ok\r\nD") {
				if !strings.Contains(readBuffer, "Done") {
					readBuffer += "one"
				}
				return readBuffer, nil
			}

			if strings.Contains(readBuffer, "Done") {
				return readBuffer, nil
			}

			// Version command response.
			if strings.Contains(readBuffer, "version") {
				return readBuffer, nil
			}
		}

		if err != nil {
			return response.String(), fmt.Errorf("response read failed: %w", err)
		}

		if n == 0 {
			return response.String(), nil
		}
	}
}

func (c *Controller) sendRecvLocked(cmd string) (string, error) {
	if c.port == nil {
		return "", fmt.Errorf("microscope is not connected")
	}

	// Always start with normal timeout.
	// if err := c.port.SetReadTimeout(100 * time.Millisecond); err != nil {
	// 	return "", fmt.Errorf("failed to set read timeout: %w", err)
	// }

	_, err := c.port.Write([]byte(cmd + "\r\n"))
	if err != nil {
		return "", fmt.Errorf("command write failed: %w", err)
	}

	resp, err := c.readAll()
	if err != nil {
		return resp, fmt.Errorf("response read failed: %w", err)
	}

	return resp, err
}

// Send sends a command and returns the microscope response.
func (c *Controller) Send(cmd string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.sendRecvLocked(cmd)
}
