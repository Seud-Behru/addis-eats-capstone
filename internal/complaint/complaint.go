package complaint

import (
	"errors"
	"strings"
	"time"
)

// Category classifies a user complaint.
type Category string

const (
	CategoryLateDelivery Category = "late_delivery"
	CategoryWrongItem    Category = "wrong_item"
	CategoryQuality      Category = "quality"
	CategoryService      Category = "service"
	CategoryOther        Category = "other"
)

// Valid reports whether c is a recognized complaint category.
func (c Category) Valid() bool {
	switch c {
	case CategoryLateDelivery, CategoryWrongItem, CategoryQuality, CategoryService, CategoryOther:
		return true
	default:
		return false
	}
}

// Complaint represents customer or participant feedback regarding an order.
type Complaint struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"order_id"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	Category  Category  `json:"category"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	ErrEmptyOrderID    = errors.New("order_id must not be empty")
	ErrEmptyText       = errors.New("complaint text must not be empty")
	ErrTextTooLong     = errors.New("complaint text must not exceed 1000 characters")
	ErrInvalidCategory = errors.New("invalid complaint category")
)

// Validate checks domain invariants for a Complaint.
func (c Complaint) Validate() error {
	if strings.TrimSpace(c.OrderID) == "" {
		return ErrEmptyOrderID
	}
	text := strings.TrimSpace(c.Text)
	if text == "" {
		return ErrEmptyText
	}
	if len(text) > 1000 {
		return ErrTextTooLong
	}
	if !c.Category.Valid() {
		return ErrInvalidCategory
	}
	return nil
}
