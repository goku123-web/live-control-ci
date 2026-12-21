package session

import (
	"errors"
	"sync"
)

var (
	ErrControlWithTechnician = errors.New(
		"control is with the technician",
	)

	ErrNoSession = errors.New(
		"no active session",
	)
)

// WebConn is the browser connection the manager notifies and
// drops when a session ends.
type WebConn interface {
	Notify(messageType, message string)
	Close()
}

// Manager tracks the single web session and who holds microscope
// control: the technician (owner == nil) or the doctor (owner ==
// the browser connection, reported to the UI as the doctor's
// email). Ownership changes only when the doctor connects,
// disconnects, or the technician takes control.
type Manager struct {
	mu     sync.Mutex
	active bool
	doctor string

	// conn is the live browser connection — its pointer is the
	// session identity.
	conn  WebConn
	owner WebConn

	guiNotifiers []func(owner string)

	slideRequestNotifiers []func(doctor string)
	slideRevokeNotifiers  []func()
}

func NewManager() *Manager {
	return &Manager{}
}

// AddGUINotifier registers a callback invoked on every control
// ownership change — each UI part registers its own.
func (m *Manager) AddGUINotifier(fn func(owner string)) {

	m.mu.Lock()
	defer m.mu.Unlock()

	m.guiNotifiers = append(m.guiNotifiers, fn)
}

// notifyGUI fans an ownership change out to every registered UI
// callback. Callers hold m.mu; callbacks only schedule work.
func (m *Manager) notifyGUI(owner string) {

	for _, fn := range m.guiNotifiers {
		fn(owner)
	}
}

// AddSlideRequestNotifier registers a callback invoked when the
// connected doctor asks for the slide from the web UI — each UI
// part registers its own.
func (m *Manager) AddSlideRequestNotifier(fn func(doctor string)) {

	m.mu.Lock()
	defer m.mu.Unlock()

	m.slideRequestNotifiers = append(m.slideRequestNotifiers, fn)
}

// RequestSlide relays the connected doctor's slide request to the
// registered lab UI callbacks; no-op when no doctor is connected.
// The browser is told separately that its request went out.
func (m *Manager) RequestSlide() {

	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.active {
		return
	}

	for _, fn := range m.slideRequestNotifiers {
		fn(m.doctor)
	}
}

// AddSlideRevokeNotifier registers a callback invoked when the
// connected doctor cancels their slide request from the web UI.
func (m *Manager) AddSlideRevokeNotifier(fn func()) {

	m.mu.Lock()
	defer m.mu.Unlock()

	m.slideRevokeNotifiers = append(m.slideRevokeNotifiers, fn)
}

// RevokeSlideRequest relays the connected doctor's cancellation to
// the registered lab UI callbacks; no-op when no doctor is
// connected.
func (m *Manager) RevokeSlideRequest() {

	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.active {
		return
	}

	for _, fn := range m.slideRevokeNotifiers {
		fn()
	}
}

// NotifyWeb pushes a message to the connected doctor's socket.
func (m *Manager) NotifyWeb(messageType, message string) {

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.conn != nil {
		m.conn.Notify(messageType, message)
	}
}

// Start admits a browser connection. If another browser is
// already connected:
//
//  1. Save old session
//  2. Make new session active
//  3. Cleanup old session
//
// The old cleanup cannot remove the new session because it
// checks the connection pointer.
func (m *Manager) Start(doctor string, conn WebConn) {

	m.mu.Lock()

	oldConn := m.conn

	// New browser becomes active immediately.
	m.active = true
	m.doctor = doctor
	m.conn = conn

	// Control held by the replaced browser ends with it; a
	// technician holding control keeps it.
	if oldConn != nil && m.owner == oldConn {

		m.owner = nil

		m.notifyGUI("")
	}

	m.mu.Unlock()

	// Cleanup previous browser outside the mutex.
	if oldConn != nil {

		// Inform old browser before the kick closes its socket.
		oldConn.Notify("session-ended",
			"Streaming stopped because another browser connected")
		oldConn.Close()
	}
}

func (m *Manager) Stop(conn WebConn) {

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.conn != conn {
		return
	}

	m.active = false
	m.doctor = ""
	m.conn = nil

	// Socket gone — control returns to the technician.
	m.owner = nil

	// Session state changed — let the UI refresh.
	m.notifyGUI("")
}

// DisconnectDoctor ends the active web session from the lab
// side: the browser is told its session ended, the socket is
// dropped, state clears, and the GUI refreshes. It is the common
// path behind Revoke (remote access) and Disconnect (control
// section). A non-empty email only acts on that doctor's
// session; "" disconnects whoever is connected.
func (m *Manager) DisconnectDoctor(email string) {

	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.active || (email != "" && m.doctor != email) {
		return
	}

	// Tell the browser first — the message goes out over the
	// socket before the kick closes it.
	m.conn.Notify("session-ended", "Access ended by technician")

	m.active = false
	m.doctor = ""

	// Drop the socket so the server's read loop breaks and its
	// deferred cleanup (peer close) runs.
	m.conn.Close()
	m.conn = nil
	m.owner = nil

	m.notifyGUI("")
}

func (m *Manager) IsActive() bool {

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.active
}

// Doctor returns the email of the connected web session, or ""
// when no doctor is connected.
func (m *Manager) Doctor() string {

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.doctor
}

// -----------------------------------------
// Control ownership: doctor or technician, never both.
// -----------------------------------------

// ownerEmail translates the owning connection to the doctor's
// email for the UI. Callers hold m.mu.
func (m *Manager) ownerEmail() string {

	if m.owner == nil || m.owner != m.conn {
		return ""
	}

	return m.doctor
}

// HandControl gives the freshly connected doctor control. It only
// succeeds when the technician is not holding it.
func (m *Manager) HandControl(conn WebConn) error {

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.owner != nil {
		return ErrControlWithTechnician
	}

	m.owner = conn

	m.notifyGUI(m.ownerEmail())

	return nil
}

// TakeControl returns the microscope to the technician.
func (m *Manager) TakeControl() {

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.owner == nil {
		return
	}

	m.owner = nil

	m.notifyGUI("")

	if m.conn != nil {
		m.conn.Notify("control-lost", "Control taken by technician")
	}
}

// ReleaseControl gives control to the active web session — the
// reverse of TakeControl. Fails when no doctor is connected.
func (m *Manager) ReleaseControl() error {

	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.active {
		return ErrNoSession
	}

	m.owner = m.conn

	m.notifyGUI(m.ownerEmail())

	m.conn.Notify("control-granted", "Control released by technician")

	return nil
}

// Authorize reports whether a web session may command the
// microscope right now. Called before every web control command.
func (m *Manager) Authorize(conn WebConn) error {

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.owner != conn {
		return ErrControlWithTechnician
	}

	return nil
}

// Owner returns who currently holds control: "" for the
// technician, otherwise the doctor's email.
func (m *Manager) Owner() string {

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.ownerEmail()
}
