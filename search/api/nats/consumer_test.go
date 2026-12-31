package natsapi

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/3dev/search/model"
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
func (m *mockJS) Subscribe(subj string, cb nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error) {
	a := m.Called(subj)
	if a.Get(0) == nil {
		return nil, a.Error(1)
	}
	return a.Get(0).(*nats.Subscription), a.Error(1)
}

type mockHandler struct{ mock.Mock }

func (m *mockHandler) HandlePhotoTagged(ctx context.Context, ev model.PhotoTaggedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockHandler) HandlePhotoDeleted(ctx context.Context, ev model.PhotoDeletedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockHandler) HandlePersonRenamed(ctx context.Context, ev model.PersonRenamedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockHandler) HandlePersonMerged(ctx context.Context, ev model.PersonMergedEvent) error {
	return m.Called(ctx, ev).Error(0)
}
func (m *mockHandler) HandlePersonDeleted(ctx context.Context, ev model.PersonDeletedEvent) error {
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

func TestConsumer(t *testing.T) {
	ctx := context.Background()
	js := new(mockJS)
	js.On("StreamInfo", "PHOTOS").Return(nil, nats.ErrStreamNotFound).Once()
	js.On("AddStream", mock.Anything).Return(&nats.StreamInfo{}, nil).Once()
	require.NoError(t, EnsureStream(js, "PHOTOS"))

	js.On("Subscribe", mock.Anything).Return(&nats.Subscription{}, nil).Times(5)
	mh := new(mockHandler)
	c := NewConsumer(js, mh)
	subs, err := c.Start()
	require.NoError(t, err)
	assert.Len(t, subs, 5)

	// Invalid JSON acks
	for _, fn := range []func(context.Context, AckableMsg){c.HandleTagged, c.HandleDeleted, c.HandlePersonRenamed, c.HandlePersonMerged, c.HandlePersonDeleted} {
		m := &fakeMsg{data: []byte("{bad")}
		fn(ctx, m)
		assert.True(t, m.acked)
	}

	// Success paths
	b1, _ := json.Marshal(model.PhotoTaggedEvent{PhotoID: "p1"})
	mh.On("HandlePhotoTagged", mock.Anything, mock.Anything).Return(nil).Once()
	m1 := &fakeMsg{data: b1, hdr: nats.Header{}}
	c.HandleTagged(ctx, m1)
	assert.True(t, m1.acked)

	b2, _ := json.Marshal(model.PhotoDeletedEvent{PhotoID: "p1"})
	mh.On("HandlePhotoDeleted", mock.Anything, mock.Anything).Return(nil).Once()
	m2 := &fakeMsg{data: b2, hdr: nats.Header{}}
	c.HandleDeleted(ctx, m2)
	assert.True(t, m2.acked)

	b3, _ := json.Marshal(model.PersonRenamedEvent{PersonID: "per1"})
	mh.On("HandlePersonRenamed", mock.Anything, mock.Anything).Return(nil).Once()
	m3 := &fakeMsg{data: b3, hdr: nats.Header{}}
	c.HandlePersonRenamed(ctx, m3)
	assert.True(t, m3.acked)

	b4, _ := json.Marshal(model.PersonMergedEvent{SourcePersonID: "s", TargetPersonID: "t"})
	mh.On("HandlePersonMerged", mock.Anything, mock.Anything).Return(nil).Once()
	m4 := &fakeMsg{data: b4, hdr: nats.Header{}}
	c.HandlePersonMerged(ctx, m4)
	assert.True(t, m4.acked)

	// Failure paths nak
	mh.On("HandlePhotoTagged", mock.Anything, mock.Anything).Return(errors.New("err")).Once()
	e1 := &fakeMsg{data: b1, hdr: nats.Header{}}
	c.HandleTagged(ctx, e1)
	assert.True(t, e1.naked)

	mh.On("HandlePhotoDeleted", mock.Anything, mock.Anything).Return(errors.New("err")).Once()
	e2 := &fakeMsg{data: b2, hdr: nats.Header{}}
	c.HandleDeleted(ctx, e2)
	assert.True(t, e2.naked)

	mh.On("HandlePersonRenamed", mock.Anything, mock.Anything).Return(errors.New("err")).Once()
	e3 := &fakeMsg{data: b3, hdr: nats.Header{}}
	c.HandlePersonRenamed(ctx, e3)
	assert.True(t, e3.naked)

	mh.On("HandlePersonMerged", mock.Anything, mock.Anything).Return(errors.New("err")).Once()
	e4 := &fakeMsg{data: b4, hdr: nats.Header{}}
	c.HandlePersonMerged(ctx, e4)
	assert.True(t, e4.naked)

	b5, _ := json.Marshal(model.PersonDeletedEvent{PersonID: "del"})
	mh.On("HandlePersonDeleted", mock.Anything, mock.Anything).Return(nil).Once()
	m5 := &fakeMsg{data: b5, hdr: nats.Header{}}
	c.HandlePersonDeleted(ctx, m5)
	assert.True(t, m5.acked)

	mh.On("HandlePersonDeleted", mock.Anything, mock.Anything).Return(errors.New("err")).Once()
	e5 := &fakeMsg{data: b5, hdr: nats.Header{}}
	c.HandlePersonDeleted(ctx, e5)
	assert.True(t, e5.naked)
}
