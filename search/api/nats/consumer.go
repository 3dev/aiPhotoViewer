package natsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/3dev/search/model"
	"github.com/nats-io/nats.go"
)

const (
	SubjectTagged        = "photos.tagged"
	SubjectDeleted       = "photos.deleted"
	SubjectPersonRenamed = "photos.person.renamed"
	SubjectPersonMerged  = "photos.person.merged"
	SubjectPersonDeleted = "photos.person.deleted"
)

// JetStreamClient abstracts the subset of nats.JetStreamContext used by search service.
type JetStreamClient interface {
	StreamInfo(stream string, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	AddStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	Subscribe(subj string, cb nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error)
}

// EventHandler defines the service contract called by JetStream subscribers.
type EventHandler interface {
	HandlePhotoTagged(ctx context.Context, ev model.PhotoTaggedEvent) error
	HandlePhotoDeleted(ctx context.Context, ev model.PhotoDeletedEvent) error
	HandlePersonRenamed(ctx context.Context, ev model.PersonRenamedEvent) error
	HandlePersonMerged(ctx context.Context, ev model.PersonMergedEvent) error
	HandlePersonDeleted(ctx context.Context, ev model.PersonDeletedEvent) error
}

// EnsureStream idempotently creates the PHOTOS JetStream stream.
func EnsureStream(js JetStreamClient, streamName string) error {
	if _, err := js.StreamInfo(streamName); err == nil {
		return nil
	} else if !errors.Is(err, nats.ErrStreamNotFound) {
		return fmt.Errorf("check stream %s failed: %w", streamName, err)
	}
	_, err := js.AddStream(&nats.StreamConfig{
		Name:     streamName,
		Subjects: []string{"photos.>"},
		Storage:  nats.FileStorage,
		MaxAge:   7 * 24 * time.Hour,
	})
	if err != nil {
		return fmt.Errorf("create stream %s failed: %w", streamName, err)
	}
	return nil
}

// AckableMsg abstracts nats.Msg for testing.
type AckableMsg interface {
	DataBytes() []byte
	Headers() nats.Header
	Ack() error
	Nak() error
}

type natsMsgAdapter struct{ msg *nats.Msg }

func (a natsMsgAdapter) DataBytes() []byte    { return a.msg.Data }
func (a natsMsgAdapter) Headers() nats.Header { return a.msg.Header }
func (a natsMsgAdapter) Ack() error           { return a.msg.Ack() }
func (a natsMsgAdapter) Nak() error           { return a.msg.Nak() }

// Consumer manages the 4 durable JetStream subscriptions feeding the search index.
type Consumer struct {
	js      JetStreamClient
	handler EventHandler
}

// NewConsumer creates a new Consumer.
func NewConsumer(js JetStreamClient, handler EventHandler) *Consumer {
	return &Consumer{js: js, handler: handler}
}

// Start creates all durable JetStream subscriptions.
func (c *Consumer) Start() ([]*nats.Subscription, error) {
	specs := []struct {
		subject string
		durable string
		fn      func(ctx context.Context, msg AckableMsg)
	}{
		{SubjectTagged, "search-tagged", c.HandleTagged},
		{SubjectDeleted, "search-deleted", c.HandleDeleted},
		{SubjectPersonRenamed, "search-person-renamed", c.HandlePersonRenamed},
		{SubjectPersonMerged, "search-person-merged", c.HandlePersonMerged},
		{SubjectPersonDeleted, "search-person-deleted", c.HandlePersonDeleted},
	}
	subs := make([]*nats.Subscription, 0, len(specs))
	for _, spec := range specs {
		fn := spec.fn
		sub, err := c.js.Subscribe(
			spec.subject,
			func(msg *nats.Msg) { fn(context.Background(), natsMsgAdapter{msg: msg}) },
			nats.Durable(spec.durable),
			nats.ManualAck(),
			nats.MaxDeliver(5),
			nats.AckWait(30*time.Second),
		)
		if err != nil {
			return nil, fmt.Errorf("subscribe %s failed: %w", spec.subject, err)
		}
		subs = append(subs, sub)
	}
	return subs, nil
}

func (c *Consumer) HandleTagged(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx
	var ev model.PhotoTaggedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.tagged payload", "error", err)
		_ = msg.Ack()
		return
	}
	if err := c.handler.HandlePhotoTagged(ctx, ev); err != nil {
		slog.WarnContext(ctx, "handle tagged failed", "error", err)
		_ = msg.Nak()
		return
	}
	_ = msg.Ack()
}

func (c *Consumer) HandleDeleted(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx
	var ev model.PhotoDeletedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.deleted payload", "error", err)
		_ = msg.Ack()
		return
	}
	if err := c.handler.HandlePhotoDeleted(ctx, ev); err != nil {
		slog.WarnContext(ctx, "handle deleted failed", "error", err)
		_ = msg.Nak()
		return
	}
	_ = msg.Ack()
}

func (c *Consumer) HandlePersonRenamed(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx
	var ev model.PersonRenamedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.person.renamed payload", "error", err)
		_ = msg.Ack()
		return
	}
	if err := c.handler.HandlePersonRenamed(ctx, ev); err != nil {
		slog.WarnContext(ctx, "handle person renamed failed", "error", err)
		_ = msg.Nak()
		return
	}
	_ = msg.Ack()
}

func (c *Consumer) HandlePersonMerged(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx
	var ev model.PersonMergedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.person.merged payload", "error", err)
		_ = msg.Ack()
		return
	}
	if err := c.handler.HandlePersonMerged(ctx, ev); err != nil {
		slog.WarnContext(ctx, "handle person merged failed", "error", err)
		_ = msg.Nak()
		return
	}
	_ = msg.Ack()
}

func (c *Consumer) HandlePersonDeleted(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx
	var ev model.PersonDeletedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.person.deleted payload", "error", err)
		_ = msg.Ack()
		return
	}
	if err := c.handler.HandlePersonDeleted(ctx, ev); err != nil {
		slog.WarnContext(ctx, "handle person deleted failed", "error", err)
		_ = msg.Nak()
		return
	}
	_ = msg.Ack()
}
