package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// BankAccountRemoval records that an account and its bookings left the app,
// so the removal stays traceable.
type BankAccountRemoval struct {
	At        string `json:"at"`
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
	IBAN      string `json:"iban"`
	// Source is "bank" for a retrieved account and "csv" for an imported one.
	Source   string `json:"source"`
	Bookings int    `json:"bookings"`
	From     string `json:"from"`
	To       string `json:"to"`
}

const bankAccountRemovalPrefix = "bank-account-removal:"

func (s *Store) RecordBankAccountRemoval(r BankAccountRemoval) error {
	r.At = now()
	return s.writeSetting(bankAccountRemovalPrefix+newID("evt"), r)
}

// BankAccountRemovals lists the removals, oldest first.
func (s *Store) BankAccountRemovals() ([]BankAccountRemoval, error) {
	out := []BankAccountRemoval{}
	rows, err := s.db.Query("SELECT value FROM settings WHERE key LIKE ?", bankAccountRemovalPrefix+"%")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var r BankAccountRemoval
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		if err = json.Unmarshal(raw, &r); err != nil {
			return out, err
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out, rows.Err()
}

// BookingsInUse counts what still builds on the given bank bookings: payments
// that are assigned to an invoice and not revoked, expenses linked to one and
// incomes recorded for one.
func (s *Store) BookingsInUse(ids map[string]bool) (payments, expenses, incomes int, err error) {
	all, err := readPayments(s.db)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, p := range all {
		if p.BookingID != "" && p.RevokedAt == "" && ids[p.BookingID] {
			payments++
		}
	}
	linked, err := s.ActiveExpenses()
	if err != nil {
		return 0, 0, 0, err
	}
	for _, e := range linked {
		if e.BookingID != "" && ids[e.BookingID] {
			expenses++
		}
	}
	recorded, err := s.ActiveIncomes()
	if err != nil {
		return 0, 0, 0, err
	}
	for _, x := range recorded {
		if ids[x.BookingID] {
			incomes++
		}
	}
	return payments, expenses, incomes, nil
}

// RemoveBankBooking stores the bank data without one imported booking and
// notes the removal with its content in the change log, both at once. A
// booking that a payment or a receipt builds on stays.
func (s *Store) RemoveBankBooking(id, label, reason string, booking, rest json.RawMessage) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("Gib einen Grund an, z. B. „doppelt importiert“.")
	}
	if len(reason) > 2000 {
		return errors.New("Der Grund darf höchstens 2000 Zeichen enthalten.")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	payments, err := readPayments(tx)
	if err != nil {
		return err
	}
	for _, p := range payments {
		if p.BookingID == id && p.RevokedAt == "" {
			return errors.New("Dieser Umsatz ist einer Rechnung zugeordnet. Hebe die Zuordnung zuerst auf.")
		}
	}
	expenses, err := readExpenses(tx)
	if err != nil {
		return err
	}
	for _, e := range expenses {
		if e.BookingID == id && e.CancelledAt == "" {
			return fmt.Errorf("Zu diesem Umsatz ist der Beleg %s erfasst. Storniere ihn zuerst.", e.Number)
		}
	}
	incomes, err := readIncomes(tx)
	if err != nil {
		return err
	}
	for _, x := range incomes {
		if x.BookingID == id && x.CancelledAt == "" {
			return fmt.Errorf("Zu diesem Umsatz ist die Einnahme %s erfasst. Storniere sie zuerst.", x.Number)
		}
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "payment-bank-v1", []byte(rest)); err != nil {
		return err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditDeleted, Object: AuditBooking, ObjectID: id, Label: label, Reason: strings.TrimSpace(reason), Before: string(booking), Sum: auditGone}); err != nil {
		return err
	}
	return tx.Commit()
}
