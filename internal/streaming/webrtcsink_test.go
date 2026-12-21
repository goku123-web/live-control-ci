package streaming

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

type fakeEncodedSource struct {
	run func(ctx context.Context, emit func([]byte) error) error
}

func (s fakeEncodedSource) Run(ctx context.Context, emit func([]byte) error) error {
	return s.run(ctx, emit)
}

type fakeTrack struct {
	writeErr error
	samples  []media.Sample
}

func (tr *fakeTrack) WriteSample(s media.Sample) error {
	if tr.writeErr != nil {
		return tr.writeErr
	}
	tr.samples = append(tr.samples, s)
	return nil
}

func TestBroadcasterForwardsSamples(t *testing.T) {
	source := fakeEncodedSource{
		run: func(ctx context.Context, emit func([]byte) error) error {
			for _, payload := range []string{"one", "two", "three"} {
				if err := emit([]byte(payload)); err != nil {
					return err
				}
			}
			return nil
		},
	}

	track := &fakeTrack{}
	b := NewBroadcaster(source, 10)

	if err := b.Start(context.Background(), track); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if len(track.samples) != 3 {
		t.Fatalf("samples written = %d, want 3", len(track.samples))
	}

	wantDuration := time.Second / 10
	for i, s := range track.samples {
		if string(s.Data) != []string{"one", "two", "three"}[i] {
			t.Errorf("sample %d data = %q", i, s.Data)
		}
		if s.Duration != wantDuration {
			t.Errorf("sample %d duration = %v, want %v", i, s.Duration, wantDuration)
		}
	}
}

func TestBroadcasterPropagatesWriteError(t *testing.T) {
	source := fakeEncodedSource{
		run: func(ctx context.Context, emit func([]byte) error) error {
			return emit([]byte("one"))
		},
	}

	track := &fakeTrack{writeErr: errors.New("track closed")}
	b := NewBroadcaster(source, 10)

	if err := b.Start(context.Background(), track); err == nil {
		t.Fatal("Start with failing track: want error, got nil")
	}
}

func TestBroadcasterPropagatesSourceError(t *testing.T) {
	source := fakeEncodedSource{
		run: func(context.Context, func([]byte) error) error {
			return errors.New("encoder exploded")
		},
	}

	b := NewBroadcaster(source, 10)

	if err := b.Start(context.Background(), &fakeTrack{}); err == nil {
		t.Fatal("Start with failing source: want error, got nil")
	}
}
