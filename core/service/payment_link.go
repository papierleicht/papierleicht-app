package service

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// RecordedSuggestion is a payment entered by hand, without its bank booking,
// that a booking may have carried. Reasons is empty when only the direction
// and the amount fit.
type RecordedSuggestion struct {
	PaymentID string `json:"paymentId"`
	InvoiceID string `json:"invoiceId"`
	Direction string `json:"direction"`
	Number    string `json:"number"`
	Partner   string `json:"partner"`
	Date      string `json:"date"`
	// Amount is what the payment settles, as entered.
	Amount   string   `json:"amount"`
	Currency string   `json:"currency"`
	Reasons  []string `json:"reasons"`
}

// recordedWindow is how many days a booking may lie before or after the day
// a payment was entered by hand and still be its booking.
const recordedWindow = 45

// recordedSuggestions lists payments entered by hand that this booking can
// carry: not revoked, not cash or offset, without a booking, in the booking's
// currency and direction and not over what is left of it, entered within
// recordedWindow days of the booking. The likely ones come first.
func recordedSuggestions(b PaymentBooking, left decimal.Decimal, o store.PaymentOverview) []RecordedSuggestion {
	out := []RecordedSuggestion{}
	booked, err := time.Parse(time.DateOnly, b.Data.BookingDate)
	if err != nil || left.IsZero() {
		return out
	}
	invoices := map[string]store.PaymentBalance{}
	for _, inv := range o.Invoices {
		invoices[inv.Direction+":"+inv.ID] = inv
	}
	for _, p := range o.Payments {
		method := o.Methods[p.ID]
		if p.Source != "manual" || p.BookingID != "" || p.RevokedAt != "" || p.Currency != b.Data.Currency || method.Cash || method.Offset {
			continue
		}
		entered, err := time.Parse(time.DateOnly, p.Date)
		if err != nil || booked.Sub(entered).Abs() > recordedWindow*24*time.Hour {
			continue
		}
		amount, err := decimal.NewFromString(p.Amount)
		if err != nil {
			continue
		}
		inv := invoices[p.Direction+":"+p.InvoiceID]
		moved := amount.Mul(store.MoneySign(p.Direction, inv.Credit))
		if moved.Sign() != left.Sign() || moved.Abs().GreaterThan(left.Abs()) {
			continue
		}
		s := RecordedSuggestion{PaymentID: p.ID, InvoiceID: p.InvoiceID, Direction: p.Direction, Number: inv.Number, Partner: inv.Partner, Date: p.Date, Amount: p.Amount, Currency: p.Currency, Reasons: []string{}}
		if referenceMatches(b.Data.Description+" "+b.Data.CustomerReference, inv.Number) {
			s.Reasons = append(s.Reasons, "Rechnungsnummer")
		}
		if moved.Equal(left) {
			s.Reasons = append(s.Reasons, "Betrag")
		}
		payer, partner := normalized(b.Data.CounterpartyName), normalized(inv.Partner)
		if payer != "" && partner != "" && (strings.Contains(payer, partner) || strings.Contains(partner, payer)) {
			s.Reasons = append(s.Reasons, "Geschäftspartner")
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].Reasons) > len(out[j].Reasons) })
	return out
}

// LinkBookingToPayment gives a payment entered by hand the bank booking that
// carried it. The payment keeps its amount and date; it only stops waiting
// for its booking, and the booking stops waiting for an invoice.
func (s *InvoiceService) LinkBookingToPayment(bookingID, paymentID string) (store.Payment, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	bookings, err := s.PaymentBookings()
	if err != nil {
		return store.Payment{}, err
	}
	for _, b := range bookings {
		if b.ID != bookingID {
			continue
		}
		raw, err := json.Marshal(b)
		if err != nil {
			return store.Payment{}, err
		}
		return s.store.LinkPaymentBooking(paymentID, bookingID, raw)
	}
	return store.Payment{}, errors.New("Bankumsatz nicht gefunden.")
}
