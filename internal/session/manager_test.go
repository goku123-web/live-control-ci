package session_test

// Unit tests for the session state machine.
//
// Conventions used here:
//   - File lives NEXT TO the code it tests (manager.go), named
//     <source>_test.go — Go's test tooling discovers it via
//     `go test ./...`.
//   - Package is "session_test" (black box): the test may only use
//     the exported API, exactly like server/websocket.go does.
//   - errors.Is for sentinel errors, fakeConn spies for the browser
//     socket, closures for callbacks, table-driven cases for "many
//     inputs, one code path".
//
// The session identity is the WebConn pointer handed to Start, so
// the tests distinguish sessions by distinct fakeConn values the
// same way the server distinguishes them by socket.

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/live-control/internal/session"
)

// fakeConn records what the manager pushed out to a browser
// socket: every Notify and the single Close that ends it.
type fakeConn struct {
	lastType string
	lastMsg  string
	closed   bool
}

func (c *fakeConn) Notify(messageType, message string) {

	c.lastType, c.lastMsg = messageType, message
}

func (c *fakeConn) Close() {
	c.closed = true
}

func TestStartAndStop(t *testing.T) {
	m := session.NewManager()
	conn := &fakeConn{}

	if m.IsActive() {
		t.Fatal("fresh manager should not have an active session")
	}

	m.Start("doctor@example.com", conn)

	if !m.IsActive() {
		t.Fatal("session should be active after Start")
	}

	if got := m.Doctor(); got != "doctor@example.com" {
		t.Fatalf("Doctor() = %q, want %q", got, "doctor@example.com")
	}

	m.Stop(conn)

	if m.IsActive() {
		t.Fatal("session should be inactive after Stop")
	}

	if got := m.Doctor(); got != "" {
		t.Fatalf("Doctor() after Stop = %q, want empty", got)
	}
}

func TestStopIgnoresWrongConnection(t *testing.T) {
	m := session.NewManager()

	live := &fakeConn{}
	m.Start("doctor@example.com", live)

	// A stale or duplicate disconnect from another socket must be
	// a no-op.
	m.Stop(&fakeConn{})

	if !m.IsActive() {
		t.Fatal("Stop with a wrong connection must not clear the session")
	}
	if live.closed {
		t.Fatal("Stop with a wrong connection must not close the live socket")
	}
}

// The new Start replaces an already-connected browser instead of
// rejecting the second one: the old socket is told its session
// ended and dropped, and the newcomer takes over.
func TestStartReplacesPreviousBrowser(t *testing.T) {
	m := session.NewManager()

	old := &fakeConn{}
	m.Start("a@example.com", old)
	_ = m.HandControl(old) // old browser holds control

	var guiOwners []string
	m.AddGUINotifier(func(owner string) { guiOwners = append(guiOwners, owner) })

	fresh := &fakeConn{}
	m.Start("b@example.com", fresh)

	if old.lastType != "session-ended" {
		t.Errorf("old socket message type = %q, want %q",
			old.lastType, "session-ended")
	}
	if !old.closed {
		t.Error("old socket should have been closed")
	}
	if !m.IsActive() {
		t.Fatal("session should stay active across the replacement")
	}
	if got := m.Doctor(); got != "b@example.com" {
		t.Fatalf("Doctor() = %q, want the replacing doctor", got)
	}

	// Control held by the replaced browser ends with it — the GUI
	// must see the technician back in charge.
	if got := m.Owner(); got != "" {
		t.Errorf("Owner() after replacement = %q, want \"\" (technician)", got)
	}
	if len(guiOwners) != 1 || guiOwners[0] != "" {
		t.Errorf("GUI notifiers saw %v, want a single \"\" (technician)", guiOwners)
	}
}

// The old browser's handler still runs its deferred Stop after
// being replaced; that cleanup must not clear the new session.
func TestStopAfterReplacementSparesNewSession(t *testing.T) {
	m := session.NewManager()

	old := &fakeConn{}
	m.Start("a@example.com", old)

	fresh := &fakeConn{}
	m.Start("b@example.com", fresh)

	m.Stop(old) // deferred cleanup of the replaced socket

	if !m.IsActive() {
		t.Fatal("stale Stop must not clear the replacing session")
	}
	if got := m.Doctor(); got != "b@example.com" {
		t.Fatalf("Doctor() after stale Stop = %q, want %q",
			got, "b@example.com")
	}
}

