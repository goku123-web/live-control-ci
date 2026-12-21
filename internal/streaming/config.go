package streaming

import "github.com/pion/webrtc/v4"

func NewWebRTCAPI() (*webrtc.API, error) {

	mediaEngine := &webrtc.MediaEngine{}

	// Register supported codecs, including H.264.
	if err := mediaEngine.RegisterDefaultCodecs(); err != nil {
		return nil, err
	}

	api := webrtc.NewAPI(
		webrtc.WithMediaEngine(mediaEngine),
	)

	return api, nil
}

func PeerConfiguration() webrtc.Configuration {

	return webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{
			{
				URLs: []string{
					"stun:stun.l.google.com:19302",
				},
			},

			// TURN
			{
				URLs: []string{
					"turn:global.relay.metered.ca:80",
					"turn:global.relay.metered.ca:80?transport=tcp",
				},

				Username: "0deb3a587e19ca6bf987a360",

				Credential: "BIQuflduPfUz8LNC",
			},
		},
	}
}

func NewVideoTrack() (*webrtc.TrackLocalStaticSample, error) {

	track, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{
			MimeType:    webrtc.MimeTypeH264,
			ClockRate:   90000,
			SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		},
		"video",
		"microscope",
	)

	if err != nil {
		return nil, err
	}

	return track, nil
}
