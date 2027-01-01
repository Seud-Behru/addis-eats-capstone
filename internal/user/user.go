package user

import (
	"errors"
	"regexp"
	"strings"
)

// Role defines the authorization role assigned to a user account.
type Role string

const (
	RoleCustomer   Role = "customer"
	RoleRestaurant Role = "restaurant"
	RoleCourier    Role = "courier"
	RoleOperator   Role = "operator"
)

// Valid reports whether the role is one of the supported system roles.
func (r Role) Valid() bool {
	switch r {
	case RoleCustomer, RoleRestaurant, RoleCourier, RoleOperator:
		return true
	default:
		return false
	}
}

// User represents an authenticated actor in the Addis Eats platform.
type User struct {
	ID           string `json:"id"`
	Phone        string `json:"phone"`
	Role         Role   `json:"role"`
	PasswordHash string `json:"-"`
}

// Ethiopian mobile numbers: +2519XXXXXXXX, +2517XXXXXXXX, 09XXXXXXXX, or 07XXXXXXXX.
var ethiopianPhoneRe = regexp.MustCompile(`^(?:\+251|0)[79]\d{8}$`)

var (
	ErrInvalidPhone = errors.New("phone must be a valid Ethiopian mobile number")
	ErrInvalidRole  = errors.New("invalid user role")
	ErrEmptyID      = errors.New("user id must not be empty")
)

// NormalizePhone trims whitespace and converts local 09/07 numbers to +251 format.
func NormalizePhone(raw string) string {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	if strings.HasPrefix(cleaned, "0") && len(cleaned) == 10 {
		return "+251" + cleaned[1:]
	}
	return cleaned
}

// ValidatePhone verifies that raw matches Ethiopian mobile-number rules.
func ValidatePhone(raw string) error {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	if !ethiopianPhoneRe.MatchString(cleaned) {
		return ErrInvalidPhone
	}
	return nil
}

// Validate checks domain invariants for a User.
func (u User) Validate() error {
	if strings.TrimSpace(u.ID) == "" {
		return ErrEmptyID
	}
	if err := ValidatePhone(u.Phone); err != nil {
		return err
	}
	if !u.Role.Valid() {
		return ErrInvalidRole
	}
	return nil
}
