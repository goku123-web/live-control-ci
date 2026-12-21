package streaming

import (
	"github.com/pion/webrtc/v4"
)

type Peer struct {
	PC    *webrtc.PeerConnection
	Track *webrtc.TrackLocalStaticSample
}

func NewPeer(api *webrtc.API) (*Peer, error) {

	pc, err := api.NewPeerConnection(PeerConfiguration())

	if err != nil {
		return nil, err
	}

	track, err := NewVideoTrack()

	if err != nil {
		pc.Close()
		return nil, err
	}

	_, err = pc.AddTrack(track)

	if err != nil {
		pc.Close()
		return nil, err
	}

	peer := &Peer{
		PC:    pc,
		Track: track,
	}

	return peer, nil
}

func (p *Peer) Close() {

	if p == nil || p.PC == nil {
		return
	}

	_ = p.PC.Close()
}
