package server

import "github.com/pion/webrtc/v4"

type SignalMessage struct {
	Type      string                   `json:"type"`
	SDP       string                   `json:"sdp,omitempty"`
	Email     string                   `json:"email,omitempty"`
	Code      string                   `json:"code,omitempty"`
	Candidate *webrtc.ICECandidateInit `json:"candidate,omitempty"`

	// Control messages: Command names a microscope action, Value
	// carries e.g. the signed stage step (nil for focus/home).
	// X/Y carry the click position in slide-map pixels for
	// "gotopx-XY", and echo the stage's slide-map position back
	// on every successful control-response so the UI can draw
	// the position marker.
	Command string   `json:"command,omitempty"`
	Value   *float64 `json:"value,omitempty"`
	X       *float64 `json:"x,omitempty"`
	Y       *float64 `json:"y,omitempty"`

	// control-response / slide-image messages.
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`

	// control-state: "technician" or the doctor's email.
	Owner string `json:"owner,omitempty"`

	// slide-image only: the overview as a data URL ready for an
	// <img> tag.
	Image string `json:"image,omitempty"`
}
