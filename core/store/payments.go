package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// Payment entries are immutable. Revocation records a reason and timestamp;
// corrections are new entries. Bank snapshots travel with the ordinary backup.
type Payment struct {
	ID        string          `json:"id"`
	InvoiceID string          `json:"invoiceId"`
	Direction string          `json:"direction"`
	Amount    string          `json:"amount"`
	Currency  string          `json:"currency"`
	Date      string          `json:"date"`
	Source    string          `json:"source"`
	BookingID string          `json:"bookingId"`
	Booking   json.RawMessage `json:"booking,omitempty"`
	Reason    string          `json:"reason"`
	// Reduction marks a refund the customer no longer owes, as the user decided.
	Reduction bool `json:"reduction,omitempty"`
	// Method is model.PaymentCash, model.PaymentNonCash or
	// model.PaymentOffset. Entries from
	// before the field existed have none; PaymentCash answers for them. It
	// is left out of the JSON when empty, so their audit hashes stay valid.
	Method           string `json:"method,omitempty"`
	CreatedAt        string `json:"createdAt"`
	RevokedAt        string `json:"revokedAt"`
	RevocationReason string `json:"revocationReason"`
}
type PaymentBalance struct {
	Installments    bool   `json:"installments"`
	NextDate        string `json:"nextDate"`
	NextAmount      string `json:"nextAmount"`
	OverdueAmount   string `json:"overdueAmount"`
	PlanNeedsReview bool   `json:"planNeedsReview"`
	ID              string `json:"id"`
	Direction       string `json:"direction"`
	Number          string `json:"number"`
	Partner         string `json:"partner"`
	IBAN            string `json:"iban"`
	Currency        string `json:"currency"`
	DueDate         string `json:"dueDate"`
	Gross           string `json:"gross"`
	Paid            string `json:"paid"`
	Remaining       string `json:"remaining"`
	Overpaid        string `json:"overpaid"`
	State           string `json:"state"`
	// Credit marks a credit note; its remaining amount is owed to the customer,
	// or by the supplier for a received one.
	Credit bool `json:"credit"`
	// Credited is the part settled between an invoice and its credit notes.
	Credited string `json:"credited,omitempty"`
	// Adjusted is the part settled without money: a Skonto or a write-off.
	// WrittenOff is the part of it given up as uncollectable.
	Adjusted   string `json:"adjusted,omitempty"`
	WrittenOff string `json:"writtenOff,omitempty"`
	// AwaitingCredit is the refunded part of Remaining that no credit note covers yet.
	AwaitingCredit string `json:"awaitingCredit,omitempty"`
	// MeansCode is the payment means the invoice names (BT-81), if known.
	MeansCode string `json:"meansCode,omitempty"`
	// AbsorbedBy names the final or remainder invoice that took over an advance
	// invoice. What is still unpaid on the advance is part of that invoice.
	AbsorbedBy   string `json:"absorbedBy,omitempty"`
	AbsorbedByID string `json:"absorbedById,omitempty"`
	// CorrectsNumber is the invoice a credit note refers to, as it names it.
	CorrectsNumber string `json:"correctsNumber,omitempty"`
	// ReplacesNumber is the faulty invoice an invoice replaces ("Fehler
	// beheben"); what was paid on that one counts for this one.
	ReplacesNumber string `json:"replacesNumber,omitempty"`
	corrects       string
	// replaces says the credit note cancels a faulty invoice for a new one.
	replaces bool
	// setOff: a credit note set off against an unpaid invoice from outside the app.
	setOff bool
}

// StateAwaitingCredit is an invoice whose whole rest was refunded as a reduction.
const StateAwaitingCredit = "gutschrift-offen"

// StateWrittenOff is an invoice whose rest was given up as uncollectable.
const StateWrittenOff = "ausgebucht"

// IsAdjustment tells a ledger entry that settles an invoice without money: a
// Skonto or a write-off. Such entries stay out of every list of payments.
func IsAdjustment(p Payment) bool {
	return p.Method == model.PaymentDiscount || p.Method == model.PaymentWriteOff
}

// Collectable is what the customer still owes: refunds waiting for a credit
// note are not asked for again.
func (b PaymentBalance) Collectable() decimal.Decimal {
	remaining, _ := decimal.NewFromString(b.Remaining)
	awaiting, _ := decimal.NewFromString(b.AwaitingCredit)
	return remaining.Sub(awaiting)
}

// MoneySign is the sign of the money that settles an invoice: 1 if it comes
// in, -1 if it goes out. Credit notes turn the direction around.
func MoneySign(direction string, credit bool) decimal.Decimal {
	if (direction == "outgoing") != credit {
		return decimal.NewFromInt(1)
	}
	return decimal.NewFromInt(-1)
}

// bookedAmount is the signed amount of the bank booking a payment came from,
// in minor units; zero without one.
func bookedAmount(p Payment) int64 {
	var snapshot struct{ Data struct{ Amount int64 } }
	if p.BookingID == "" || len(p.Booking) == 0 || json.Unmarshal(p.Booking, &snapshot) != nil {
		return 0
	}
	return snapshot.Data.Amount
}

