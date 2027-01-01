package policy

import (
	"testing"

	"Seud-Behru/addis-eats-capstone/internal/menu"
	"Seud-Behru/addis-eats-capstone/internal/order"
	"Seud-Behru/addis-eats-capstone/internal/user"
)

func TestDishPolicies(t *testing.T) {
	rest1 := Actor{UserID: "rest-1", Role: user.RoleRestaurant}
	rest2 := Actor{UserID: "rest-2", Role: user.RoleRestaurant}
	cust := Actor{UserID: "cust-1", Role: user.RoleCustomer}
	dish := menu.Dish{ID: "dish-1", RestaurantID: "rest-1"}

	if !CanCreateDish(rest1) || CanCreateDish(cust) {
		t.Fatal("unexpected CanCreateDish result")
	}
	if !CanModifyDish(rest1, dish) {
		t.Fatal("owner restaurant should modify dish")
	}
	if CanModifyDish(rest2, dish) {
		t.Fatal("other restaurant must not modify dish")
	}
	if CanModifyDish(cust, dish) {
		t.Fatal("customer must not modify dish")
	}
}

func TestOrderPolicies(t *testing.T) {
	courierID := "cour-1"
	o := order.Order{
		ID:           "order-1",
		UserID:       "cust-1",
		RestaurantID: "rest-1",
		CourierID:    &courierID,
		Status:       order.StatusPending,
	}

	cust := Actor{UserID: "cust-1", Role: user.RoleCustomer}
	otherCust := Actor{UserID: "cust-2", Role: user.RoleCustomer}
	rest := Actor{UserID: "rest-1", Role: user.RoleRestaurant}
	otherRest := Actor{UserID: "rest-2", Role: user.RoleRestaurant}
	cour := Actor{UserID: "cour-1", Role: user.RoleCourier}
	otherCour := Actor{UserID: "cour-2", Role: user.RoleCourier}
	op := Actor{UserID: "op-1", Role: user.RoleOperator}

	if !CanViewOrder(cust, o) || !CanViewOrder(rest, o) || !CanViewOrder(cour, o) || !CanViewOrder(op, o) {
		t.Fatal("authorized participants should view order")
	}
	if CanViewOrder(otherCust, o) || CanViewOrder(otherRest, o) || CanViewOrder(otherCour, o) {
		t.Fatal("unauthorized users must not view order")
	}

	if !CanUpdateOrderStatus(cust, o, order.StatusCancelled) {
		t.Fatal("customer should be allowed to cancel own order")
	}
	if CanUpdateOrderStatus(cust, o, order.StatusAccepted) {
		t.Fatal("customer must not accept order")
	}
	if !CanUpdateOrderStatus(rest, o, order.StatusAccepted) || !CanUpdateOrderStatus(rest, o, order.StatusPreparing) || !CanUpdateOrderStatus(rest, o, order.StatusCancelled) {
		t.Fatal("restaurant should accept, prepare, or cancel own order")
	}
	if CanUpdateOrderStatus(rest, o, order.StatusDelivered) {
		t.Fatal("restaurant must not mark order delivered")
	}
	if !CanUpdateOrderStatus(cour, o, order.StatusOnTheWay) || !CanUpdateOrderStatus(cour, o, order.StatusDelivered) {
		t.Fatal("assigned courier should update delivery statuses")
	}
	if CanUpdateOrderStatus(cour, o, order.StatusAccepted) {
		t.Fatal("courier must not accept order")
	}
}
