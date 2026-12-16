package service

import (
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// bookingShare is what a classified bank booking, or one part of a split
// booking, counts as. Amount is signed as on the statement: money in is
// positive.
type bookingShare struct {
	Kind    string
	Amount  decimal.Decimal
	TaxYear int
	// Split marks a part of a split booking.
	Split bool
}

// bookingShares lists what a classified booking counts as: the whole amount
// under its kind, or each part of a split booking with the sign of the
// booking. An unclassified booking has none.
func bookingShares(b PaymentBooking, t store.BookingTreatment) []bookingShare {
	scale, err := model.CurrencyScale(b.Data.Currency)
	if err != nil {
		scale = 2
	}
	amount := decimal.NewFromInt(b.Data.Amount).Shift(-int32(scale))
	switch t.Kind {
	case "":
		return nil
	case store.TreatmentSplit:
		out := make([]bookingShare, 0, len(t.Parts))
		for _, p := range t.Parts {
			part, err := decimal.NewFromString(p.Amount)
			if err != nil {
				continue
			}
			if amount.IsNegative() {
				part = part.Neg()
			}
			out = append(out, bookingShare{Kind: p.Kind, Amount: part, TaxYear: p.TaxYear, Split: true})
		}
		return out
	}
	return []bookingShare{{Kind: t.Kind, Amount: amount, TaxYear: t.TaxYear}}
}

// sharesOf lists the shares of kind among the classified booking.
func sharesOf(b PaymentBooking, t store.BookingTreatment, kind string) []bookingShare {
	var out []bookingShare
	for _, x := range bookingShares(b, t) {
		if x.Kind == kind {
			out = append(out, x)
		}
	}
	return out
}

// shareNote marks a part of a split booking in a list of entries, with the
// amount of the whole booking, so the entry does not look like a wrong amount.
func shareNote(x bookingShare, b PaymentBooking) string {
	if !x.Split {
		return ""
	}
	whole := decimal.NewFromInt(b.Data.Amount).Shift(-2).Abs()
	return "Teil von " + germanMoney(whole) + " €"
}

// germanMoney writes a positive amount as "4.194,57".
func germanMoney(v decimal.Decimal) string { return taxforms.FormatGerman(v.StringFixed(2), true) }

// SetBookingSplit classifies a bank booking in several parts, e.g. a debit of
// the tax office that collects Einkommensteuer and Umsatzsteuer at once. The
// parts are positive and add up to the booking; each part of Einkommen- or
// Gewerbesteuer names the tax year it is for. Lifting it works like for any
// classification (SetBookingTreatment with an empty kind).
func (s *InvoiceService) SetBookingSplit(id string, parts []store.TreatmentPart, note string) error {
	rows, err := s.PaymentBookings()
	if err != nil {
		return err
	}
	for _, b := range rows {
		if b.ID != id {
			continue
		}
		if b.Data.Currency != "EUR" {
			return errors.New("Aufteilen geht nur bei Umsätzen in Euro.")
		}
		whole := decimal.NewFromInt(b.Data.Amount).Shift(-2).Abs()
		sum := decimal.Zero
		for _, p := range parts {
			amount, err := decimal.NewFromString(strings.TrimSpace(p.Amount))
			if err != nil {
				return errors.New("Gib für jeden Teil einen Betrag über 0 € mit höchstens zwei Nachkommastellen an.")
			}
			sum = sum.Add(amount)
		}
		if !sum.Equal(whole) {
			return errors.New("Die Teile ergeben " + germanMoney(sum) + " €, der Bankumsatz hat " + germanMoney(whole) + " €.")
		}
		return s.store.SaveBookingTreatment(store.BookingTreatment{BookingID: id, Kind: store.TreatmentSplit, Parts: parts, Note: note})
	}
	return errors.New("Bankumsatz nicht gefunden.")
}