// UsedOfBooking is the part of its booking a payment takes, with the sign of
// the booking. The amount of the payment itself says what it settles.
func UsedOfBooking(p Payment, booking decimal.Decimal) decimal.Decimal {
	amount, _ := decimal.NewFromString(p.Amount)
	if booking.IsNegative() {
		return amount.Abs().Neg()
	}
	return amount.Abs()
}

// settling is what a payment settles of its invoice. The booking decides the
// sign: up to version 1.3 a bank payment of a credit note was recorded with the
// sign of the booking. Such entries stay in the ledger and count correctly here.
func settling(p Payment, credit bool) decimal.Decimal {
	amount, _ := decimal.NewFromString(p.Amount)
	booked := bookedAmount(p)
	if !credit || booked == 0 {
		return amount
	}
	return amount.Abs().Mul(decimal.NewFromInt(booked)).Div(decimal.NewFromInt(booked).Abs()).Mul(MoneySign(p.Direction, credit))
}

// settlingPayments returns the ledger with every amount as settling counts it.
func settlingPayments(q rowQuerier, payments []Payment) ([]Payment, error) {
	out := append([]Payment{}, payments...)
	for i, p := range out {
		if bookedAmount(p) == 0 {
			continue
		}
		credit, err := creditDocument(q, p.Direction, p.InvoiceID)
		if err != nil {
			return nil, err
		}
		if scale, err := model.CurrencyScale(p.Currency); credit && err == nil {
			out[i].Amount = settling(p, credit).StringFixed(scale)
		}
	}
	return out, nil
}

// PaymentCredit answers whether an invoice is a credit note.
func (s *Store) PaymentCredit(direction, id string) (bool, error) {
	return creditDocument(s.db, direction, id)
}

type PaymentOverview struct {
	Invoices []PaymentBalance `json:"invoices"`
	Payments []Payment        `json:"payments"`
	// Adjustments are the Skonto and write-off entries, kept apart because
	// they are no money received.
	Adjustments []Payment `json:"adjustments"`
	// Methods says for each payment ID whether it was cash (PaymentCash).
	Methods map[string]PaymentMethod `json:"methods"`
}

// PaymentMethod is how a payment was made, as PaymentCash works it out.
type PaymentMethod struct {
	Cash bool `json:"cash"`
	// Offset marks a payment settled by offset (model.PaymentOffset): no
	// money moved, neither cash nor through an account.
	Offset bool `json:"offset"`
	// Derived is set when the payment records no method of its own.
	Derived bool `json:"derived"`
}

// PaymentCash answers whether a payment was made in cash. It is the one
// place that decides it. A method the payment records wins. Entries from
// before payments had a method count as cash when they were entered by hand
// for an invoice whose payment means is cash (meansCode "10"); everything
// else counts as not cash. A payment settled by offset is never cash.
// derived reports that no method was recorded.
func PaymentCash(p Payment, meansCode string) (cash, derived bool) {
	switch p.Method {
	case model.PaymentCash:
		return true, false
	case model.PaymentNonCash, model.PaymentOffset, model.PaymentDiscount, model.PaymentWriteOff:
		return false, false
	}
	return p.Source == "manual" && meansCode == model.MeansCash, true
}

// defaultMethod is the method a new payment gets when nobody chose one:
// bank, CSV and shop payments are not cash; one entered by hand follows the
// payment means of the invoice.
func defaultMethod(source, meansCode string) string {
	if source == "manual" && meansCode == model.MeansCash {
		return model.PaymentCash
	}
	return model.PaymentNonCash
}

func meansKey(direction, id string) string { return direction + "\x00" + id }

// invoiceMeans reads the payment means of one invoice: what the issued
// invoice names, or what a received one named when it was read.
func invoiceMeans(q rowQuerier, direction, id string) (string, error) {
	var means string
	var err error
	switch direction {
	case "outgoing":
		var own, issuer string
		var snapshot int
		err = q.QueryRow(`SELECT COALESCE(json_extract(data,'$.paymentMeansCode'),''),COALESCE(json_extract(data,'$.issuerSnapshot.paymentMeansCode'),''),COALESCE(json_type(data,'$.issuerSnapshot'),'null')<>'null' FROM invoices WHERE id=?`, id).Scan(&own, &issuer, &snapshot)
		means = issuedMeans(own, issuer, snapshot == 1)
	case "incoming":
		err = q.QueryRow(`SELECT COALESCE(json_extract(data,'$.inspection.paymentMeansCode'),'') FROM received_invoices WHERE id=?`, id).Scan(&means)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return means, err
}

// issuedMeans is the payment means an issued invoice states, as
// model.PaymentCode chose it when the invoice was issued. Without the issuer
// snapshot the company default of that day is unknown.
func issuedMeans(own, issuer string, snapshot bool) string {
	switch {
	case own != "":
		return own
	case !snapshot:
		return ""
	case issuer != "":
		return issuer
	}
	return "58"
}

// paymentMeans reads the payment means of every invoice with payments.
func paymentMeans(q rowQuerier, payments []Payment) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range payments {
		key := meansKey(p.Direction, p.InvoiceID)
		if _, done := out[key]; done {
			continue
		}
		means, err := invoiceMeans(q, p.Direction, p.InvoiceID)
		if err != nil {
			return nil, err
		}
		out[key] = means
	}
	return out, nil
}

