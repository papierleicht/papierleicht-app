package store

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// LinkReason is the log entry of a payment entered by hand that got its
// bank booking afterwards.
const LinkReason = "Bankumsatz zur erfassten Zahlung verknüpft"

// LinkPaymentBooking gives a payment entered by hand the bank booking that
// carried it. Amount, date and way stay as entered, so the invoice, the
// figures and closed periods do not change; the ledger and the log note the
// booking. booking is the snapshot of the booking as RecordPayment keeps it.
// The booking must still have room for the payment, in its direction.
func (s *Store) LinkPaymentBooking(paymentID, bookingID string, booking json.RawMessage) (Payment, error) {
	var zero Payment
	tx, err := s.db.Begin()
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	payments, err := readPayments(tx)
	if err != nil {
		return zero, err
	}
	at := -1
	for i, p := range payments {
		if p.ID == paymentID {
			at = i
		}
	}
	if at < 0 {
		return zero, errors.New("Die Zahlung wurde nicht gefunden.")
	}
	p := payments[at]
	means, err := invoiceMeans(tx, p.Direction, p.InvoiceID)
	if err != nil {
		return zero, err
	}
	cash, _ := PaymentCash(p, means)
	switch {
	case p.RevokedAt != "":
		return zero, errors.New("Die Zahlung ist aufgehoben.")
	case p.BookingID != "" || p.Source != "manual":
		return zero, errors.New("Diese Zahlung hat schon einen Bankumsatz.")
	case IsAdjustment(p):
		return zero, errors.New("Ein Skonto oder eine Ausbuchung hat keinen Bankumsatz.")
	case cash || p.Method == model.PaymentOffset:
		return zero, errors.New("Diese Zahlung ist als bar oder verrechnet erfasst und lief nicht über das Konto. Korrigiere zuerst den Zahlungsweg.")
	case strings.TrimSpace(bookingID) == "":
		return zero, errors.New("Bankumsatz nicht gefunden.")
	}
	var snapshot struct {
		ID   string
		Data struct {
			Amount   int64
			Currency string
		}
	}
	if json.Unmarshal(booking, &snapshot) != nil || snapshot.ID != bookingID || snapshot.Data.Amount == 0 {
		return zero, errors.New("Bankumsatz nicht gefunden.")
	}
	if snapshot.Data.Currency != p.Currency {
		return zero, errors.New("Die Währungen stimmen nicht überein.")
	}
	if err = bookingFree(tx, bookingID); err != nil {
		return zero, err
	}
	scale, err := model.CurrencyScale(p.Currency)
	if err != nil {
		return zero, err
	}
	credit, err := creditDocument(tx, p.Direction, p.InvoiceID)
	if err != nil {
		return zero, err
	}
	amount, err := decimal.NewFromString(p.Amount)
	if err != nil {
		return zero, err
	}
	total := decimal.NewFromInt(snapshot.Data.Amount).Shift(-scale)
	used, err := bookingIncome(tx, bookingID)
	if err != nil {
		return zero, err
	}
	for _, old := range payments {
		if old.BookingID == bookingID && old.RevokedAt == "" {
			if old.InvoiceID == p.InvoiceID && old.Direction == p.Direction {
				return zero, errors.New("Dieser Bankumsatz ist dieser Rechnung bereits zugeordnet. Hebe zuerst die Zuordnung auf.")
			}
			used = used.Add(UsedOfBooking(old, total))
		}
	}
	moved := amount.Mul(MoneySign(p.Direction, credit))
	if moved.Sign() != total.Sign() || used.Add(moved).Abs().GreaterThan(total.Abs()) {
		return zero, errors.New("Der Bankumsatz passt nicht zu dieser Zahlung: Richtung oder Betrag weichen ab, oder er ist schon anders verteilt.")
	}
	linked := p
	linked.BookingID, linked.Booking = bookingID, booking
	if linked.Method == "" {
		linked.Method = model.PaymentNonCash
	}
	// A credit note settles by the sign of its booking; the link must not
	// turn what the payment settles around.
	if !settling(linked, credit).Equal(settling(p, credit)) {
		return zero, errors.New("Der Bankumsatz passt nicht zu dieser Zahlung: Richtung oder Betrag weichen ab, oder er ist schon anders verteilt.")
	}
	payments[at] = linked
	if err = s.writePayments(tx, payments); err != nil {
		return zero, err
	}
	return linked, tx.Commit()
}
