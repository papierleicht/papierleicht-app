package service

import (
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// SimilarExpenses lists recorded receipts that the given one probably
// repeats, say a till receipt typed in twice: same amount and supplier, and
// the same day or the same number printed on the receipt. It only reads;
// the dialog asks before saving such a receipt.
func (s *InvoiceService) SimilarExpenses(e store.Expense) ([]store.Expense, error) {
	out := []store.Expense{}
	gross, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(e.Gross), ",", "."))
	if err != nil {
		return out, nil
	}
	list, err := s.store.ActiveExpenses()
	if err != nil {
		return out, err
	}
	for _, x := range list {
		if x.ID == e.ID || (e.ID == "" && x.ReceivedID != "" && x.ReceivedID == e.ReceivedID) {
			continue
		}
		amount, err := decimal.NewFromString(x.Gross)
		if err != nil || !amount.Equal(gross) || !sameSupplier(x.Supplier, e.Supplier) {
			continue
		}
		number := compactText(e.DocumentNumber)
		if x.Date == e.Date || number != "" && number == compactText(x.DocumentNumber) {
			out = append(out, x)
		}
	}
	return out, nil
}

// sameSupplier compares names the way people type them: case, spaces and
// punctuation aside, "Bäckerei Schulz" also matches "Bäckerei Schulz GmbH".
func sameSupplier(a, b string) bool {
	a, b = compactText(a), compactText(b)
	if a == "" || b == "" {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || len([]rune(a)) >= 4 && strings.Contains(b, a)
}
