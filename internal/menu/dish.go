package menu

import (
	"errors"
	"strings"
)

// Dish represents a menu item belonging to a restaurant.
// Money is stored in integer santim (1 ETB = 100 santim) to avoid float rounding errors.
type Dish struct {
	ID           string `json:"id"`
	RestaurantID string `json:"restaurant_id"`
	Name         string `json:"name"`
	PriceSantim  int64  `json:"price_santim"`
	IsFasting    bool   `json:"is_fasting"`
	Available    bool   `json:"available"`
	ImageKey     string `json:"image_key,omitempty"`
	ImageType    string `json:"image_type,omitempty"`
}

var (
	ErrEmptyName    = errors.New("dish name must not be empty")
	ErrNameTooLong  = errors.New("dish name must not exceed 120 characters")
	ErrInvalidPrice = errors.New("dish price_santim must be non-negative")
	ErrEmptyOwner   = errors.New("restaurant_id must not be empty")
	ErrDishNotFound = errors.New("dish not found")
)

const MaxDishNameLength = 120

// Validate verifies all dish invariants.
func (d Dish) Validate() error {
	name := strings.TrimSpace(d.Name)
	if name == "" {
		return ErrEmptyName
	}
	if len(name) > MaxDishNameLength {
		return ErrNameTooLong
	}
	if d.PriceSantim < 0 {
		return ErrInvalidPrice
	}
	if strings.TrimSpace(d.RestaurantID) == "" {
		return ErrEmptyOwner
	}
	return nil
}

// Filter defines optional criteria for listing dishes.
type Filter struct {
	Query        string
	RestaurantID string
	IsFasting    *bool
	Available    *bool
	MaxPrice     *int64
}

// Matches reports whether d satisfies all active filter criteria.
func (f Filter) Matches(d Dish) bool {
	if f.RestaurantID != "" && d.RestaurantID != f.RestaurantID {
		return false
	}
	if f.IsFasting != nil && d.IsFasting != *f.IsFasting {
		return false
	}
	if f.Available != nil && d.Available != *f.Available {
		return false
	}
	if f.MaxPrice != nil && d.PriceSantim > *f.MaxPrice {
		return false
	}
	if f.Query != "" {
		if !strings.Contains(strings.ToLower(d.Name), strings.ToLower(strings.TrimSpace(f.Query))) {
			return false
		}
	}
	return true
}
