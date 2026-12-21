package streaming

import (
	"strings"
	"testing"
)

func TestNewWebRTCAPI(t *testing.T) {
	api, err := NewWebRTCAPI()
	if err != nil {
		t.Fatalf("NewWebRTCAPI: %v", err)
	}
	if api == nil {
		t.Fatal("api = nil, want an initialized API")
	}
}

func TestPeerConfigurationHasSTUNServer(t *testing.T) {
	cfg := PeerConfiguration()

	if len(cfg.ICEServers) == 0 {
		t.Fatal("no ICE servers configured")
	}
	if len(cfg.ICEServers[0].URLs) == 0 {
		t.Fatal("first ICE server has no URLs")
	}
	if !strings.HasPrefix(cfg.ICEServers[0].URLs[0], "stun:") {
		t.Errorf("first ICE URL = %q, want a stun: server", cfg.ICEServers[0].URLs[0])
	}
}

func TestNewVideoTrack(t *testing.T) {
	track, err := NewVideoTrack()
	if err != nil {
		t.Fatalf("NewVideoTrack: %v", err)
	}
	if track == nil {
		t.Fatal("track = nil")
	}
	if track.ID() != "video" {
		t.Errorf("track ID = %q, want video", track.ID())
	}
	if track.StreamID() != "microscope" {
		t.Errorf("track stream ID = %q, want microscope", track.StreamID())
	}
}

func TestNewPeer(t *testing.T) {
	api, err := NewWebRTCAPI()
	if err != nil {
		t.Fatalf("NewWebRTCAPI: %v", err)
	}

	peer, err := NewPeer(api)
	if err != nil {
		t.Fatalf("NewPeer: %v", err)
	}
	if peer.PC == nil {
		t.Error("peer connection = nil")
	}
	if peer.Track == nil {
		t.Error("peer track = nil")
	}

	peer.Close()

	// A second Close must be safe.
	peer.Close()
}

func TestPeerCloseNilSafety(t *testing.T) {
	var peer *Peer

	peer.Close() // nil receiver must not panic

	peer = &Peer{}
	peer.Close() // nil connection must not panic
}
