package order

import (
	"testing"
	"time"
)

func TestCalculateTotals(t *testing.T) {
	items := []OrderItem{
		{DishID: "dish-001", Quantity: 2, UnitPriceSantim: 50000},
		{DishID: "dish-002", Quantity: 1, UnitPriceSantim: 25000},
	}
	sub, del, svc, total, err := CalculateTotals(items, "Bole")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sub != 125000 {
		t.Errorf("subtotal = %d, want 125000", sub)
	}
	if del != 5000 {
		t.Errorf("delivery = %d, want 5000", del)
	}
	if svc != 0 {
		t.Errorf("service = %d, want 0", svc)
	}
	if total != sub+del+svc {
		t.Errorf("total = %d, want %d", total, sub+del+svc)
	}
}

func TestCalculateTotalsValidation(t *testing.T) {
	if _, _, _, _, err := CalculateTotals(nil, "Bole"); err != ErrEmptyOrder {
		t.Errorf("empty order: got %v, want %v", err, ErrEmptyOrder)
	}
	if _, _, _, _, err := CalculateTotals([]OrderItem{{DishID: "d1", Quantity: 0, UnitPriceSantim: 100}}, "Bole"); err != ErrInvalidQuantity {
		t.Errorf("zero quantity: got %v, want %v", err, ErrInvalidQuantity)
	}
	if _, _, _, _, err := CalculateTotals([]OrderItem{{DishID: "d1", Quantity: 1, UnitPriceSantim: -5}}, "Bole"); err != ErrNegativeMoney {
		t.Errorf("negative price: got %v, want %v", err, ErrNegativeMoney)
	}
}

func TestOrderTransitions(t *testing.T) {
	now := time.Now().UTC()
	o := Order{ID: "order-1", Status: StatusPending}

	if err := o.Transition(StatusDelivered, "", now); err != ErrInvalidTransition {
		t.Fatalf("pending->delivered: got %v, want %v", err, ErrInvalidTransition)
	}

	steps := []Status{StatusAccepted, StatusPreparing, StatusOnTheWay, StatusDelivered}
	for _, next := range steps {
		if err := o.Transition(next, "", now); err != nil {
			t.Fatalf("transition to %s failed: %v", next, err)
		}
		if o.Status != next {
			t.Fatalf("status = %s, want %s", o.Status, next)
		}
	}

	if err := o.Transition(StatusCancelled, "", now); err != ErrFinalStateModified {
		t.Fatalf("delivered->cancelled: got %v, want %v", err, ErrFinalStateModified)
	}
}

func TestCancelWithReason(t *testing.T) {
	o := Order{ID: "order-2", Status: StatusPending}
	if err := o.Transition(StatusCancelled, "Out of stock", time.Now().UTC()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if o.Status != StatusCancelled || o.RejectionReason != "Out of stock" {
		t.Fatalf("unexpected state: status=%s reason=%q", o.Status, o.RejectionReason)
	}
}
