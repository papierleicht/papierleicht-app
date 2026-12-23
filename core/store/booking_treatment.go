package store

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

// TreatmentSplit is the kind of a booking the user split on several kinds,
// e.g. a debit of the tax office that collects Einkommensteuer and
// Umsatzsteuer at once. Its Parts say how.
const TreatmentSplit = "split"

// MaxTreatmentParts bounds the parts of a split booking.
const MaxTreatmentParts = 12

type BookingTreatment struct {
	BookingID string `json:"bookingId"`
	Kind      string `json:"kind"`
	Note      string `json:"note"`
	// TaxYear is the year a payment of Einkommen- or Gewerbesteuer is for,
	// when the user said so; 0 leaves it to the purpose and the booking date.
	// For Umsatzsteuer ("vat") it is the year the payment counts for in the
	// EÜR, when the user decided it (a Lastschrift after 10 January).
	TaxYear int `json:"taxYear,omitempty"`
	// Parts are the shares of a split booking (Kind TreatmentSplit), else
	// empty.
	Parts []TreatmentPart `json:"parts,omitempty"`
	At    string          `json:"at"`
}

// TreatmentPart is one share of a split booking. Amount is positive, in
// euros with at most two decimals; it carries the sign of the booking.
// TaxYear says which year a share of Einkommen- or Gewerbesteuer is for, and
// for Umsatzsteuer the EÜR year the user chose (0: by the 10-Tage-Regel).
type TreatmentPart struct {
	Kind    string `json:"kind"`
	Amount  string `json:"amount"`
	TaxYear int    `json:"taxYear,omitempty"`
}

// treatmentKind reports a kind a booking or a part of it can be classified as.
func treatmentKind(kind string) bool {
	switch kind {
	case "reserve", "transfer", "private", "tax", "vat", "tradetax", "loan", "passthrough", "other":
		return true
	}
	return false
}

// TaxYearKind reports a kind whose payments are for a tax year.
func TaxYearKind(kind string) bool { return kind == "tax" || kind == "tradetax" }

// keepsYear reports a kind that may carry a year the user chose.
func keepsYear(kind string) bool { return TaxYearKind(kind) || kind == "vat" }

// checkParts validates the parts of a split booking on their own; whether
// they add up to the booking is for the caller, who knows its amount.
func checkParts(parts []TreatmentPart) error {
	if len(parts) < 2 || len(parts) > MaxTreatmentParts {
		return errors.New("Teile den Bankumsatz in 2 bis 12 Teile auf.")
	}
	for i := range parts {
		p := &parts[i]
		if !treatmentKind(p.Kind) {
			return errors.New("Wähle für jeden Teil eine gültige Einordnung aus.")
		}
		amount, err := decimal.NewFromString(strings.TrimSpace(p.Amount))
		if err != nil || !amount.IsPositive() || !amount.Equal(amount.Round(2)) {
			return errors.New("Gib für jeden Teil einen Betrag über 0 € mit höchstens zwei Nachkommastellen an.")
		}
		p.Amount = amount.StringFixed(2)
		switch {
		case p.Kind == "vat" && p.TaxYear == 0:
		case !keepsYear(p.Kind):
			p.TaxYear = 0
		case p.TaxYear < 2000 || p.TaxYear > 2100:
			return errors.New("Wähle für jeden Steuerteil ein gültiges Steuerjahr.")
		}
	}
	return nil
}

// BookingTreatments includes restored entries (empty Kind), so that restoring a
// booking requires manual review instead of triggering automatic allocation.
func (s *Store) BookingTreatments() ([]BookingTreatment, error) {
	out := []BookingTreatment{}
	rows, err := s.db.Query("SELECT value FROM settings WHERE key LIKE 'booking-treatment:%'")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var t BookingTreatment
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		if err = json.Unmarshal(raw, &t); err != nil {
			return out, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) SaveBookingTreatment(t BookingTreatment) error {
	switch {
	case t.Kind == TreatmentSplit:
		if err := checkParts(t.Parts); err != nil {
			return err
		}
	case t.Kind != "" && !treatmentKind(t.Kind):
		return errors.New("Wähle eine gültige Einordnung aus.")
	default:
		t.Parts = nil
	}
	if len(t.Note) > 2000 || strings.TrimSpace(t.BookingID) == "" {
		return errors.New("Gib den Umsatz und eine gültige Notiz an.")
	}
	if !keepsYear(t.Kind) {
		t.TaxYear = 0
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
		if p.BookingID == t.BookingID && p.RevokedAt == "" {
			return errors.New("Hebe zuerst die Rechnungszuordnung dieses Umsatzes auf.")
		}
	}
	used, err := bookingIncome(tx, t.BookingID)
	if err != nil {
		return err
	}
	if !used.IsZero() {
		return errors.New("Zu diesem Umsatz ist eine Einnahme erfasst. Storniere sie zuerst.")
	}
	if t.Kind != "" {
		if err = bookingWithoutExpense(tx, t.BookingID); err != nil {
			return err
		}
	}
	t.At = now()
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "booking-treatment:"+t.BookingID, raw); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?)", "booking-treatment-history:"+newID("evt"), raw); err != nil {
		return err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditBooking, ObjectID: t.BookingID, Label: "Einordnung eines Bankumsatzes", Reason: t.Note, After: string(raw), Sum: jsonSum(raw)}); err != nil {
		return err
	}
	return tx.Commit()
}