// Table-driven test — the idiomatic Go shape for error cases.
func TestErrorPaths(t *testing.T) {
	cases := []struct {
		name    string
		act     func(m *session.Manager) error
		wantErr error
	}{
		{
			name: "hand control while someone already holds it",
			act: func(m *session.Manager) error {
				conn := &fakeConn{}
				m.Start("a@example.com", conn)
				_ = m.HandControl(conn)
				return m.HandControl(&fakeConn{})
			},
			wantErr: session.ErrControlWithTechnician,
		},
		{
			name:    "release control with no active session",
			act:     func(m *session.Manager) error { return m.ReleaseControl() },
			wantErr: session.ErrNoSession,
		},
		{
			name: "web command while technician holds control",
			act: func(m *session.Manager) error {
				conn := &fakeConn{}
				m.Start("a@example.com", conn)
				return m.Authorize(conn) // owner is still nil
			},
			wantErr: session.ErrControlWithTechnician,
		},
		{
			name: "web command from a replaced connection",
			act: func(m *session.Manager) error {
				old := &fakeConn{}
				m.Start("a@example.com", old)

				m.Start("b@example.com", &fakeConn{})

				return m.Authorize(old)
			},
			wantErr: session.ErrControlWithTechnician,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := session.NewManager()

			err := tc.act(m)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestControlHandoff(t *testing.T) {
	m := session.NewManager()
	conn := &fakeConn{}
	m.Start("doctor@example.com", conn)

	// Doctor gets control.
	if err := m.HandControl(conn); err != nil {
		t.Fatalf("HandControl: %v", err)
	}
	if err := m.Authorize(conn); err != nil {
		t.Fatalf("Authorize after HandControl: %v", err)
	}
	if got := m.Owner(); got != "doctor@example.com" {
		t.Fatalf("Owner() after HandControl = %q, want the doctor", got)
	}

	// Technician takes it back.
	m.TakeControl()

	if got := m.Owner(); got != "" {
		t.Fatalf("Owner() after TakeControl = %q, want \"\" (technician)", got)
	}
	if err := m.Authorize(conn); !errors.Is(err, session.ErrControlWithTechnician) {
		t.Fatalf("Authorize after TakeControl = %v, want %v",
			err, session.ErrControlWithTechnician)
	}
	if conn.lastType != "control-lost" {
		t.Errorf("socket message type = %q, want %q",
			conn.lastType, "control-lost")
	}

	// Technician releases it back to the doctor.
	if err := m.ReleaseControl(); err != nil {
		t.Fatalf("ReleaseControl: %v", err)
	}
	if err := m.Authorize(conn); err != nil {
		t.Fatalf("Authorize after ReleaseControl: %v", err)
	}
	if conn.lastType != "control-granted" {
		t.Errorf("socket message type = %q, want %q",
			conn.lastType, "control-granted")
	}
}

func TestDisconnectDoctor(t *testing.T) {
	m := session.NewManager()

	// Spies: fakeConn records what the manager pushed to the
	// socket, a closure records what the UI saw.
	conn := &fakeConn{}
	var guiOwners []string

	m.Start("doctor@example.com", conn)
	_ = m.HandControl(conn)

	// Registered after HandControl, so it only sees the disconnect.
	m.AddGUINotifier(func(owner string) { guiOwners = append(guiOwners, owner) })

	m.DisconnectDoctor("")

	if conn.lastType != "session-ended" {
		t.Errorf("socket message type = %q, want %q",
			conn.lastType, "session-ended")
	}
	if conn.lastMsg == "" {
		t.Error("socket message body should not be empty")
	}
	if !conn.closed {
		t.Error("web socket should have been kicked")
	}
	if m.IsActive() {
		t.Error("session should be inactive after DisconnectDoctor")
	}
	if got := m.Owner(); got != "" {
		t.Errorf("Owner() after DisconnectDoctor = %q, want \"\"", got)
	}
	if len(guiOwners) != 1 || guiOwners[0] != "" {
		t.Errorf("GUI notifiers saw %v, want a single \"\" (technician)", guiOwners)
	}
}

func TestDisconnectDoctorWrongEmailIsNoOp(t *testing.T) {
	m := session.NewManager()

	conn := &fakeConn{}
	m.Start("doctor@example.com", conn)

	m.DisconnectDoctor("someone-else@example.com")

	if !m.IsActive() {
		t.Fatal("disconnect for a different doctor must not touch the session")
	}
	if conn.closed {
		t.Fatal("disconnect for a different doctor must not close the socket")
	}
}

func TestSlideRequestRelay(t *testing.T) {
	m := session.NewManager()

	var requestedBy string
	m.AddSlideRequestNotifier(func(doctor string) { requestedBy = doctor })

	// No session -> the request must not reach the lab UI.
	m.RequestSlide()
	if requestedBy != "" {
		t.Fatalf("RequestSlide without a session relayed %q", requestedBy)
	}

	m.Start("doctor@example.com", &fakeConn{})
	m.RequestSlide()

	if requestedBy != "doctor@example.com" {
		t.Fatalf("slide request relayed from %q, want the connected doctor",
			requestedBy)
	}
}

func TestSlideRevokeRelay(t *testing.T) {
	m := session.NewManager()

	revoked := false
	m.AddSlideRevokeNotifier(func() { revoked = true })

	// No session -> the cancellation must not reach the lab UI.
	m.RevokeSlideRequest()
	if revoked {
		t.Fatal("RevokeSlideRequest without a session reached the lab UI")
	}

	m.Start("doctor@example.com", &fakeConn{})
	m.RevokeSlideRequest()

	if !revoked {
		t.Fatal("slide revocation was not relayed to the lab UI")
	}
}

func TestNotifyWebWithoutSessionDoesNotPanic(t *testing.T) {
	m := session.NewManager()

	// Regression guard for the nil-connection check.
	m.NotifyWeb("anything", "body")
}

func TestNotifyWebReachesConnectedDoctor(t *testing.T) {
	m := session.NewManager()

	conn := &fakeConn{}
	m.Start("doctor@example.com", conn)

	m.NotifyWeb("camera-state", "webcam")

	if conn.lastType != "camera-state" || conn.lastMsg != "webcam" {
		t.Fatalf("socket got (%q, %q), want (%q, %q)",
			conn.lastType, conn.lastMsg, "camera-state", "webcam")
	}
}

// Run with `go test -race` to verify the mutex actually protects
// Start from concurrent doctors connecting at the same moment.
// With the replace-on-Start model the invariant is: every browser
// except the last one is told its session ended and dropped, and
// exactly one session survives.
func TestConcurrentStartLastBrowserWins(t *testing.T) {
	m := session.NewManager()

	const doctors = 8
	conns := make([]*fakeConn, doctors)
	doctorOf := func(n int) string { return fmt.Sprintf("doc%d@example.com", n) }

	var wg sync.WaitGroup
	for i := range conns {
		conns[i] = &fakeConn{}
	}

	for i := 0; i < doctors; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			m.Start(doctorOf(n), conns[n])
		}(i)
	}
	wg.Wait()

	if !m.IsActive() {
		t.Fatal("exactly one doctor should hold the session")
	}

	survivors := 0
	for i, conn := range conns {
		if conn.closed {
			// Every replaced browser was told why it went away
			// before its socket dropped.
			if conn.lastType != "session-ended" {
				t.Errorf("replaced browser %d got %q, want %q",
					i, conn.lastType, "session-ended")
			}
			continue
		}
		survivors++

		if got := m.Doctor(); got != doctorOf(i) {
			t.Fatalf("Doctor() = %q, want the surviving browser's %q",
				got, doctorOf(i))
		}
	}

	if survivors != 1 {
		t.Fatalf("%d browsers survived, want exactly 1", survivors)
	}
}