// paymentMethods applies PaymentCash to each payment.
func paymentMethods(q rowQuerier, payments []Payment) (map[string]PaymentMethod, error) {
	means, err := paymentMeans(q, payments)
	if err != nil {
		return nil, err
	}
	out := make(map[string]PaymentMethod, len(payments))
	for _, p := range payments {
		cash, derived := PaymentCash(p, means[meansKey(p.Direction, p.InvoiceID)])
		out[p.ID] = PaymentMethod{Cash: cash, Offset: p.Method == model.PaymentOffset, Derived: derived}
	}
	return out, nil
}

const paymentKey = "payment-ledger-v1"

func paymentLabel(p Payment) string {
	switch p.Method {
	case model.PaymentDiscount:
		return fmt.Sprintf("Skonto %s %s vom %s", p.Amount, p.Currency, germanDay(p.Date))
	case model.PaymentWriteOff:
		return fmt.Sprintf("Ausbuchung %s %s vom %s", p.Amount, p.Currency, germanDay(p.Date))
	}
	return fmt.Sprintf("Zahlung %s %s vom %s", p.Amount, p.Currency, germanDay(p.Date))
}

func readPayments(q interface{ QueryRow(string, ...any) *sql.Row }) ([]Payment, error) {
	out := []Payment{}
	var raw []byte
	err := q.QueryRow("SELECT value FROM settings WHERE key=?", paymentKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

// Each change also appends an immutable follow-up entry. The ledger's revocation
// fields are a convenient projection; the original and correction remain in audit.
type paymentEvent struct {
	ID      string  `json:"id"`
	Action  string  `json:"action"`
	At      string  `json:"at"`
	Reason  string  `json:"reason"`
	Payment Payment `json:"payment"`
}

func (s *Store) writePayments(tx *sql.Tx, payments []Payment) error {
	old, err := readPayments(tx)
	if err != nil {
		return err
	}
	known := map[string]Payment{}
	for _, p := range old {
		known[p.ID] = p
	}
	events := []paymentEvent{}
	var recorded, revoked []Payment
	var eventRaw []byte
	err = tx.QueryRow("SELECT value FROM settings WHERE key='payment-events-v1'").Scan(&eventRaw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if err = json.Unmarshal(eventRaw, &events); err != nil {
			return err
		}
	}
	for _, p := range payments {
		prior, exists := known[p.ID]
		if !exists {
			recorded = append(recorded, p)
			events = append(events, paymentEvent{ID: newID("evt"), Action: "recorded", At: p.CreatedAt, Reason: p.Reason, Payment: p})
			if err = s.logChange(tx, AuditEntry{Action: AuditRecorded, Object: AuditPayment, ObjectID: p.ID, Label: paymentLabel(p), Reason: p.Reason, After: stateJSON(p), Sum: paymentSum(p)}); err != nil {
				return err
			}
		}
		if exists && prior.BookingID == "" && p.BookingID != "" {
			at := now()
			events = append(events, paymentEvent{ID: newID("evt"), Action: "linked", At: at, Reason: LinkReason, Payment: p})
			if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditPayment, ObjectID: p.ID, Label: paymentLabel(p), Reason: LinkReason, Before: stateJSON(prior), After: stateJSON(p), Sum: paymentSum(p)}); err != nil {
				return err
			}
		}
		if p.RevokedAt != "" && prior.RevokedAt == "" {
			revoked = append(revoked, p)
			events = append(events, paymentEvent{ID: newID("evt"), Action: "revoked", At: p.RevokedAt, Reason: p.RevocationReason, Payment: p})
			if err = s.logChange(tx, AuditEntry{Action: AuditRevoked, Object: AuditPayment, ObjectID: p.ID, Label: paymentLabel(p), Reason: p.RevocationReason, Before: stateJSON(prior), After: stateJSON(p), Sum: paymentSum(p)}); err != nil {
				return err
			}
		}
	}
	eventRaw, err = json.Marshal(events)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES('payment-events-v1',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", eventRaw); err != nil {
		return err
	}
	raw, err := json.Marshal(payments)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", paymentKey, raw); err != nil {
		return err
	}
	return s.emitPayments(tx, recorded, revoked)
}

