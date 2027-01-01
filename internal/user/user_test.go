package user

import "testing"

func TestValidatePhone(t *testing.T) {
	valid := []string{
		"+251911223344",
		"+251711223344",
		"0911223344",
		"0711223344",
		"+251 911 223 344",
		"0911-223-344",
	}
	for _, p := range valid {
		if err := ValidatePhone(p); err != nil {
			t.Errorf("expected phone %q to be valid, got error: %v", p, err)
		}
	}

	invalid := []string{
		"",
		"12345",
		"+251811223344",
		"0811223344",
		"+25191122334",
		"+2519112233445",
		"+15551234567",
	}
	for _, p := range invalid {
		if err := ValidatePhone(p); err == nil {
			t.Errorf("expected phone %q to be invalid", p)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"0911223344", "+251911223344"},
		{"0711 223 344", "+251711223344"},
		{"+251911223344", "+251911223344"},
	}
	for _, tt := range tests {
		if got := NormalizePhone(tt.in); got != tt.want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRoleValid(t *testing.T) {
	if !RoleCustomer.Valid() || !RoleRestaurant.Valid() || !RoleCourier.Valid() || !RoleOperator.Valid() {
		t.Fatal("expected all defined roles to be valid")
	}
	if Role("admin").Valid() {
		t.Fatal("expected unknown role to be invalid")
	}
}
