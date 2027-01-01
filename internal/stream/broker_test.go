package stream

import (
	"testing"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/order"
)

func TestBrokerSubscribePublish(t *testing.T) {
	b := NewBroker()
	ch, unsub := b.Subscribe("order-101")

	want := Event{OrderID: "order-101", Status: order.StatusAccepted, UpdatedAt: time.Now().UTC()}
	b.Publish(want)

	select {
	case got := <-ch:
		if got.OrderID != want.OrderID || got.Status != want.Status {
			t.Fatalf("unexpected event: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for published event")
	}

	unsub()
	// Publishing after unsubscribe must not panic.
	b.Publish(want)
}