func paymentTarget(q rowQuerier, direction, id string) (PaymentBalance, error) {
	b := PaymentBalance{ID: id, Direction: direction}
	var raw []byte
	if direction == "outgoing" {
		var status string
		err := q.QueryRow("SELECT number,customer_name,gross,status,data FROM invoices WHERE id=?", id).Scan(&b.Number, &b.Partner, &b.Gross, &status, &raw)
		if err != nil {
			return b, err
		}
		if status == "draft" {
			return b, errors.New("Entwürfe können keine Zahlungen erhalten.")
		}
		var v struct {
			Kind, Currency, DueDate string
			CorrectsInvoiceID       string
			CorrectionPurpose       string
			PrecedingInvoiceNumber  string
			SetOffPreceding         bool
			ReplacesInvoiceID       string
			AdvancePayment          bool
			FinalBilling            *model.FinalBilling
			Customer                struct{ IBAN string }
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return b, err
		}
		b.Currency = v.Currency
		b.DueDate = v.DueDate
		b.IBAN = v.Customer.IBAN
		b.Credit = v.Kind == "credit-note"
		b.corrects = v.CorrectsInvoiceID
		b.replaces = v.CorrectionPurpose == model.PurposeReplace
		b.setOff = v.SetOffPreceding && v.CorrectsInvoiceID == ""
		if b.Credit {
			b.CorrectsNumber = v.PrecedingInvoiceNumber
		} else if v.ReplacesInvoiceID != "" {
			b.ReplacesNumber = v.PrecedingInvoiceNumber
		}
		// A final invoice owes what is left after the advances it deducts. An
		// advance a later invoice took over stands at what it had received then:
		// the rest of it is part of that invoice.
		b.Gross = finalTarget(b.Gross, v.FinalBilling)
		if v.AdvancePayment {
			taken, err := absorbingInvoices(q, id, "")
			if err != nil {
				return b, err
			}
			if len(taken) > 0 {
				b.AbsorbedBy, b.AbsorbedByID = taken[0].Number, taken[0].ID
				if taken[0].Advance.Amount != "" {
					b.Gross = taken[0].Advance.Amount
				}
			}
		}
	} else if direction == "incoming" {
		err := q.QueryRow("SELECT data FROM received_invoices WHERE id=?", id).Scan(&raw)
		if err != nil {
			return b, err
		}
		var v struct {
			Status     string
			Inspection struct {
				InvoiceNumber, SellerName, Currency, DueDate, IBAN string
				DocumentType                                       int
				Totals                                             struct{ Gross, Due string }
				PrecedingInvoices                                  []model.PrecedingInvoice
			}
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return b, err
		}
		if v.Status == "misimport" {
			return b, errors.New("Fehlimporte können nicht zugeordnet werden.")
		}
		b.Credit = v.Inspection.DocumentType == 381
		if b.Credit && len(v.Inspection.PrecedingInvoices) > 0 {
			b.CorrectsNumber = v.Inspection.PrecedingInvoices[0].Number
		}
		b.DueDate = v.Inspection.DueDate
		b.IBAN = v.Inspection.IBAN
		b.Number = v.Inspection.InvoiceNumber
		b.Partner = v.Inspection.SellerName
		b.Currency = v.Inspection.Currency
		b.Gross = v.Inspection.Totals.Gross
		// A final invoice deducts earlier payments (BT-113). What is left to settle
		// is the amount due (BT-115), not the gross total.
		if due := v.Inspection.Totals.Due; due != "" && b.Gross != "" {
			if _, parseErr := decimal.NewFromString(due); parseErr == nil {
				b.Gross = due
			}
		}
	} else {
		return b, errors.New("Ungültige Rechnungsart.")
	}
	if b.Currency == "" {
		b.Currency = "EUR"
	}
	return b, nil
}
func balance(b PaymentBalance, payments []Payment) PaymentBalance {
	scale, _ := model.CurrencyScale(b.Currency)
	gross, _ := decimal.NewFromString(b.Gross)
	paid, reduced := decimal.Zero, decimal.Zero
	adjusted, writtenOff := decimal.Zero, decimal.Zero
	for _, p := range payments {
		if p.InvoiceID == b.ID && p.Direction == b.Direction && p.RevokedAt == "" {
			if IsAdjustment(p) {
				amount, _ := decimal.NewFromString(p.Amount)
				adjusted = adjusted.Add(amount)
				if p.Method == model.PaymentWriteOff {
					writtenOff = writtenOff.Add(amount)
				}
				continue
			}
			v := settling(p, b.Credit)
			paid = paid.Add(v)
			if p.Reduction {
				reduced = reduced.Sub(v)
			}
		}
	}
	credited, _ := decimal.NewFromString(b.Credited)
	remaining := gross.Sub(paid).Sub(credited).Sub(adjusted)
	b.Paid = paid.StringFixed(scale)
	b.Adjusted, b.WrittenOff = "", ""
	if adjusted.IsPositive() {
		b.Adjusted = adjusted.StringFixed(scale)
	}
	if writtenOff.IsPositive() {
		b.WrittenOff = writtenOff.StringFixed(scale)
	}
	b.Remaining = decimal.Max(remaining, decimal.Zero).StringFixed(scale)
	b.Overpaid = decimal.Max(remaining.Neg(), decimal.Zero).StringFixed(scale)
	b.AwaitingCredit = ""
	awaiting := decimal.Min(reduced, decimal.Max(remaining, decimal.Zero))
	if awaiting.IsPositive() {
		b.AwaitingCredit = awaiting.StringFixed(scale)
	}
	collectable := remaining.Sub(awaiting)
	b.State = "offen"
	if remaining.LessThanOrEqual(decimal.Zero) {
		b.State = "bezahlt"
		if credited.IsPositive() {
			b.State = "verrechnet"
		}
		if writtenOff.IsPositive() {
			b.State = StateWrittenOff
		}
	} else if !collectable.IsPositive() {
		b.State = StateAwaitingCredit
	} else if paid.IsPositive() {
		b.State = "teilbezahlt"
	}
	if collectable.IsPositive() && b.DueDate != "" && b.DueDate < time.Now().Format(time.DateOnly) {
		b.State = "überfällig"
	}
	return b
}

