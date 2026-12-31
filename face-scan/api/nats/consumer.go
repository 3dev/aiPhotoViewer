package natsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/3dev/face-scan/model"
	"github.com/3dev/face-scan/service"
	"github.com/nats-io/nats.go"
)

const (
	SubjectUploaded = "photos.uploaded"
	SubjectScanned  = "photos.scanned"
)

// Scanner defines the service contract consumed by the NATS handler.
type Scanner interface {
	ScanPhoto(ctx context.Context, ev model.PhotoUploadedEvent) (*model.PhotoScannedEvent, error)
}

// JetStreamClient abstracts the subset of nats.JetStreamContext used by this service.
type JetStreamClient interface {
	StreamInfo(stream string, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	AddStream(cfg *nats.StreamConfig, opts ...nats.JSOpt) (*nats.StreamInfo, error)
	PublishMsg(m *nats.Msg, opts ...nats.PubOpt) (*nats.PubAck, error)
	Subscribe(subj string, cb nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error)
}

// Publisher publishes NATS JetStream events.
type Publisher struct {
	js JetStreamClient
}

// NewPublisher creates a new JetStream Publisher.
func NewPublisher(js JetStreamClient) *Publisher {
	return &Publisher{js: js}
}

// EnsureStream idempotently ensures the PHOTOS stream exists.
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

// PublishScanned publishes a PhotoScannedEvent.
func (p *Publisher) PublishScanned(ctx context.Context, ev *model.PhotoScannedEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("marshal scanned event failed: %w", err)
	}
	msg := &nats.Msg{
		Subject: SubjectScanned,
		Data:    data,
		Header:  nats.Header{},
	}
	msg.Header.Set("event-id", ev.EventID)
	msg.Header.Set("event-type", SubjectScanned)

	if _, err := p.js.PublishMsg(msg); err != nil {
		return fmt.Errorf("publish scanned event failed: %w", err)
	}
	return nil
}

// AckableMsg abstracts nats.Msg ack/nak methods for unit testing.
type AckableMsg interface {
	DataBytes() []byte
	Headers() nats.Header
	Ack() error
	Nak() error
}

type natsMsgAdapter struct{ msg *nats.Msg }

func (a natsMsgAdapter) DataBytes() []byte   { return a.msg.Data }
func (a natsMsgAdapter) Headers() nats.Header { return a.msg.Header }
func (a natsMsgAdapter) Ack() error          { return a.msg.Ack() }
func (a natsMsgAdapter) Nak() error          { return a.msg.Nak() }

// Consumer processes photos.uploaded messages and delegates to Scanner.
type Consumer struct {
	js           JetStreamClient
	scanner      Scanner
	publisher    *Publisher
	consumerName string
}

// NewConsumer constructs a Consumer.
func NewConsumer(js JetStreamClient, scanner Scanner, publisher *Publisher, consumerName string) *Consumer {
	return &Consumer{
		js:           js,
		scanner:      scanner,
		publisher:    publisher,
		consumerName: consumerName,
	}
}

// Start registers the durable JetStream subscription.
func (c *Consumer) Start() (*nats.Subscription, error) {
	sub, err := c.js.Subscribe(
		SubjectUploaded,
		func(msg *nats.Msg) {
			c.HandleMessage(context.Background(), natsMsgAdapter{msg: msg})
		},
		nats.Durable(c.consumerName),
		nats.ManualAck(),
		nats.MaxDeliver(5),
		nats.AckWait(60*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("subscribe %s failed: %w", SubjectUploaded, err)
	}
	return sub, nil
}

// HandleMessage decodes an uploaded event, runs detection, and acks/naks.
func (c *Consumer) HandleMessage(baseCtx context.Context, msg AckableMsg) {
	ctx := baseCtx

	var ev model.PhotoUploadedEvent
	if err := json.Unmarshal(msg.DataBytes(), &ev); err != nil {
		slog.ErrorContext(ctx, "invalid photos.uploaded payload", "error", err)
		_ = msg.Ack()
		return
	}

	scanned, err := c.scanner.ScanPhoto(ctx, ev)
	if err != nil {
		if errors.Is(err, service.ErrPermanentScan) {
			slog.ErrorContext(ctx, "permanent scan failure", "photo_id", ev.PhotoID, "error", err)
			failed := service.BuildFailedEvent(ev, err.Error())
			if pubErr := c.publisher.PublishScanned(ctx, failed); pubErr != nil {
				slog.ErrorContext(ctx, "publish failed event error", "error", pubErr)
				_ = msg.Nak()
				return
			}
			_ = msg.Ack()
			return
		}
		slog.WarnContext(ctx, "transient scan failure, naking", "photo_id", ev.PhotoID, "error", err)
		_ = msg.Nak()
		return
	}

	if err := c.publisher.PublishScanned(ctx, scanned); err != nil {
		slog.ErrorContext(ctx, "publish scanned event failed, naking", "photo_id", ev.PhotoID, "error", err)
		_ = msg.Nak()
		return
	}
	slog.InfoContext(ctx, "photo scanned", "photo_id", ev.PhotoID, "faces", len(scanned.Faces), "inference_ms", scanned.InferenceMS)
	_ = msg.Ack()
}
