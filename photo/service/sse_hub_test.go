package service

import (
	"testing"

	"github.com/3dev/photo/model"
	"github.com/stretchr/testify/assert"
)

func TestSSEHub(t *testing.T) {
	hub := NewSSEHub()
	ch1 := hub.Subscribe("u1")
	ch2 := hub.Subscribe("u2")

	hub.Broadcast("u1", model.SSEEvent{Type: "photo.scanned", Data: map[string]string{"id": "p1"}})

	select {
	case ev := <-ch1:
		assert.Equal(t, "photo.scanned", ev.Type)
	default:
		t.Fatal("expected event on u1 channel")
	}

	select {
	case <-ch2:
		t.Fatal("did not expect event on u2 channel")
	default:
	}

	// Fill buffer to ensure non-blocking drop works cleanly.
	for i := 0; i < 20; i++ {
		hub.Broadcast("u1", model.SSEEvent{Type: "tick"})
	}

	hub.Unsubscribe("u1", ch1)
	hub.Unsubscribe("u2", ch2)
	for range ch1 {
		// drain remaining buffered ticks until closed
	}
	_, open := <-ch1
	assert.False(t, open)
}