// creditSettlements nets issued credit notes against the invoices they correct,
// oldest first. Both sides are settled by the same amount; what a credit note
// exceeds the open invoice by stays open as money owed to the customer.
func creditSettlements(q rowQuerier, payments []Payment) (map[string]decimal.Decimal, error) {
	rows, err := q.Query("SELECT id FROM invoices WHERE status<>'draft' AND (CAST(data AS TEXT) LIKE '%\"correctsInvoiceId\"%' OR CAST(data AS TEXT) LIKE '%\"setOffPreceding\":true%') ORDER BY issue_date, number")
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	settled := map[string]decimal.Decimal{}
	for _, id := range ids {
		credit, err := paymentTarget(q, "outgoing", id)
		if err != nil {
			return nil, err
		}
		// The invoice from outside the app is not paid: the whole credit is set
		// off against it, nothing flows back.
		if credit.Credit && credit.setOff {
			if left, _ := decimal.NewFromString(balance(credit, payments).Remaining); left.IsPositive() {
				settled[settleKey(credit)] = settled[settleKey(credit)].Add(left)
			}
			continue
		}
		if !credit.Credit || credit.corrects == "" {
			continue
		}
		original, err := paymentTarget(q, "outgoing", credit.corrects)
		if errors.Is(err, sql.ErrNoRows) || err == nil && original.Currency != credit.Currency {
			continue
		}
		if err != nil {
			return nil, err
		}
		left, _ := decimal.NewFromString(balance(credit, payments).Remaining)
		open, _ := decimal.NewFromString(balance(original, payments).Remaining)
		amount := decimal.Min(left, open.Sub(settled[settleKey(original)]))
		if amount.IsPositive() {
			settled[settleKey(credit)] = settled[settleKey(credit)].Add(amount)
			settled[settleKey(original)] = settled[settleKey(original)].Add(amount)
		}
		// A Stornorechnung of a faulty invoice passes what was paid on it to the
		// invoice that replaces it ("Fehler beheben"): no money flows back.
		if !credit.replaces {
			continue
		}
		rest := left.Sub(decimal.Max(amount, decimal.Zero))
		if !rest.IsPositive() {
			continue
		}
		var replacementID string
		err = q.QueryRow("SELECT id FROM invoices WHERE status<>'draft' AND json_extract(data,'$.replacesInvoiceId')=? ORDER BY created_at LIMIT 1", credit.corrects).Scan(&replacementID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		replacement, err := paymentTarget(q, "outgoing", replacementID)
		if err != nil {
			return nil, err
		}
		if replacement.Currency != credit.Currency {
			continue
		}
		due, _ := decimal.NewFromString(balance(replacement, payments).Remaining)
		if passed := decimal.Min(rest, due.Sub(settled[settleKey(replacement)])); passed.IsPositive() {
			settled[settleKey(credit)] = settled[settleKey(credit)].Add(passed)
			settled[settleKey(replacement)] = settled[settleKey(replacement)].Add(passed)
		}
	}
	return settled, receivedCreditSettlements(q, payments, settled)
}

// settleKey keeps issued and received documents apart in a settlement.
func settleKey(b PaymentBalance) string { return meansKey(b.Direction, b.ID) }

func foldedText(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }

// receivedCreditSettlements nets a supplier's credit notes against the invoice
// of the same supplier they name (BG-3), oldest first, like creditSettlements
// for issued ones. A credit note naming no invoice, or one not received, stays
// open as a refund.
func receivedCreditSettlements(q rowQuerier, payments []Payment, settled map[string]decimal.Decimal) error {
	rows, err := q.Query("SELECT id,data FROM received_invoices WHERE COALESCE(json_extract(data,'$.status'),'active')<>'misimport'")
	if err != nil {
		return err
	}
	type received struct {
		id, supplier, number, date string
		credit                     bool
		preceding                  []model.PrecedingInvoice
	}
	var list []received
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		var v struct {
			Inspection struct {
				InvoiceNumber, SellerName, IssueDate string
				DocumentType                         int
				PrecedingInvoices                    []model.PrecedingInvoice
			}
		}
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		in := v.Inspection
		list = append(list, received{id: id, supplier: foldedText(in.SellerName), number: foldedText(in.InvoiceNumber), date: in.IssueDate, credit: in.DocumentType == 381, preceding: in.PrecedingInvoices})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	originals := map[string][]string{}
	for _, r := range list {
		if !r.credit && r.supplier != "" && r.number != "" {
			key := r.supplier + "\x00" + r.number
			originals[key] = append(originals[key], r.id)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].date != list[j].date {
			return list[i].date < list[j].date
		}
		return list[i].id < list[j].id
	})
	for _, r := range list {
		if !r.credit || r.supplier == "" {
			continue
		}
		var originalID string
		for _, ref := range r.preceding {
			if ids := originals[r.supplier+"\x00"+foldedText(ref.Number)]; len(ids) == 1 && foldedText(ref.Number) != "" {
				originalID = ids[0]
				break
			}
		}
		if originalID == "" {
			continue
		}
		credit, err := paymentTarget(q, "incoming", r.id)
		if err != nil {
			return err
		}
		original, err := paymentTarget(q, "incoming", originalID)
		if err != nil {
			return err
		}
		if original.Currency != credit.Currency {
			continue
		}
		left, _ := decimal.NewFromString(balance(credit, payments).Remaining)
		open, _ := decimal.NewFromString(balance(original, payments).Remaining)
		amount := decimal.Min(left, open.Sub(settled[settleKey(original)]))
		if amount.IsPositive() {
			settled[settleKey(credit)] = settled[settleKey(credit)].Add(amount)
			settled[settleKey(original)] = settled[settleKey(original)].Add(amount)
		}
	}
	return nil
}

