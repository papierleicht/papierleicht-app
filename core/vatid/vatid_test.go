package vatid

import "testing"

func TestValidFollowsTheNationalFormat(t *testing.T) {
	for _, id := range []string{
		"DE123456789", "de 123 456 789", "ATU12345678", "ATU 123.456.78", "BE0123456789", "BE1234567890",
		"BG123456789", "BG1234567890", "CY12345678X", "CZ12345678", "CZ1234567890", "DK12345678", "EE123456789",
		"EL123456789", "ES12345678A", "ESX1234567X", "FI12345678", "FR40303265045", "FRAB123456789", "HR12345678901",
		"HU12345678", "IE1234567A", "IE1234567FA", "IE1A34567B", "IE1+34567B", "IT12345678901", "LT123456789",
		"LT123456789012", "LU12345678", "LV12345678901", "MT12345678", "NL123456789B01", "PL1234567890",
		"PT123456789", "RO12", "RO1234567890", "SE123456789001", "SI12345678", "SK1234567890",
		"XI123456789", "XI123456789012", "XIGD123", "XIHA999",
		"CHE123456789MWST", "NO123456789MVA", "GB123456789",
	} {
		if !Valid(id) {
			t.Errorf("valid number rejected: %s", id)
		}
	}
	for _, id := range []string{
		"", "DE", "DE12345678", "DE1234567890", "DE12345678A", "123456789", "ATU1234567", "AT12345678",
		"BE2123456789", "CY123456789", "CZ1234567", "NL123456789A01", "NL123456789B1", "SE123456789012",
		"SE1234567890", "RO0123", "RO12345678901", "LT12345678", "FR1234567890", "ES123456789", "XI12345",
		"GR123456789", "EL12345678", "IE123456", "HR1234567890",
	} {
		if Valid(id) {
			t.Errorf("invalid number accepted: %s", id)
		}
	}
}

func TestPrefixAndMatching(t *testing.T) {
	for _, c := range []struct {
		id, country string
		want        bool
	}{
		{"DE123456789", "DE", true}, {"EL123456789", "GR", true}, {"EL123456789", "EL", true},
		{"GR123456789", "GR", false}, {"FR40303265045", "DE", false}, {"XI123456789", "GB", true},
		{"GB123456789", "GB", true}, {"XI123456789", "DE", false}, {"FR40303265045", "", true}, {"", "DE", true},
	} {
		if got := Matches(c.id, c.country); got != c.want {
			t.Errorf("Matches(%q,%q)=%v want %v", c.id, c.country, got, c.want)
		}
	}
	if Prefix("  de 123") != "DE" || Prefix("1234") != "" || Prefix("D") != "" {
		t.Error("prefix")
	}
	if PrefixOf("gr") != "EL" || PrefixOf("fr") != "FR" {
		t.Error("PrefixOf")
	}
}

func TestTerritory(t *testing.T) {
	for _, c := range []struct{ country, postcode, want string }{
		{"DE", "27498", "Helgoland"}, {"", " 78266 ", "Büsingen"}, {"DE", "27499", ""}, {"CH", "78266", ""}, {"DE", "", ""},
	} {
		if got := Territory(c.country, c.postcode); got != c.want {
			t.Errorf("Territory(%q,%q)=%q want %q", c.country, c.postcode, got, c.want)
		}
	}
}

func TestOtherMember(t *testing.T) {
	for country, want := range map[string]bool{"FR": true, "gr": true, "EL": true, "DE": false, "GB": false, "CH": false, "": false} {
		if got := OtherMember(country); got != want {
			t.Errorf("OtherMember(%q)=%v want %v", country, got, want)
		}
	}
}
