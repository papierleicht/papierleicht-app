package model

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestParseAmount(t *testing.T) {
	for in, want := range map[string]string{
		"11.240,00": "11240", "11240,00": "11240", "1,234.56": "1234.56", "1234.56": "1234.56",
		"-20.00": "-20", "12,50-": "-12.5", "+1.234,56 €": "1234.56", "1.234.567,89": "1234567.89",
		"1.234": "1234", "1,234": "1.234", "1,234,567": "1234567", "0,5": "0.5", "−9,90": "-9.9", "1 234,50": "1234.5", "400": "400",
	} {
		got, err := ParseAmount(in)
		if err != nil || got.String() != want {
			t.Errorf("ParseAmount(%q) = %s, %v; want %s", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "1,2,3", "1.23.4", "12.34,5.6", "1e5", "€", "1,23.45"} {
		if got, err := ParseAmount(in); err == nil {
			t.Errorf("ParseAmount(%q) = %s, want an error", in, got)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	for _, c := range []struct {
		value  string
		places int32
		want   string
	}{
		{"1234.5", 2, "1.234,50"}, {"-1234567.891", 2, "-1.234.567,89"}, {"0", 2, "0,00"},
		{"999", 0, "999"}, {"-1000", 0, "-1.000"}, {"0.125", 3, "0,125"},
	} {
		if got := FormatAmount(decimal.RequireFromString(c.value), c.places); got != c.want {
			t.Errorf("FormatAmount(%s, %d) = %q, want %q", c.value, c.places, got, c.want)
		}
	}
}

func TestFormatDay(t *testing.T) {
	for value, want := range map[string]string{"2026-12-27": "27.12.2026", "": "", "Dezember": "Dezember"} {
		if got := FormatDay(value); got != want {
			t.Errorf("FormatDay(%q) = %q, want %q", value, got, want)
		}
	}
	if got := FormatMoment("2026-12-27T12:00:00Z"); got != "27.12.2026" {
		t.Errorf("FormatMoment = %q", got)
	}
}
