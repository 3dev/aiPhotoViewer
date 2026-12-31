package natsapi

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/3dev/photo/model"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockJS struct{ mock.Mock }

func (m *mockJS) StreamInfo(s string, opts ...nats.JSOpt) (*nats.StreamInfo, error) {
	a := m.Called(s)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*nats.StreamInfo), a.Error(1)
}
func (m *mockJS) AddStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error) {
	a := m.Called(cfg)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*nats.StreamInfo), a.Error(1)
}
func (m *mockJS) PublishMsg(msg *nats.Msg, opts ...nats.PubOpt) (*nats.PubAck, error) {
	a := m.Called(msg)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*nats.PubAck), a.Error(1)
}
func (m *mockJS) Subscribe(subj string, cb nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error) {
	a := m.Called(subj)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*nats.Subscription), a.Error(1)
}

type mockScanHandler struct{ mock.Mock }

func (m *mockScanHandler) HandleScanned(ctx context.Context, ev model.PhotoScannedEvent) error {
	return m.Called(ctx, ev).Error(0)
}

type fakeMsg struct {
	data         []byte
	hdr          nats.Header
	acked, naked bool
}

func (f *fakeMsg) DataBytes() []byte    { return f.data }
func (f *fakeMsg) Headers() nats.Header { return f.hdr }
func (f *fakeMsg) Ack() error           { f.acked = true; return nil }
func (f *fakeMsg) Nak() error           { f.naked = true; return nil }

func TestPubSub(t *testing.T) {
	ctx := context.Background()
	js := new(mockJS)
	js.On("StreamInfo", "PHOTOS").Return(nil, nats.ErrStreamNotFound).Once()
	js.On("AddStream", mock.Anything).Return(&nats.StreamInfo{}, nil).Once()
	require.NoError(t, EnsureStream(js, "PHOTOS"))

	js.On("PublishMsg", mock.Anything).Return(&nats.PubAck{}, nil).Times(6)
	pub := NewPublisher(js)
	require.NoError(t, pub.PublishUploaded(ctx, &model.PhotoUploadedEvent{EventID: "1"}))
	require.NoError(t, pub.PublishTagged(ctx, &model.PhotoTaggedEvent{EventID: "2"}))
	require.NoError(t, pub.PublishDeleted(ctx, &model.PhotoDeletedEvent{EventID: "3"}))
	require.NoError(t, pub.PublishPersonRenamed(ctx, &model.PersonRenamedEvent{EventID: "4"}))
	require.NoError(t, pub.PublishPersonMerged(ctx, &model.PersonMergedEvent{EventID: "5"}))
	require.NoError(t, pub.PublishPersonDeleted(ctx, &model.PersonDeletedEvent{EventID: "6"}))

	sh := new(mockScanHandler)
	c := NewConsumer(js, sh, "photo-scanned")

	bad := &fakeMsg{data: []byte("{bad"), hdr: nats.Header{}}
	c.HandleMessage(ctx, bad)
	assert.True(t, bad.acked)

	payload, _ := json.Marshal(model.PhotoScannedEvent{PhotoID: "p1", Status: "ok"})
	sh.On("HandleScanned", mock.Anything, mock.Anything).Return(nil).Once()
	okMsg := &fakeMsg{data: payload, hdr: nats.Header{}}
	c.HandleMessage(ctx, okMsg)
	assert.True(t, okMsg.acked)

	sh.On("HandleScanned", mock.Anything, mock.Anything).Return(errors.New("db fail")).Once()
	nakMsg := &fakeMsg{data: payload, hdr: nats.Header{}}
	c.HandleMessage(ctx, nakMsg)
	assert.True(t, nakMsg.naked)

	js.On("Subscribe", SubjectScanned).Return(&nats.Subscription{}, nil).Once()
	sub, err := c.Start()
	require.NoError(t, err)
	assert.NotNil(t, sub)

	// Error paths for stream & publish & subscribe
	jsErr := new(mockJS)
	jsErr.On("StreamInfo", "PHOTOS").Return(nil, errors.New("conn")).Once()
	require.Error(t, EnsureStream(jsErr, "PHOTOS"))

	jsErr.On("StreamInfo", "PHOTOS").Return(nil, nats.ErrStreamNotFound).Once()
	jsErr.On("AddStream", mock.Anything).Return(nil, errors.New("add fail")).Once()
	require.Error(t, EnsureStream(jsErr, "PHOTOS"))

	jsErr.On("StreamInfo", "PHOTOS").Return(&nats.StreamInfo{}, nil).Once()
	require.NoError(t, EnsureStream(jsErr, "PHOTOS"))

	jsErr.On("PublishMsg", mock.Anything).Return(nil, errors.New("pub fail")).Once()
	require.Error(t, NewPublisher(jsErr).PublishUploaded(ctx, &model.PhotoUploadedEvent{EventID: "x"}))

	jsErr.On("Subscribe", SubjectScanned).Return(nil, errors.New("sub fail")).Once()
	_, err = NewConsumer(jsErr, sh, "photo-scanned").Start()
	require.Error(t, err)
}
