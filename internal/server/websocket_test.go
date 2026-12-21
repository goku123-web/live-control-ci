package server

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	dbstore "github.com/live-control/internal/db_store"
	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/session"
	"github.com/live-control/internal/streaming"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()

	setupTestDB(t)

	if err := dbstore.AddRemoteUser("doctor@example.com", "1234"); err != nil {
		t.Fatal(err)
	}

	api, err := streaming.NewWebRTCAPI()
	if err != nil {
		t.Fatal(err)
	}

	return &Server{
		API:        api,
		Sessions:   session.NewManager(),
		Microscope: &microscope.Controller{},
	}
}

func dialWS(t *testing.T, ts *httptest.Server) *websocket.Conn {
	t.Helper()

	url := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func readMsg(t *testing.T, conn *websocket.Conn) SignalMessage {
	t.Helper()

	var msg SignalMessage

	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read: %v", err)
	}
	return msg
}

func writeMsg(t *testing.T, conn *websocket.Conn, msg SignalMessage) {
	t.Helper()

	if err := conn.WriteJSON(msg); err != nil {
		t.Fatal(err)
	}
}

func TestWebSocketWrongCredentials(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.RegisterRoutes())
	defer ts.Close()

	conn := dialWS(t, ts)
	defer conn.Close()

	writeMsg(t, conn, SignalMessage{
		Type: "auth", Email: "doctor@example.com", Code: "wrong",
	})

	if msg := readMsg(t, conn); msg.Type != "unauthorized" {
		t.Errorf("type = %q, want unauthorized", msg.Type)
	}
	if s.Sessions.IsActive() {
		t.Error("no session should start on bad credentials")
	}
}

func TestWebSocketAuthFlow(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.RegisterRoutes())
	defer ts.Close()

	conn := dialWS(t, ts)
	defer conn.Close()

	writeMsg(t, conn, SignalMessage{
		Type: "auth", Email: "doctor@example.com", Code: "1234",
	})

	if msg := readMsg(t, conn); msg.Type != "auth-ok" {
		t.Fatalf("first message = %q, want auth-ok", msg.Type)
	}
	if msg := readMsg(t, conn); msg.Type != "control-granted" {
		t.Fatalf("second message = %q, want control-granted", msg.Type)
	}
	if !s.Sessions.IsActive() {
		t.Fatal("session should be active after auth")
	}

	// No serial link in tests -> the command must fail gracefully.
	writeMsg(t, conn, SignalMessage{Type: "control", Command: "position"})

	msg := readMsg(t, conn)
	if msg.Type != "control-response" || msg.OK {
		t.Fatalf("got %+v, want failed control-response", msg)
	}

	// Dropping the socket must release the session.
	conn.Close()

	deadline := time.Now().Add(3 * time.Second)
	for s.Sessions.IsActive() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if s.Sessions.IsActive() {
		t.Error("session should stop when the socket closes")
	}
}

func TestWebSocketSecondDoctorRejected(t *testing.T) {
	s := newTestServer(t)
	ts := httptest.NewServer(s.RegisterRoutes())
	defer ts.Close()

	first := dialWS(t, ts)
	defer first.Close()

	writeMsg(t, first, SignalMessage{
		Type: "auth", Email: "doctor@example.com", Code: "1234",
	})
	readMsg(t, first) // auth-ok
	readMsg(t, first) // control-granted

	second := dialWS(t, ts)
	defer second.Close()

	writeMsg(t, second, SignalMessage{
		Type: "auth", Email: "doctor@example.com", Code: "1234",
	})

	readMsg(t, second) // auth-ok

	if msg := readMsg(t, second); msg.Type != "error" {
		t.Errorf("type = %q, want error", msg.Type)
	}
	if s.Sessions.Doctor() != "doctor@example.com" {
		t.Errorf("doctor = %q, first doctor should keep the session", s.Sessions.Doctor())
	}
}
