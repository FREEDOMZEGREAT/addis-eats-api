package validator

import "testing"

func TestValidatorCollectsFirstErrorPerField(t *testing.T) {
	v := New()
	v.Check(false, "phone", "must be provided")
	v.Check(false, "phone", "must be valid")
	v.Check(false, "area", "must be provided")

	if v.Valid() {
		t.Fatal("validator with errors should not be valid")
	}
	if got := v.Errors["phone"]; got != "must be provided" {
		t.Errorf("phone error = %q, want first error", got)
	}
	if got := v.Errors["area"]; got != "must be provided" {
		t.Errorf("area error = %q", got)
	}
}

func TestPredicates(t *testing.T) {
	accepted := []string{
		"0911223344",
		"0712345678",
		"0900000000",
		"0798765432",
		"0722222222",
		"0987654321",
	}
	for _, phone := range accepted {
		if !Matches(phone, PhoneRx) {
			t.Errorf("PhoneRx rejected valid phone %q", phone)
		}
	}

	rejected := []string{
		"911223344",
		"09112233445",
		"+251911223344",
		"0911 22 33 44",
		"0611223344",
		"abcdefghij",
	}
	for _, phone := range rejected {
		if Matches(phone, PhoneRx) {
			t.Errorf("PhoneRx accepted invalid phone %q", phone)
		}
	}
	if !In("Bole", "Bole", "Piassa") || In("Ayat", "Bole", "Piassa") {
		t.Fatal("In returned an unexpected result")
	}
	if !Unique([]string{"d1", "d2"}) || Unique([]string{"d1", "d1"}) {
		t.Fatal("Unique returned an unexpected result")
	}
}
