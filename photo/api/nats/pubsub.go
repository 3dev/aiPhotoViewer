package natsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/3dev/photo/model"
	"github.com/nats-io/nats.go"
)

const (
	SubjectUploaded      = "photos.uploaded"
	SubjectScanned       = "photos.scanned"
	SubjectTagged        = "photos.tagged"
	SubjectDeleted       = "photos.deleted"
	SubjectPersonRenamed = "photos.person.renamed"
	SubjectPersonMerged  = "photos.person.merged"
	SubjectPersonDeleted = "photos.person.deleted"
)

// JetStreamClient abstracts the subset of nats.JetStreamContext used by photo service.
type JetStreamClient interface {
	StreamInfo(stream string, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	AddStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	PublishMsg(m *nats.Msg, opts ...nats.PubOpt) (*nats.PubAck, error)
	Subscribe(subj string, cb nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error)
}

// ScanHandler defines the service contract called when photos.scanned arrives.
type ScanHandler interface {
	HandleScanned(ctx context.Context, ev model.PhotoScannedEvent) error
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

// Publisher publishes photo lifecycle events to NATS JetStream.
type Publisher struct {
	js JetStreamClient
}

// NewPublisher creates a new Publisher.
func NewPublisher(js JetStreamClient) *Publisher {
	return &Publisher{js: js}
}

func (p *Publisher) publish(ctx context.Context, subject, eventID string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s failed: %w", subject, err)
	}
	msg := &nats.Msg{
		Subject: subject,
		Data:    data,
		Header:  nats.Header{},
	}
	msg.Header.Set("event-id", eventID)
	msg.Header.Set("event-type", subject)

	if _, err := p.js.PublishMsg(msg); err != nil {
		return fmt.Errorf("publish %s failed: %w", subject, err)
	}
	return nil
}

func (p *Publisher) PublishUploaded(ctx context.Context, ev *model.PhotoUploadedEvent) error {
	return p.publish(ctx, SubjectUploaded, ev.EventID, ev)
}
func (p *Publisher) PublishTagged(ctx context.Context, ev *model.PhotoTaggedEvent) error {
	return p.publish(ctx, SubjectTagged, ev.EventID, ev)
}
func (p *Publisher) PublishDeleted(ctx context.Context, ev *model.PhotoDeletedEvent) error {
	return p.publish(ctx, SubjectDeleted, ev.EventID, ev)
}
func (p *Publisher) PublishPersonRenamed(ctx context.Context, ev *model.PersonRenamedEvent) error {
	return p.publish(ctx, SubjectPersonRenamed, ev.EventID, ev)
}
func (p *Publisher) PublishPersonMerged(ctx context.Context, ev *model.PersonMergedEvent) error {
	return p.publish(ctx, SubjectPersonMerged, ev.EventID, ev)
}
func (p *Publisher) PublishPersonDeleted(ctx context.Context, ev *model.PersonDeletedEvent) error {
	return p.publish(ctx, SubjectPersonDeleted, ev.EventID, ev)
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

// Consumer consumes photos.scanned events from NATS JetStream.
type Consumer struct {
	js           JetStreamClient
	handler      ScanHandler
	consumerName string
}

// NewConsumer creates a new Consumer.
func NewConsumer(js JetStreamClient, handler ScanHandler, consumerName string) *Consumer {
	return &Consumer{js: js, handler: handler, consumerName: consumerName}
}

// Start registers the durable JetStream subscription.
func (c *Consumer) Start() (*nats.Subscription, error) {
	sub, err := c.js.Subscribe(
		SubjectScanned,
		func(msg *nats.Msg) {
			c.HandleMessage(context.Background(), natsMsgAdapter{msg: msg})
		},
		nats.Durable(c.consumerName),
		nats.ManualAck(),
		nats.MaxDeliver(5),
		nats.AckWait(30*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("subscribe %s failed: %w", SubjectScanned, err)
	}
	return sub, nil
}

// HandleMessage decodes photos.scanned, invokes ScanHandler, and acks/naks.
func (c *Consumer) HandleMessage(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx
	var ev model.PhotoScannedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.scanned payload", "error", err)
		_ = msg.Ack()
		return
	}
	if err := c.handler.HandleScanned(ctx, ev); err != nil {
		slog.WarnContext(ctx, "handle scanned failed, naking", "photo_id", ev.PhotoID, "error", err)
		_ = msg.Nak()
		return
	}
	_ = msg.Ack()
}
