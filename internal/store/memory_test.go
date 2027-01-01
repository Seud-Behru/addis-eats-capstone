package store

import (
	"testing"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/auth"
	"Seud-Behru/addis-eats-capstone/internal/menu"
	"Seud-Behru/addis-eats-capstone/internal/order"
	"Seud-Behru/addis-eats-capstone/internal/user"
)

func TestMemoryStoreDishesAndImageKeyUniqueness(t *testing.T) {
	s := NewMemoryStore()
	d1, err := s.CreateDish(menu.Dish{
		RestaurantID: "rest-1",
		Name:         "Doro Wat",
		PriceSantim:  45000,
		Available:    true,
		ImageKey:     "img-1",
	})
	if err != nil {
		t.Fatalf("CreateDish failed: %v", err)
	}
	if d1.ID != "dish-001" {
		t.Fatalf("unexpected id %q", d1.ID)
	}

	_, err = s.CreateDish(menu.Dish{
		RestaurantID: "rest-1",
		Name:         "Kitfo",
		PriceSantim:  50000,
		Available:    true,
		ImageKey:     "img-1",
	})
	if err != ErrDuplicateImageKey {
		t.Fatalf("expected ErrDuplicateImageKey, got %v", err)
	}
}

func TestMemoryStoreRefreshTokenRotation(t *testing.T) {
	s := NewMemoryStore()
	now := time.Now().UTC()
	rt := auth.RefreshToken{
		Hash:      "abc123",
		UserID:    "cust-1",
		ExpiresAt: now.Add(time.Hour),
	}
	s.SaveRefreshToken(rt)

	got, err := s.ConsumeRefreshToken("abc123", now)
	if err != nil {
		t.Fatalf("ConsumeRefreshToken failed: %v", err)
	}
	if got.UserID != "cust-1" {
		t.Fatalf("unexpected user id %q", got.UserID)
	}
	if _, err := s.ConsumeRefreshToken("abc123", now); err != ErrTokenNotFound {
		t.Fatalf("reused refresh token must fail, got %v", err)
	}
}

func TestMemoryStoreOrderIsolation(t *testing.T) {
	s := NewMemoryStore()
	o, err := s.CreateOrder(order.Order{
		UserID:       "cust-1",
		RestaurantID: "rest-1",
		Status:       order.StatusPending,
		Items:        []order.OrderItem{{DishID: "dish-1", Quantity: 1, UnitPriceSantim: 10000}},
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	o.Items[0].UnitPriceSantim = 999999
	stored, err := s.GetOrderByID(o.ID)
	if err != nil {
		t.Fatalf("GetOrderByID failed: %v", err)
	}
	if stored.Items[0].UnitPriceSantim != 10000 {
		t.Fatalf("expected defensive copy to preserve stored price, got %d", stored.Items[0].UnitPriceSantim)
	}
}

func TestMemoryStoreSeed(t *testing.T) {
	s := NewMemoryStore()
	if err := s.Seed(); err != nil {
		t.Fatalf("Seed failed: %v", err)
	}
	u, err := s.GetUserByPhone("0911000001")
	if err != nil {
		t.Fatalf("expected seeded customer by local phone: %v", err)
	}
	if u.Role != user.RoleCustomer {
		t.Fatalf("expected customer role, got %s", u.Role)
	}
}
