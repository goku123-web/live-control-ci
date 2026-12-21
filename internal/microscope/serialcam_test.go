package microscope

import (
	"strings"
	"testing"
	"time"

	"go.bug.st/serial"
)

// fakePort replaces the real serial device.
type fakePort struct {
	responses []byte
	written   []byte
	timeout   time.Duration
}

func (p *fakePort) Read(b []byte) (int, error) {
	if len(p.responses) == 0 {
		return 0, nil
	}
	n := copy(b, p.responses)
	p.responses = p.responses[n:]
	return n, nil
}

func (p *fakePort) Write(b []byte) (int, error) {
	p.written = append(p.written, b...)
	return len(b), nil
}

func (p *fakePort) Close() error               { return nil }
func (p *fakePort) ResetInputBuffer() error    { return nil }
func (p *fakePort) ResetOutputBuffer() error   { return nil }
func (p *fakePort) SetMode(*serial.Mode) error { return nil }
func (p *fakePort) Drain() error               { return nil }
func (p *fakePort) SetDTR(bool) error          { return nil }
func (p *fakePort) SetRTS(bool) error          { return nil }
func (p *fakePort) Break(time.Duration) error  { return nil }

func (p *fakePort) GetModemStatusBits() (*serial.ModemStatusBits, error) {
	return &serial.ModemStatusBits{}, nil
}

func (p *fakePort) SetReadTimeout(t time.Duration) error {
	p.timeout = t
	return nil
}

func newTestController(resp string) (*Controller, *fakePort) {
	p := &fakePort{responses: []byte(resp)}
	return &Controller{port: p}, p
}

func TestSendWritesCommandAndReadsDone(t *testing.T) {
	c, p := newTestController("Ok\r\nDone")

	resp, err := c.Send("move x100")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(resp, "Done") {
		t.Errorf("response = %q, want it to contain Done", resp)
	}
	if !strings.Contains(string(p.written), "move x100\r\n") {
		t.Errorf("written = %q, want it to contain the command", p.written)
	}
}

func TestSendVersionResponse(t *testing.T) {
	c, _ := newTestController("version 2.1")

	resp, err := c.Send("version")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(resp, "version") {
		t.Errorf("response = %q", resp)
	}
}

func TestSendNotConnected(t *testing.T) {
	c := &Controller{}

	if _, err := c.Send("move x100"); err == nil {
		t.Fatal("expected error, got nil")
	}
}
