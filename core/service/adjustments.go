package service

import (
	"errors"
	"strings"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// RecordAdjustment settles the rest of an invoice without money. kind is
// model.PaymentDiscount (a Skonto: the customer took it from an issued
// invoice, or you took it from a received one) or model.PaymentWriteOff (an
// issued claim is given up as uncollectable). direction is "outgoing" for an
// issued and "incoming" for a received invoice. amount is a gross amount; an
// empty amount settles everything that is still open.
func (s *InvoiceService) RecordAdjustment(direction, kind, invoiceID, amount, date, reason string) (store.Payment, error) {
	if kind != model.PaymentDiscount && kind != model.PaymentWriteOff {
		return store.Payment{}, errors.New("Wähle Skonto oder Ausbuchung.")
	}
	if direction != "outgoing" && direction != "incoming" {
		return store.Payment{}, errors.New("Ungültige Rechnungsart.")
	}
	if direction == "incoming" && kind == model.PaymentWriteOff {
		return store.Payment{}, errors.New("Eine Verbindlichkeit lässt sich nicht ausbuchen. Erfasse ein Skonto, wenn du weniger gezahlt hast.")
	}
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return store.Payment{}, err
	}
	var target *store.PaymentBalance
	for i := range overview.Invoices {
		if b := &overview.Invoices[i]; b.Direction == direction && b.ID == invoiceID {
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
	return s.store.AddPayment(store.Payment{InvoiceID: invoiceID, Direction: direction, Amount: strings.TrimSpace(amount), Currency: target.Currency,
		Date: date, Source: "manual", Method: kind, Reason: reason})
}
