package menu

import "testing"

func TestDishValidate(t *testing.T) {
	valid := Dish{
		ID:           "dish-001",
		RestaurantID: "rest-001",
		Name:         "Doro Wat",
		PriceSantim:  45000,
		IsFasting:    false,
		Available:    true,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid dish, got %v", err)
	}

	cases := []struct {
		name string
		edit func(*Dish)
		want error
	}{
		{"empty name", func(d *Dish) { d.Name = "   " }, ErrEmptyName},
		{"negative price", func(d *Dish) { d.PriceSantim = -1 }, ErrInvalidPrice},
		{"empty owner", func(d *Dish) { d.RestaurantID = "" }, ErrEmptyOwner},
	}
	for _, tc := range cases {
		d := valid
		tc.edit(&d)
		if err := d.Validate(); err != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestFilterMatches(t *testing.T) {
	dish := Dish{
		ID:           "dish-001",
		RestaurantID: "rest-001",
		Name:         "Shiro Tegabino",
		PriceSantim:  22000,
		IsFasting:    true,
		Available:    true,
	}
	tr := true
	fa := false
	maxOK := int64(25000)
	maxLow := int64(10000)

	if !(Filter{Query: "shiro", IsFasting: &tr, Available: &tr, MaxPrice: &maxOK}).Matches(dish) {
		t.Fatal("expected dish to match filter")
	}
	if (Filter{IsFasting: &fa}).Matches(dish) {
		t.Fatal("expected dish not to match non-fasting filter")
	}
	if (Filter{MaxPrice: &maxLow}).Matches(dish) {
		t.Fatal("expected dish not to match lower max price filter")
	}
}