// settledBalance is the balance of one invoice after payments and credit notes.
func settledBalance(q rowQuerier, b PaymentBalance, payments []Payment) (PaymentBalance, error) {
	settled, err := creditSettlements(q, payments)
	if err != nil {
		return b, err
	}
	if amount := settled[settleKey(b)]; amount.IsPositive() {
		scale, _ := model.CurrencyScale(b.Currency)
		b.Credited = amount.StringFixed(scale)
	}
	return balance(b, payments), nil
}

func (s *Store) PaymentOverview() (PaymentOverview, error) {
	o := PaymentOverview{Invoices: []PaymentBalance{}}
	var err error
	o.Payments, err = readPayments(s.db)
	if err != nil {
		return o, err
	}
	if o.Payments, err = settlingPayments(s.db, o.Payments); err != nil {
		return o, err
	}
	if o.Methods, err = paymentMethods(s.db, o.Payments); err != nil {
		return o, err
	}
	rows, err := s.db.Query("SELECT id,'outgoing' FROM invoices WHERE status<>'draft' UNION ALL SELECT id,'incoming' FROM received_invoices WHERE COALESCE(json_extract(data,'$.status'),'active')<>'misimport'")
	if err != nil {
		return o, err
	}
	type target struct{ id, direction string }
	targets := []target{}
	for rows.Next() {
		var t target
		if err = rows.Scan(&t.id, &t.direction); err != nil {
			rows.Close()
			return o, err
		}
		targets = append(targets, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return o, err
	}
	settled, err := creditSettlements(s.db, o.Payments)
	if err != nil {
		return o, err
	}
	for _, t := range targets {
		b, e := paymentTarget(s.db, t.direction, t.id)
		if e != nil {
			return o, e
		}
		if _, e = decimal.NewFromString(b.Gross); e != nil {
			continue
		}
		if amount := settled[settleKey(b)]; amount.IsPositive() {
			scale, _ := model.CurrencyScale(b.Currency)
			b.Credited = amount.StringFixed(scale)
		}
		b = balance(b, o.Payments)
		if b.MeansCode, e = invoiceMeans(s.db, b.Direction, b.ID); e != nil {
			return o, e
		}
		if b.Direction == "outgoing" {
			p, e := readPlan(s.db, b.ID)
			if e != nil {
				return o, e
			}
			b = applyPlan(b, p)
		}
		if b.DueDate == "" || s.scope.Load().covers(b.DueDate) {
			o.Invoices = append(o.Invoices, b)
		}
	}
	scope := s.scope.Load()
	kept := []Payment{}
	o.Adjustments = []Payment{}
	for _, p := range o.Payments {
		switch {
		case scope != nil && !scope.covers(p.Date):
		case IsAdjustment(p):
			o.Adjustments = append(o.Adjustments, p)
			delete(o.Methods, p.ID)
		default:
			kept = append(kept, p)
		}
	}
	o.Payments = kept
	return o, nil
}
func (s *Store) AddPayment(p Payment) (Payment, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	if p, err = s.addPayment(tx, p); err != nil {
		return p, err
	}
	return p, tx.Commit()
}

func (s *Store) addPayment(tx *sql.Tx, p Payment) (Payment, error) {
	if len(p.Amount) > 64 || strings.ContainsAny(p.Amount, "eE") {
		return p, errors.New("Gib einen gültigen Zahlungsbetrag ein.")
	}
	scale, err := model.CurrencyScale(p.Currency)
	if err != nil {
		return p, errors.New("Gib eine gültige ISO-Währung ein.")
	}
	amount, err := decimal.NewFromString(p.Amount)
	if err != nil || amount.IsZero() || !amount.Equal(amount.Round(scale)) || amount.Shift(scale).Abs().GreaterThan(decimal.NewFromInt(9007199254740991)) {
		return p, errors.New("Gib einen gültigen Betrag mit den Nachkommastellen der Währung ein.")
	}
	if _, err = time.Parse(time.DateOnly, p.Date); err != nil {
		return p, errors.New("Das Zahlungsdatum ist ungültig.")
	}
	if p.Reduction && (!amount.IsNegative() || p.Direction != "outgoing") {
		return p, errors.New("Nur eine Erstattung an einen Kunden kann den geschuldeten Betrag mindern.")
	}
	p.Reason = strings.TrimSpace(p.Reason)
	if p.Reason == "" || len(p.Reason) > 2000 {
		return p, errors.New("Gib einen Buchungsgrund an.")
	}

	if p.Source != "manual" && p.Source != "bank" && p.Source != "csv" {
		return p, errors.New("Die Zahlungsquelle ist ungültig.")
	}
	switch {
	case p.Method != "" && p.Method != model.PaymentCash && p.Method != model.PaymentNonCash && p.Method != model.PaymentOffset && !IsAdjustment(p):
		return p, errors.New("Wähle, ob die Zahlung bar, nicht bar oder verrechnet war.")
	case IsAdjustment(p) && (p.Source != "manual" || p.BookingID != "" || len(p.Booking) > 0 || p.Reduction):
		return p, errors.New("Ein Skonto oder eine Ausbuchung gibt es nur ohne Bankumsatz.")
	case IsAdjustment(p) && p.Direction == "incoming" && p.Method != model.PaymentDiscount:
		return p, errors.New("Eine Verbindlichkeit lässt sich nicht ausbuchen. Erfasse ein Skonto, wenn du weniger gezahlt hast.")
	case IsAdjustment(p) && !amount.IsPositive():
		return p, errors.New("Gib einen Betrag über null ein.")
	case p.Source != "manual" && p.Method == model.PaymentCash:
		return p, errors.New("Ein Bankumsatz ist keine Barzahlung.")
	case p.Source != "manual" && p.Method == model.PaymentOffset:
		return p, errors.New("Ein Bankumsatz ist keine Verrechnung.")
	}
	target, err := paymentTarget(tx, p.Direction, p.InvoiceID)
	if err != nil {
		return p, err
	}
	if _, e := decimal.NewFromString(target.Gross); e != nil {
		return p, errors.New("Die Rechnung hat noch keinen auslesbaren Gesamtbetrag.")
	}
	if target.AbsorbedBy != "" && IsAdjustment(p) {
		return p, fmt.Errorf("Die Anzahlungsrechnung %s ist in Rechnung %s enthalten. Ein Skonto oder eine Ausbuchung erfasst du bei dieser Rechnung.", target.Number, target.AbsorbedBy)
	}
	if target.Currency != p.Currency {
		return p, errors.New("Die Währungen stimmen nicht überein.")
	}
	payments, err := readPayments(tx)
	if err != nil {
		return p, err
	}
	if target.AbsorbedBy != "" {
		// The invoice that took the advance over states what had come in on it.
		// A payment that was taken back since can be entered again up to that
		// amount. Whatever was unpaid then is part of that invoice.
		missing, _ := decimal.NewFromString(balance(target, payments).Remaining)
		switch {
		case !missing.IsPositive() || !amount.IsPositive():
			return p, fmt.Errorf("Die Anzahlungsrechnung %s ist in Rechnung %s enthalten. Erfasse die Zahlung bei dieser Rechnung.", target.Number, target.AbsorbedBy)
		case amount.GreaterThan(missing):
			return p, fmt.Errorf("Die Anzahlungsrechnung %s kann noch %s %s aufnehmen. So viel fehlt von dem, was Rechnung %s als erhalten nennt. Was darüber hinausgeht, erfasst du bei dieser Rechnung.", target.Number, germanAmount(missing, scale), p.Currency, target.AbsorbedBy)
		}
	}
	if IsAdjustment(p) {
		if target.Credit {
			return p, errors.New("Für eine Stornorechnung oder Rechnungskorrektur gibt es kein Skonto und keine Ausbuchung.")
		}
		open, err := settledBalance(tx, target, payments)
		if err != nil {
			return p, err
		}
		if left := open.Collectable(); !amount.IsPositive() || amount.GreaterThan(left) {
			return p, errors.New("Der Betrag ist höher als der noch offene Betrag der Rechnung.")
		}
	}
	if p.BookingID != "" {
		if err = bookingFree(tx, p.BookingID); err != nil {
			return p, err
		}
		used, err := bookingIncome(tx, p.BookingID)
		if err != nil {
			return p, err
		}
		total := decimal.NewFromInt(bookedAmount(p)).Shift(-scale)
		for _, old := range payments {
			if old.BookingID == p.BookingID && old.RevokedAt == "" {
				if old.InvoiceID == p.InvoiceID && old.Direction == p.Direction {
					return p, errors.New("Dieser Bankumsatz ist dieser Rechnung bereits zugeordnet. Hebe zuerst die Zuordnung auf.")
				}
				used = used.Add(UsedOfBooking(old, total))
			}
		}
		if len(p.Booking) > 0 {
			allocated := amount.Mul(MoneySign(p.Direction, target.Credit))
			if total.IsZero() || allocated.Sign() != total.Sign() || used.Add(allocated).Abs().GreaterThan(total.Abs()) {
				return p, errors.New("Die Zuordnung übersteigt den noch verfügbaren Betrag des Bankumsatzes.")
			}
		}
	}

	if p.Method == "" {
		means, e := invoiceMeans(tx, p.Direction, p.InvoiceID)
		if e != nil {
			return p, e
		}
		p.Method = defaultMethod(p.Source, means)
	}
	p.ID = newID("pay")
	p.CreatedAt = now()
	p.RevokedAt = ""
	p.RevocationReason = ""
	p.Amount = amount.StringFixed(scale)
	payments = append(payments, p)
	if err = s.writePayments(tx, payments); err != nil {
		return p, err
	}
	return p, syncPaymentStatus(tx, p.Direction, p.InvoiceID, payments)
}
func syncPaymentStatus(tx *sql.Tx, direction, id string, payments []Payment) error {
	if direction != "outgoing" {
		return nil
	}
	b, err := paymentTarget(tx, direction, id)
	if err != nil {
		return err
	}
	if b, err = settledBalance(tx, b, payments); err != nil {
		return err
	}
	status, paidAt := "issued", ""
	if b.State == "bezahlt" {
		status = "paid"
		paidAt = now()
	}
	_, err = tx.Exec("UPDATE invoices SET status=?,data=CAST(json_set(data,'$.status',?,'$.paidAt',?,'$.updatedAt',?) AS BLOB),updated_at=? WHERE id=?", status, status, paidAt, now(), now(), id)
	return err
}
func (s *Store) RevokePayment(id, reason string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.revokePayment(tx, id, reason); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) revokePayment(tx *sql.Tx, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 2000 {
		return errors.New("Gib einen Grund für die Aufhebung an.")
	}
	payments, err := readPayments(tx)
	if err != nil {
		return err
	}
	for i, p := range payments {
		if p.ID == id {
			if p.RevokedAt != "" {
				return errors.New("Die Zuordnung ist bereits aufgehoben.")
			}
			payments[i].RevokedAt = now()
			payments[i].RevocationReason = reason
			if err = s.writePayments(tx, payments); err != nil {
				return err
			}
			return syncPaymentStatus(tx, p.Direction, p.InvoiceID, payments)
		}
	}
	return fmt.Errorf("Die Zahlung wurde nicht gefunden")
}

// PaymentBankData is a credential-free snapshot, included in existing backups.
func (s *Store) PaymentBankData() (json.RawMessage, error) {
	v := json.RawMessage(`[]`)
	err := s.readSetting("payment-bank-v1", &v)
	return v, err
}
func (s *Store) SavePaymentBankData(v json.RawMessage) error {
	return s.writeSetting("payment-bank-v1", v)
}

func (s *Store) migratePayments() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.migratePaymentsIn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migratePaymentsIn(tx *sql.Tx) error {
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM settings WHERE key=?", paymentKey).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return settleCreditNotes(tx)
	}
	rows, err := tx.Query("SELECT id,gross,COALESCE(json_extract(data,'$.currency'),'EUR'),COALESCE(NULLIF(json_extract(data,'$.paidAt'),''),updated_at) FROM invoices WHERE status='paid'")
	if err != nil {
		return err
	}
	payments := []Payment{}
	for rows.Next() {
		p := Payment{Direction: "outgoing", Source: "manual", Reason: "Übernahme des bisherigen Bezahlt-Status", CreatedAt: now()}
		var at string
		if err = rows.Scan(&p.InvoiceID, &p.Amount, &p.Currency, &at); err != nil {
			rows.Close()
			return err
		}
		p.ID = "legacy-" + p.InvoiceID
		p.Date = at
		if len(p.Date) > 10 {
			p.Date = p.Date[:10]
		}
		payments = append(payments, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	return s.writePayments(tx, payments)
}

// settleCreditNotes brings the status of credit notes in line with their bank
// payments, of which some were recorded with the wrong sign (see settling): they
// left a settled credit note open, or marked an open one as paid.
func settleCreditNotes(tx *sql.Tx) error {
	payments, err := readPayments(tx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := len(payments) - 1; i >= 0; i-- {
		// The last payment of an invoice tells when it was settled.
		p := payments[i]
		if p.Direction != "outgoing" || p.RevokedAt != "" || bookedAmount(p) == 0 || seen[p.InvoiceID] {
			continue
		}
		seen[p.InvoiceID] = true
		b, err := paymentTarget(tx, p.Direction, p.InvoiceID)
		if err != nil || !b.Credit {
			continue
		}
		if b, err = settledBalance(tx, b, payments); err != nil {
			continue
		}
		was, is, paidAt := "paid", "issued", ""
		if b.State == "bezahlt" {
			was, is, paidAt = "issued", "paid", p.CreatedAt
		}
		if _, err = tx.Exec("UPDATE invoices SET status=?,data=CAST(json_set(data,'$.status',?,'$.paidAt',?) AS BLOB) WHERE id=? AND status=?", is, is, paidAt, p.InvoiceID, was); err != nil {
			return err
		}
	}
	return nil
}

// germanAmount writes an amount that is not negative the way the window shows
// it: 3570 with two places becomes "3.570,00".
func germanAmount(d decimal.Decimal, places int32) string {
	whole, cents, _ := strings.Cut(d.StringFixed(places), ".")
	var out []byte
	for i := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, whole[i])
	}
	if cents == "" {
		return string(out)
	}
	return string(out) + "," + cents
}
