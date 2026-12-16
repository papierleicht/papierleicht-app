package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// RemoveBankAccount deletes an account and all its bookings from this app, be
// it a retrieved account or one known only from CSV imports. The bank's own
// data is untouched. Bookings still assigned to an invoice or linked to an
// expense keep the account in place: those assignments are records of their
// own and are revoked first. The removal is logged.
//
//wails:ignore
func (s *InvoiceService) RemoveBankAccount(accountID string) (model.RemovedBankAccount, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	s.paymentMu.Lock()
	defer s.paymentMu.Unlock()
	removed := model.RemovedBankAccount{}
	if accountID == "" {
		return removed, model.ErrBankAccountNotFound
	}
	rows, err := s.paymentBookings()
	if err != nil {
		return removed, err
	}
	ids := map[string]bool{}
	keep := rows[:0:0]
	source := "csv"
	for _, b := range rows {
		if b.AccountID != accountID {
			keep = append(keep, b)
			continue
		}
		ids[b.ID] = true
		if b.Source == "bank" {
			source = "bank"
		}
	}
	payments, expenses, incomes, err := s.store.BookingsInUse(ids)
	if err != nil {
		return removed, err
	}
	if payments > 0 || expenses > 0 || incomes > 0 {
		return removed, fmt.Errorf("Dieses Konto hat noch %s. Hebe sie zuerst auf, dann lässt sich das Konto entfernen.", inUse(payments, expenses, incomes))
	}
	// The snapshot goes first: a failure below only brings the rows back
	// from the bank data, while the other order would leave orphans.
	snapshot, err := json.Marshal(keep)
	if err != nil {
		return removed, err
	}
	if err = s.store.SavePaymentBankData(snapshot); err != nil {
		return removed, err
	}
	if s.bank != nil {
		removed, err = s.bank.RemoveAccount(accountID)
		if err == nil {
			source = "bank"
		} else if !errors.Is(err, model.ErrBankAccountNotFound) {
			return removed, err
		}
	}
	if source == "csv" {
		if len(ids) == 0 {
			return removed, model.ErrBankAccountNotFound
		}
		name := accountID
		if labels, e := s.store.CSVAccountLabels(); e == nil && labels[accountID] != "" {
			name = labels[accountID]
		}
		removed = model.RemovedBankAccount{Name: name, IBAN: accountID, Bookings: len(ids)}
		for _, b := range rows {
			if b.AccountID != accountID {
				continue
			}
			if d := b.Data.BookingDate; removed.From == "" || d < removed.From {
				removed.From = d
			}
			if d := b.Data.BookingDate; d > removed.To {
				removed.To = d
			}
		}
	}
	if err = s.store.RecordBankAccountRemoval(store.BankAccountRemoval{AccountID: accountID, Name: removed.Name, IBAN: removed.IBAN, Source: source, Bookings: removed.Bookings, From: removed.From, To: removed.To}); err != nil {
		return removed, err
	}
	// A name would otherwise come back with the next import of the same IBAN.
	return removed, s.store.SetCSVAccountLabel(accountID, "")
}

// CSVAccountLabels names the accounts known only from CSV imports, by IBAN.
//
//wails:ignore
func (s *InvoiceService) CSVAccountLabels() (map[string]string, error) {
	return s.store.CSVAccountLabels()
}

// SetCSVAccountLabel names an account known only from CSV imports; an empty
// label removes the name.
//
//wails:ignore
func (s *InvoiceService) SetCSVAccountLabel(accountID, label string) error {
	label, err := model.NormalizeBankAccountLabel(label)
	if err != nil {
		return err
	}
	s.paymentMu.Lock()
	defer s.paymentMu.Unlock()
	rows, err := s.paymentBookings()
	if err != nil {
		return err
	}
	for _, b := range rows {
		if b.AccountID == accountID && b.Source == "csv" {
			return s.store.SetCSVAccountLabel(accountID, label)
		}
	}
	return model.ErrBankAccountNotFound
}

// inUse names what keeps bookings in use, e.g. "2 Zuordnungen zu Rechnungen".
func inUse(payments, expenses, incomes int) string {
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	parts := []string{}
	if payments > 0 {
		parts = append(parts, plural(payments, "Zuordnung", "Zuordnungen")+" zu Rechnungen")
	}
	if expenses > 0 {
		parts = append(parts, plural(expenses, "Verknüpfung", "Verknüpfungen")+" mit Ausgaben")
	}
	if incomes > 0 {
		parts = append(parts, plural(incomes, "erfasste Einnahme", "erfasste Einnahmen"))
	}
	if len(parts) > 2 {
		parts = []string{strings.Join(parts[:len(parts)-1], ", "), parts[len(parts)-1]}
	}
	return strings.Join(parts, " und ")
}

// RemovePaymentBooking takes one booking imported from a CSV file out of the
// app, for example a line imported twice. Bookings retrieved by FinTS come
// back with the next retrieval and stay; so do bookings that a payment or a
// receipt builds on. The change log keeps what was removed and why.
func (s *InvoiceService) RemovePaymentBooking(id, reason string) error {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	s.paymentMu.Lock()
	defer s.paymentMu.Unlock()
	rows, err := s.paymentBookings()
	if err != nil {
		return err
	}
	keep := rows[:0:0]
	var gone *PaymentBooking
	for i, b := range rows {
		if b.ID != id {
			keep = append(keep, b)
			continue
		}
		gone = &rows[i]
	}
	switch {
	case gone == nil:
		return errors.New("Der Bankumsatz wurde nicht gefunden.")
	case gone.Source != "csv":
		return errors.New("Per FinTS abgerufene Bankumsätze kommen von deiner Bank und lassen sich nicht einzeln entfernen. Blende den Bankumsatz stattdessen aus.")
	}
	booking, err := json.Marshal(gone)
	if err != nil {
		return err
	}
	rest, err := json.Marshal(keep)
	if err != nil {
		return err
	}
	label := strings.TrimSpace(fmt.Sprintf("Bankumsatz %s %s %s", gone.Data.BookingDate, bookingAmount(*gone), gone.Data.CounterpartyName))
	return s.store.RemoveBankBooking(id, label, reason, booking, rest)
}

// bookingAmount writes the amount of a booking for the change log.
func bookingAmount(b PaymentBooking) string {
	scale, err := model.CurrencyScale(b.Data.Currency)
	if err != nil {
		return ""
	}
	return decimal.NewFromInt(b.Data.Amount).Shift(-scale).StringFixed(scale) + " " + b.Data.Currency
}
