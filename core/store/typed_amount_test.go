package store

import (
	"testing"

	"papierleicht.de/core/model"
)

// A dot before three digits groups thousands in every field for an amount:
// read as the decimal point, "1.500" would silently become 1,50 €.
func TestTypedAmountsGroupThousands(t *testing.T) {
	s := openTest(t)
	finance, err := s.SaveFinanceSettings(FinanceSettings{TaxBasis: "ist", VATPeriod: "monthly", VATExtension: true, SpecialPrepayment: "1.500"})
	if err != nil || finance.SpecialPrepayment != "1500.00" {
		t.Fatalf("Sondervorauszahlung: %q %v", finance.SpecialPrepayment, err)
	}
	// What is stored reads the same again.
	if finance, err = s.SaveFinanceSettings(finance); err != nil || finance.SpecialPrepayment != "1500.00" {
		t.Fatalf("Sondervorauszahlung, again: %q %v", finance.SpecialPrepayment, err)
	}
	choice, err := normalizeInputTaxChoice(model.InputTaxChoice{ReceivedID: "r1", Mode: model.InputTaxAmount, Amount: "1.500"})
	if err != nil || choice.Amount != "1500.00" {
		t.Fatalf("Vorsteuer: %q %v", choice.Amount, err)
	}
	fee, err := hintAmount("1.500", "10000")
	if err != nil || fee.StringFixed(2) != "1500.00" {
		t.Fatalf("Mahngebühr: %s %v", fee, err)
	}
}
