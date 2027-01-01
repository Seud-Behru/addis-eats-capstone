package order

import (
	"errors"
	"strings"
	"time"
)

// Status represents a step in the Addis Eats order lifecycle.
type Status string

const (
	StatusPending   Status = "pending"
	StatusAccepted  Status = "accepted"
	StatusPreparing Status = "preparing"
	StatusOnTheWay  Status = "on_the_way"
	StatusDelivered Status = "delivered"
	StatusCancelled Status = "cancelled"
)

// DefaultDeliveryFeeSantim is the base flat delivery fee (50 ETB) when area isn't customized.
const DefaultDeliveryFeeSantim int64 = 5000

// DefaultServiceFeeSantim is the platform service fee.
const DefaultServiceFeeSantim int64 = 0

var deliveryFeesByArea = map[string]int64{
	"bole":      5000,
	"kazanchis": 4500,
	"piassa":    4000,
	"sarbet":    5500,
	"gerji":     6000,
	"mexico":    4500,
	"cmc":       7000,
}

// DeliveryFeeForArea returns the integer santim delivery fee for an Addis Ababa area.
func DeliveryFeeForArea(area string) int64 {
	if fee, ok := deliveryFeesByArea[strings.ToLower(strings.TrimSpace(area))]; ok {
		return fee
	}
	return DefaultDeliveryFeeSantim
}

// OrderItem is the junction record linking an Order and a Dish with a snapshotted price.
type OrderItem struct {
	OrderID         string `json:"order_id,omitempty"`
	DishID          string `json:"dish_id"`
	Quantity        int    `json:"quantity"`
	UnitPriceSantim int64  `json:"unit_price_santim"`
}

// Order represents a customer food order.
type Order struct {
	ID              string      `json:"id"`
	UserID          string      `json:"user_id"`
	RestaurantID    string      `json:"restaurant_id"`
	CourierID       *string     `json:"courier_id,omitempty"`
	Area            string      `json:"area"`
	Status          Status      `json:"status"`
	RejectionReason string      `json:"rejection_reason,omitempty"`
	Items           []OrderItem `json:"items"`
	SubtotalSantim  int64       `json:"subtotal_santim"`
	DeliverySantim  int64       `json:"delivery_santim"`
	ServiceSantim   int64       `json:"service_santim"`
	TotalSantim     int64       `json:"total_santim"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

var (
	ErrOrderNotFound      = errors.New("order not found")
	ErrEmptyOrder         = errors.New("order must contain at least one item")
	ErrInvalidQuantity    = errors.New("item quantity must be greater than zero")
	ErrInvalidDishID      = errors.New("item dish_id must not be empty")
	ErrEmptyArea          = errors.New("delivery area must not be empty")
	ErrDishUnavailable    = errors.New("one or more dishes are unavailable")
	ErrMixedRestaurants   = errors.New("all items in an order must belong to the same restaurant")
	ErrInvalidTransition  = errors.New("invalid order status transition")
	ErrInvalidStatus      = errors.New("unknown order status")
	ErrNegativeMoney      = errors.New("money values must be non-negative")
	ErrFinalStateModified = errors.New("order is already in a final state")
)

// Valid reports whether s is a defined order status.
func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusAccepted, StatusPreparing, StatusOnTheWay, StatusDelivered, StatusCancelled:
		return true
	default:
		return false
	}
}

// IsFinal reports whether no further transitions are allowed from s.
func (s Status) IsFinal() bool {
	return s == StatusDelivered || s == StatusCancelled
}

// allowedTransitions encodes the order lifecycle state machine.
var allowedTransitions = map[Status]map[Status]bool{
	StatusPending: {
		StatusAccepted:  true,
		StatusCancelled: true,
	},
	StatusAccepted: {
		StatusPreparing: true,
	},
	StatusPreparing: {
		StatusOnTheWay: true,
	},
	StatusOnTheWay: {
		StatusDelivered: true,
	},
	StatusDelivered: {},
	StatusCancelled: {},
}

// CanTransition reports whether moving from current to next is a valid lifecycle transition.
func CanTransition(current, next Status) bool {
	if !current.Valid() || !next.Valid() {
		return false
	}
	nexts, ok := allowedTransitions[current]
	if !ok {
		return false
	}
	return nexts[next]
}

// Transition validates and applies a status change to the order.
func (o *Order) Transition(next Status, rejectionReason string, now time.Time) error {
	if !next.Valid() {
		return ErrInvalidStatus
	}
	if o.Status.IsFinal() {
		return ErrFinalStateModified
	}
	if !CanTransition(o.Status, next) {
		return ErrInvalidTransition
	}
	o.Status = next
	if next == StatusCancelled && strings.TrimSpace(rejectionReason) != "" {
		o.RejectionReason = strings.TrimSpace(rejectionReason)
	}
	o.UpdatedAt = now
	return nil
}

// CalculateTotals computes subtotal, delivery fee, service fee, and total using integer santim.
func CalculateTotals(items []OrderItem, area string) (subtotal, delivery, service, total int64, err error) {
	if len(items) == 0 {
		return 0, 0, 0, 0, ErrEmptyOrder
	}
	for _, item := range items {
		if strings.TrimSpace(item.DishID) == "" {
			return 0, 0, 0, 0, ErrInvalidDishID
		}
		if item.Quantity <= 0 {
			return 0, 0, 0, 0, ErrInvalidQuantity
		}
		if item.UnitPriceSantim < 0 {
			return 0, 0, 0, 0, ErrNegativeMoney
		}
		subtotal += item.UnitPriceSantim * int64(item.Quantity)
	}
	delivery = DeliveryFeeForArea(area)
	service = DefaultServiceFeeSantim
	total = subtotal + delivery + service
	return subtotal, delivery, service, total, nil
}
