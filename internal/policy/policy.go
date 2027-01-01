package policy

import (
	"Seud-Behru/addis-eats-capstone/internal/menu"
	"Seud-Behru/addis-eats-capstone/internal/order"
	"Seud-Behru/addis-eats-capstone/internal/user"
)

// Actor identifies the authenticated caller for policy checks.
type Actor struct {
	UserID string
	Role   user.Role
}

// CanCreateDish reports whether the actor may create a new dish.
func CanCreateDish(a Actor) bool {
	return a.Role == user.RoleRestaurant
}

// CanModifyDish reports whether the actor may update or upload an image for dish.
func CanModifyDish(a Actor, d menu.Dish) bool {
	return a.Role == user.RoleRestaurant && d.RestaurantID == a.UserID
}

// CanCreateOrder reports whether the actor may place a new order.
func CanCreateOrder(a Actor) bool {
	return a.Role == user.RoleCustomer
}

// CanViewOrder reports whether the actor is permitted to read the given order.
// Unauthorized callers receive 404 to avoid disclosing order existence.
func CanViewOrder(a Actor, o order.Order) bool {
	switch a.Role {
	case user.RoleCustomer:
		return o.UserID == a.UserID
	case user.RoleRestaurant:
		return o.RestaurantID == a.UserID
	case user.RoleCourier:
		return o.CourierID != nil && *o.CourierID == a.UserID
	case user.RoleOperator:
		return true
	default:
		return false
	}
}

// CanUpdateOrderStatus reports whether the actor's role is permitted to request
// moving order o to next status. It checks permission only; transition validity
// is enforced by the order domain so invalid transitions return 422.
func CanUpdateOrderStatus(a Actor, o order.Order, next order.Status) bool {
	switch a.Role {
	case user.RoleCustomer:
		return o.UserID == a.UserID && next == order.StatusCancelled
	case user.RoleRestaurant:
		if o.RestaurantID != a.UserID {
			return false
		}
		return next == order.StatusAccepted || next == order.StatusCancelled || next == order.StatusPreparing
	case user.RoleCourier:
		if o.CourierID == nil || *o.CourierID != a.UserID {
			return false
		}
		return next == order.StatusOnTheWay || next == order.StatusDelivered
	default:
		return false
	}
}
