package service

import (
	"errors"
	"strings"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// RecordAdjustment settles the rest of an issued invoice without money. kind
// is model.PaymentDiscount (the customer took a Skonto) or
// model.PaymentWriteOff (the claim is given up as uncollectable). amount is a
// gross amount; an empty amount settles everything that is still open.
func (s *InvoiceService) RecordAdjustment(kind, invoiceID, amount, date, reason string) (store.Payment, error) {
	if kind != model.PaymentDiscount && kind != model.PaymentWriteOff {
		return store.Payment{}, errors.New("Wähle Skonto oder Ausbuchung.")
	}
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return store.Payment{}, err
	}
	var target *store.PaymentBalance
	for i := range overview.Invoices {
		if b := &overview.Invoices[i]; b.Direction == "outgoing" && b.ID == invoiceID {
			target = b
		}
	}
	if target == nil {
		return store.Payment{}, errors.New("Die Rechnung wurde nicht gefunden.")
	}
	if strings.TrimSpace(amount) == "" {
		amount = target.Collectable().StringFixed(2)
		if scale, err := model.CurrencyScale(target.Currency); err == nil {
			amount = target.Collectable().StringFixed(int32(scale))
		}
	}
	return s.store.AddPayment(store.Payment{InvoiceID: invoiceID, Direction: "outgoing", Amount: strings.TrimSpace(amount), Currency: target.Currency,
		Date: date, Source: "manual", Method: kind, Reason: reason})
}
