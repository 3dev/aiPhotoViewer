package natsapi

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/3dev/face-scan/model"
	"github.com/3dev/face-scan/service"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockJS struct{ mock.Mock }

func (m *mockJS) StreamInfo(stream string, opts ...nats.JSOpt) (*nats.StreamInfo, error) {
	args := m.Called(stream)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*nats.StreamInfo), args.Error(1)
}

func (m *mockJS) AddStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error) {
	args := m.Called(cfg)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*nats.StreamInfo), args.Error(1)
}

func (m *mockJS) PublishMsg(msg *nats.Msg, opts ...nats.PubOpt) (*nats.PubAck, error) {
	args := m.Called(msg)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*nats.PubAck), args.Error(1)
}

func (m *mockJS) Subscribe(subj string, cb nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error) {
	args := m.Called(subj)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*nats.Subscription), args.Error(1)
}

type mockScanner struct{ mock.Mock }

func (m *mockScanner) ScanPhoto(ctx context.Context, ev model.PhotoUploadedEvent) (*model.PhotoScannedEvent, error) {
	args := m.Called(ctx, ev)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.PhotoScannedEvent), args.Error(1)
}

type fakeMsg struct {
	data  []byte
	hdr   nats.Header
	acked bool
	naked bool
}

func (f *fakeMsg) DataBytes() []byte    { return f.data }
func (f *fakeMsg) Headers() nats.Header { return f.hdr }
func (f *fakeMsg) Ack() error           { f.acked = true; return nil }
func (f *fakeMsg) Nak() error           { f.naked = true; return nil }

func TestEnsureStream(t *testing.T) {
	t.Run("already exists", func(t *testing.T) {
		js := new(mockJS)
		js.On("StreamInfo", "PHOTOS").Return(&nats.StreamInfo{}, nil)
		require.NoError(t, EnsureStream(js, "PHOTOS"))
	})
	t.Run("creates when missing", func(t *testing.T) {
		js := new(mockJS)
		js.On("StreamInfo", "PHOTOS").Return(nil, nats.ErrStreamNotFound)
		js.On("AddStream", mock.Anything).Return(&nats.StreamInfo{}, nil)
		require.NoError(t, EnsureStream(js, "PHOTOS"))
	})
	t.Run("returns error on unexpected stream info error", func(t *testing.T) {
		js := new(mockJS)
		js.On("StreamInfo", "PHOTOS").Return(nil, errors.New("conn fail"))
		require.Error(t, EnsureStream(js, "PHOTOS"))
	})
	t.Run("returns error on add failure", func(t *testing.T) {
		js := new(mockJS)
		js.On("StreamInfo", "PHOTOS").Return(nil, nats.ErrStreamNotFound)
		js.On("AddStream", mock.Anything).Return(nil, errors.New("add fail"))
		require.Error(t, EnsureStream(js, "PHOTOS"))
	})
}

func TestConsumer_HandleMessage(t *testing.T) {
	evBytes, _ := json.Marshal(model.PhotoUploadedEvent{PhotoID: "p1", UserID: "u1", StoragePath: "u1/p1.jpg"})

	tests := []struct {
		name      string
		data      []byte
		setup     func(js *mockJS, sc *mockScanner)
		wantAck   bool
		wantNak   bool
	}{
		{
			name:    "invalid json acks poison message",
			data:    []byte("{bad"),
			wantAck: true,
		},
		{
			name: "success publishes and acks",
			data: evBytes,
			setup: func(js *mockJS, sc *mockScanner) {
				sc.On("ScanPhoto", mock.Anything, mock.Anything).Return(&model.PhotoScannedEvent{EventID: "e1", PhotoID: "p1", Status: "ok"}, nil)
				js.On("PublishMsg", mock.Anything).Return(&nats.PubAck{}, nil)
			},
			wantAck: true,
		},
		{
			name: "permanent error publishes failed and acks",
			data: evBytes,
			setup: func(js *mockJS, sc *mockScanner) {
				sc.On("ScanPhoto", mock.Anything, mock.Anything).Return(nil, service.ErrPermanentScan)
				js.On("PublishMsg", mock.Anything).Return(&nats.PubAck{}, nil)
			},
			wantAck: true,
		},
		{
			name: "permanent error publish fail naks",
			data: evBytes,
			setup: func(js *mockJS, sc *mockScanner) {
				sc.On("ScanPhoto", mock.Anything, mock.Anything).Return(nil, service.ErrPermanentScan)
				js.On("PublishMsg", mock.Anything).Return(nil, errors.New("nats down"))
			},
			wantNak: true,
		},
		{
			name: "transient error naks",
			data: evBytes,
			setup: func(js *mockJS, sc *mockScanner) {
				sc.On("ScanPhoto", mock.Anything, mock.Anything).Return(nil, errors.New("timeout"))
			},
			wantNak: true,
		},
		{
			name: "publish scanned failure naks",
			data: evBytes,
			setup: func(js *mockJS, sc *mockScanner) {
				sc.On("ScanPhoto", mock.Anything, mock.Anything).Return(&model.PhotoScannedEvent{EventID: "e1", PhotoID: "p1", Status: "ok"}, nil)
				js.On("PublishMsg", mock.Anything).Return(nil, errors.New("nats err"))
			},
			wantNak: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			js := new(mockJS)
			sc := new(mockScanner)
			if tc.setup != nil {
				tc.setup(js, sc)
			}
			c := NewConsumer(js, sc, NewPublisher(js), "face-scan-uploaded")
			msg := &fakeMsg{data: tc.data, hdr: nats.Header{}}
			c.HandleMessage(context.Background(), msg)
			assert.Equal(t, tc.wantAck, msg.acked)
			assert.Equal(t, tc.wantNak, msg.naked)
		})
	}

	t.Run("start subscribes", func(t *testing.T) {
		js := new(mockJS)
		js.On("Subscribe", SubjectUploaded).Return(&nats.Subscription{}, nil)
		c := NewConsumer(js, new(mockScanner), NewPublisher(js), "face-scan-uploaded")
		sub, err := c.Start()
		require.NoError(t, err)
		assert.NotNil(t, sub)
	})
}
