package server

import (
	"context"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"

	"github.com/live-control/internal/camera/basler"
	"github.com/live-control/internal/microscope"
	"github.com/live-control/internal/session"
	"github.com/live-control/internal/streaming"
)

type Server struct {
	API         *webrtc.API
	Sessions    *session.Manager
	Broadcaster *streaming.Broadcaster

	// Microscope handles web control commands; Camera supplies
	// frames for the autofocus sweeps. Switcher swaps the streamed
	// camera between the Basler and the USB webcam.
	Microscope *microscope.Controller
	Camera     *basler.Camera
	Switcher   *streaming.Switcher
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// Replace with an explicit trusted-origin allowlist
		// before deploying outside localhost.
		return true
	},
}

// sessionConn adapts the handler's socket to session.WebConn;
// Notify goes through the same guarded writer as signaling.
type sessionConn struct {
	send func(SignalMessage) error
	ws   *websocket.Conn
}

func (c *sessionConn) Notify(messageType, message string) {

	_ = c.send(SignalMessage{
		Type:    messageType,
		Message: message,
	})
}

func (c *sessionConn) Close() {
	_ = c.ws.Close()
}

func (s *Server) WebSocketHandler(w http.ResponseWriter, r *http.Request) {

	conn, err := upgrader.Upgrade(w, r, nil)

	if err != nil {
		log.Println("WebSocket upgrade:", err)
		return
	}

	defer conn.Close()

	var writeMu sync.Mutex

	send := func(msg SignalMessage) error {

		writeMu.Lock()
		defer writeMu.Unlock()

		return conn.WriteJSON(msg)
	}

	// -----------------------------------------
	// 1. Read auth message
	// -----------------------------------------
	// The first message must be the auth message and the email
	// and code must match auth.json; anything else is refused
	// and the socket is closed before any signaling happens.

	var auth SignalMessage

	if err := conn.ReadJSON(&auth); err != nil {
		return
	}

	if auth.Type != "auth" || validateAuth(auth.Email, auth.Code) != nil {

		_ = send(SignalMessage{
			Type:    "unauthorized",
			Message: "invalid username or access code",
		})

		return
	}

	// Tell the browser it may proceed; the login page is only
	// left once this confirmation arrives.
	if err := send(SignalMessage{
		Type: "auth-ok",
	}); err != nil {
		return
	}

	// A browser already connected is replaced: it is told its
	// session ended, its socket is dropped, and this one takes over.
	sc := &sessionConn{send: send, ws: conn}

	s.Sessions.Start(auth.Email, sc)

	defer s.Sessions.Stop(sc)

	// Doctor gets control at login unless the technician holds it —
	// then the browser stays video-only.
	if err := s.Sessions.HandControl(sc); err != nil {
		_ = send(SignalMessage{
			Type:    "control-state",
			Message: err.Error(),
			Owner:   "technician",
		})
	} else {
		_ = send(SignalMessage{
			Type: "control-granted",
		})
	}

	// Tell the browser which camera the stream starts on.
	if s.Switcher != nil {
		_ = send(SignalMessage{
			Type:    "camera-state",
			Message: s.Switcher.ActiveName(),
		})
	}

	// -----------------------------------------
	// 2. Create PeerConnection
	// -----------------------------------------

	peer, err := streaming.NewPeer(s.API)

	if err != nil {
		log.Println("Peer creation:", err)
		return
	}

	defer peer.Close()

	// -----------------------------------------
	// 3. Send ICE candidates to browser
	// -----------------------------------------

	peer.PC.OnICECandidate(func(candidate *webrtc.ICECandidate) {

		if candidate == nil {
			return
		}

		init := candidate.ToJSON()

		if err := send(SignalMessage{
			Type:      "candidate",
			Candidate: &init,
		}); err != nil {
			log.Println("ICE send:", err)
		}
	})

	// -----------------------------------------
	// 4. Connection state
	// -----------------------------------------

	peer.PC.OnConnectionStateChange(
		func(state webrtc.PeerConnectionState) {

			log.Println("WebRTC state:", state)

			if state == webrtc.PeerConnectionStateConnected {

				_ = send(SignalMessage{
					Type: "connected",
				})
			}
		},
	)

	// -----------------------------------------
	// 5. Read signaling messages
	// -----------------------------------------

	var videoStarted sync.Once
	var streamCancel context.CancelFunc

	// One microscope command in flight per session. Serial moves
	// take seconds; an overlapping command gets an immediate busy
	// response instead of queueing up a blind move.
	var controlMu sync.Mutex

	defer func() {
		if streamCancel != nil {
			streamCancel()
		}
	}()

	for {

		var msg SignalMessage

		if err := conn.ReadJSON(&msg); err != nil {
			break
		}

		switch msg.Type {

		case "offer":

			offer := webrtc.SessionDescription{
				Type: webrtc.SDPTypeOffer,
				SDP:  msg.SDP,
			}

			if err := peer.PC.SetRemoteDescription(offer); err != nil {
				log.Println("SetRemoteDescription:", err)
				return
			}

			answer, err := peer.PC.CreateAnswer(nil)

			if err != nil {
				log.Println("CreateAnswer:", err)
				return
			}

			if err := peer.PC.SetLocalDescription(answer); err != nil {
				log.Println("SetLocalDescription:", err)
				return
			}

			if err := send(SignalMessage{
				Type: "answer",
				SDP:  answer.SDP,
			}); err != nil {
				return
			}

			// Start the video source only once.
			videoStarted.Do(func() {

				ctx, cancel := context.WithCancel(
					context.Background(),
				)

				streamCancel = cancel

				go func() {

					if err := s.Broadcaster.Start(
						ctx,
						peer.Track,
					); err != nil && ctx.Err() == nil {

						log.Println("Video streaming:", err)
					}
				}()
			})

		case "candidate":

			if msg.Candidate != nil {

				if err := peer.PC.AddICECandidate(
					*msg.Candidate,
				); err != nil {

					log.Println("AddICECandidate:", err)
				}
			}

		case "control":

			if err := s.Sessions.Authorize(sc); err != nil {
				_ = send(SignalMessage{
					Type:    "control-response",
					Command: msg.Command,
					OK:      false,
					Message: err.Error(),
				})

				break
			}

			// The command itself runs in a goroutine — a stage
			// move can block for seconds and must not stall
			// ICE or signaling.
			if !controlMu.TryLock() {

				_ = send(SignalMessage{
					Type:    "control-response",
					Command: msg.Command,
					Message: "another command is still running",
				})

				break
			}

			go func(command string, value, x, y *float64) {

				defer controlMu.Unlock()

				message, err := s.RunControlCommand(
					command, value, x, y,
				)

				response := SignalMessage{
					Type:    "control-response",
					Command: command,
					OK:      err == nil,
					Message: message,
				}

				if err != nil {
					response.Message = err.Error()
				} else if px, py, ok := s.Microscope.PixelPosition(); ok {

					response.X = &px
					response.Y = &py
				}

				if err := send(response); err != nil {
					log.Println("control-response send:", err)
				}

				// Camera may have changed — tell the browser what is live now.
				if err == nil && s.Switcher != nil &&
					(command == "switch-camera" || command == "capture-overview") {
					s.Sessions.NotifyWeb("camera-state", s.Switcher.ActiveName())
				}

			}(msg.Command, msg.Value, msg.X, msg.Y)

		case "slide-request":

			// The doctor asked for the slide from the web UI —
			// surface it to the lab side (Fyne modal). No
			// response is sent; the browser already shows its
			// waiting state.
			s.Sessions.RequestSlide()

		case "slide-revoke":

			// The doctor withdrew the request — the lab-side
			// modal (if still open) is closed.
			s.Sessions.RevokeSlideRequest()

		case "getImage":

			go func() {

				response := SignalMessage{
					Type: "slide-image",
				}

				image, err := s.SlideImage()

				if err != nil {

					response.OK = false
					response.Message = err.Error()

				} else {

					response.OK = true
					response.Image = image
				}

				if err := send(response); err != nil {
					log.Println("slide-image send:", err)
				}

			}()
		}
	}
}
