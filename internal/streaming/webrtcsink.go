package streaming

import (
	"context"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

// EncodedSource supplies complete H.264 access units.
// It is implemented by your Basler + FFmpeg pipeline.
type EncodedSource interface {
	Run(ctx context.Context, emit func([]byte) error) error
}

type Broadcaster struct {
	Source EncodedSource
	FPS    int
}

func NewBroadcaster(source EncodedSource, fps int) *Broadcaster {
	return &Broadcaster{
		Source: source,
		FPS:    fps,
	}
}

func (b *Broadcaster) Start(ctx context.Context,
	track interface {
		WriteSample(media.Sample) error
	},
) error {

	duration := time.Second / time.Duration(b.FPS)

	return b.Source.Run(ctx, func(h264Data []byte) error {

		return track.WriteSample(media.Sample{
			Data:     h264Data,
			Duration: duration,
		})
	})
}
