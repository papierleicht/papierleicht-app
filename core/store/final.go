package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// A final or remainder invoice takes over advance invoices (model.FinalBilling).
// An advance belongs to at most one issued invoice. The store holds that rule in
// the transaction that issues the invoice, so two drafts cannot both take it.

// absorbingInvoice is an issued invoice that took over an advance.
type absorbingInvoice struct {
	ID, Number string
	Advance    model.FinalAdvance
}

// rowsQuerier is the part of a database or a transaction that lists rows.
type rowsQuerier interface {
	Query(string, ...any) (*sql.Rows, error)
}

// cancelledInvoices lists the issued invoices that credit notes took back in
// full, each with the day of the credit note that completed it. Such an invoice
// stays in the books with its credit notes, but it no longer holds the advances
// it took over.
//
// Since 1.5.6 a credit note on a remainder invoice carries its effect, fixed when
// it was issued (see creditEffect): only RemainderCancel completes a
// cancellation, RemainderReduce never does. A credit note without an effect
// (issued earlier, or on any other invoice) completes it once the credit notes
// reach the gross, as before.
func cancelledInvoices(q rowsQuerier) (map[string]string, error) {
	rows, err := q.Query(`SELECT o.id,o.gross,c.gross,c.issue_date,COALESCE(json_extract(c.data,'$.remainderEffect'),'') FROM invoices c
		JOIN invoices o ON o.id=json_extract(c.data,'$.correctsInvoiceId')
		WHERE c.status<>'draft' AND o.status<>'draft' AND json_extract(c.data,'$.kind')='credit-note'
		ORDER BY c.issue_date,c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	credited, out := map[string]decimal.Decimal{}, map[string]string{}
	for rows.Next() {
		var id, gross, credit, day, effect string
		if err = rows.Scan(&id, &gross, &credit, &day, &effect); err != nil {
			return nil, err
		}
		total, e1 := decimal.NewFromString(gross)
		amount, e2 := decimal.NewFromString(credit)
		if e1 != nil || e2 != nil || total.IsZero() {
			continue
		}
		credited[id] = credited[id].Add(amount.Abs())
		if _, done := out[id]; done {
			continue
		}
		switch effect {
		case model.RemainderCancel:
			out[id] = day
		case model.RemainderReduce:
		default:
			if credited[id].GreaterThanOrEqual(total.Abs()) {
				out[id] = day
			}
		}
	}
	return out, rows.Err()
}

// creditEffect fixes what an issued credit note does to the remainder invoice it
// corrects: it cancels the invoice only if it takes back exactly what is left of
// it and the user did not mark it as a cut. More than what is left is always a
// cut of the price. "" for any other credit note.
func creditEffect(tx *sql.Tx, d model.InvoiceDraft, gross string) (string, error) {
	if d.Kind != "credit-note" || d.CorrectsInvoiceID == "" {
		return "", nil
	}
	var total string
	var raw []byte
	err := tx.QueryRow(`SELECT gross,data FROM invoices WHERE id=? AND status<>'draft'`, d.CorrectsInvoiceID).Scan(&total, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var original struct {
		FinalBilling *model.FinalBilling `json:"finalBilling"`
	}
	if err = json.Unmarshal(raw, &original); err != nil {
		return "", err
	}
	if original.FinalBilling == nil || original.FinalBilling.Mode != model.FinalModeRemainder {
		return "", nil
	}
	rows, err := tx.Query(`SELECT gross FROM invoices WHERE status<>'draft' AND id<>?
		AND json_extract(data,'$.kind')='credit-note' AND json_extract(data,'$.correctsInvoiceId')=?`, d.ID, d.CorrectsInvoiceID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	credited, err := decimal.NewFromString(gross)
	if err != nil {
		return model.RemainderReduce, nil
	}
	credited = credited.Abs()
	for rows.Next() {
		var g string
		if err = rows.Scan(&g); err != nil {
			return "", err
		}
		if v, e := decimal.NewFromString(g); e == nil {
			credited = credited.Add(v.Abs())
		}
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	full, err := decimal.NewFromString(total)
	if err != nil {
		return model.RemainderReduce, nil
	}
	if d.RemainderEffect != model.RemainderReduce && credited.Equal(full.Abs()) {
		return model.RemainderCancel, nil
	}
	return model.RemainderReduce, nil
}

// CancelledInvoices lists the issued invoices that credit notes took back in
// full, each with the day of the credit note that completed it.
func (s *Store) CancelledInvoices() (map[string]string, error) {
	return cancelledInvoices(s.db)
}

// absorbingInvoices lists the issued invoices that took over an advance, apart
// from skip. Deleted invoices are gone from the table, so they free the advance,
// and so does an invoice that credit notes took back in full.
func absorbingInvoices(q rowsQuerier, advanceID, skip string) ([]absorbingInvoice, error) {
	rows, err := q.Query(`SELECT id,number,data FROM invoices
		WHERE status<>'draft' AND id<>? AND EXISTS (
			SELECT 1 FROM json_each(invoices.data,'$.finalBilling.advances') WHERE json_extract(value,'$.invoiceId')=?)
		ORDER BY issue_date,id`, skip, advanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []absorbingInvoice{}
	for rows.Next() {
		var a absorbingInvoice
		var raw []byte
		if err = rows.Scan(&a.ID, &a.Number, &raw); err != nil {
			return nil, err
		}
		var d struct {
			FinalBilling *model.FinalBilling `json:"finalBilling"`
		}
		if err = json.Unmarshal(raw, &d); err != nil {
			return nil, err
		}
		if d.FinalBilling != nil {
			for _, adv := range d.FinalBilling.Advances {
				if adv.InvoiceID == advanceID {
					a.Advance = adv
				}
			}
		}
		out = append(out, a)
	}
	if err = rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	rows.Close()
	cancelled, err := cancelledInvoices(q)
	if err != nil {
		return nil, err
	}
	live := []absorbingInvoice{}
	for _, a := range out {
		if _, gone := cancelled[a.ID]; !gone {
			live = append(live, a)
		}
	}
	return live, nil
}

// checkFinalBilling makes sure the advances a draft names can be taken over. It
// reports what the user can fix. self is the draft itself.
func checkFinalBilling(tx *sql.Tx, self string, d model.InvoiceDraft) error {
	f := d.FinalBilling
	if f == nil {
		return nil
	}
	if f.Mode != model.FinalModeFinal && f.Mode != model.FinalModeRemainder {
		return errors.New("Wähle, ob du eine Schlussrechnung oder eine Restrechnung ausstellst.")
	}
	if len(f.Advances) == 0 {
		return errors.New("Wähle mindestens eine Anzahlungsrechnung, die diese Rechnung abrechnet.")
	}
	for _, a := range f.Advances {
		var raw []byte
		var status, number string
		err := tx.QueryRow(`SELECT data,status,number FROM invoices WHERE id=?`, a.InvoiceID).Scan(&raw, &status, &number)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("Eine der gewählten Anzahlungsrechnungen gibt es nicht mehr.")
		}
		if err != nil {
			return err
		}
		var adv model.InvoiceDraft
		if err = json.Unmarshal(raw, &adv); err != nil {
			return err
		}
		label := "Die Anzahlungsrechnung " + number
		switch {
		case status == "draft" || adv.Kind != "invoice" || !adv.AdvancePayment:
			return errors.New(label + " ist keine ausgestellte Anzahlungsrechnung.")
		case !sameCustomer(adv.Customer, d.Customer):
			return errors.New(label + " gehört einem anderen Kunden.")
		case currencyOf(adv.Currency) != currencyOf(d.Currency):
			return errors.New(label + " ist in einer anderen Währung ausgestellt.")
		}
		taken, err := absorbingInvoices(tx, a.InvoiceID, self)
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return fmt.Errorf("%s ist schon in Rechnung %s enthalten.", label, taken[0].Number)
		}
		var corrections int
		if err = tx.QueryRow(`SELECT COUNT(*) FROM invoices WHERE status<>'draft' AND json_extract(data,'$.correctsInvoiceId')=?`, a.InvoiceID).Scan(&corrections); err != nil {
			return err
		}
		if corrections > 0 {
			return errors.New(label + " hat eine Stornorechnung oder Rechnungskorrektur und lässt sich nicht mehr abrechnen.")
		}
		writtenOff, skonto, err := liveAdjustments(tx, a.InvoiceID)
		if err != nil {
			return err
		}
		if writtenOff {
			// A write-off has already reduced the tax (§ 17 UStG); taking the advance
			// over would ask for that money again without undoing it.
			return errors.New(label + " ist ausgebucht. Hebe die Ausbuchung bei der Anzahlungsrechnung auf, wenn ihr Betrag in diese Rechnung gehört.")
		}
		if skonto && f.Mode != model.FinalModeRemainder {
			// A remainder invoice counts a Skonto as settled; a final invoice that
			// deducts the advances in the document cannot yet.
			return errors.New(label + " hat ein Skonto. Stelle eine Restrechnung aus: Sie zählt das Skonto als erledigt.")
		}
	}
	return nil
}

// liveAdjustments reports a write-off and a Skonto on an invoice that were not
// revoked.
func liveAdjustments(tx *sql.Tx, invoiceID string) (writtenOff, skonto bool, err error) {
	payments, err := readPayments(tx)
	if err != nil {
		return false, false, err
	}
	for _, p := range payments {
		if p.InvoiceID != invoiceID || p.RevokedAt != "" || !IsAdjustment(p) {
			continue
		}
		if p.Method == model.PaymentWriteOff {
			writtenOff = true
		} else {
			skonto = true
		}
	}
	return writtenOff, skonto, nil
}

func sameCustomer(a, b model.Customer) bool {
	if a.ID != "" && b.ID != "" {
		return a.ID == b.ID
	}
	return a.Name == b.Name && a.VATID == b.VATID
}

func currencyOf(c string) string {
	if c == "" {
		return "EUR"
	}
	return c
}

// finalSummary describes the final billing of an invoice for the audit log.
func finalSummary(f *model.FinalBilling) map[string]string {
	out := map[string]string{"finalMode": f.Mode}
	numbers, taken, open := []string{}, decimal.Zero, decimal.Zero
	for _, a := range f.Advances {
		numbers = append(numbers, a.Number)
		if v, err := decimal.NewFromString(a.Amount); err == nil {
			taken = taken.Add(v)
		}
		if v, err := decimal.NewFromString(a.Absorbed); err == nil {
			open = open.Add(v)
		}
	}
	out["finalAdvances"] = strings.Join(numbers, ", ")
	out["finalReceived"] = taken.StringFixed(2)
	out["finalTakenOver"] = open.StringFixed(2)
	return out
}

// logFinalBilling writes one entry per advance an issued invoice took over, so
// the log shows where each went.
func (s *Store) logFinalBilling(tx *sql.Tx, id string, d model.InvoiceDraft) error {
	if d.FinalBilling == nil {
		return nil
	}
	for _, a := range d.FinalBilling.Advances {
		state := map[string]string{"absorbedIn": d.Number, "received": a.Amount, "takenOver": a.Absorbed}
		if err := s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditInvoice, ObjectID: a.InvoiceID,
			Label: "Anzahlungsrechnung " + a.Number + ": in Rechnung " + d.Number + " enthalten", After: stateJSON(state)}); err != nil {
			return err
		}
	}
	return nil
}

// logFinalReleased writes one entry per advance that stands on its own again
// because the invoice that took it over is gone. why says what happened to that
// invoice, as the log shows it.
func (s *Store) logFinalReleased(tx *sql.Tx, d model.InvoiceDraft, why, reason string) error {
	if d.FinalBilling == nil {
		return nil
	}
	for _, a := range d.FinalBilling.Advances {
		var number string
		err := tx.QueryRow(`SELECT number FROM invoices WHERE id=?`, a.InvoiceID).Scan(&number)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		state := map[string]string{"releasedFrom": d.Number, "received": a.Amount, "open": a.Absorbed}
		if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditInvoice, ObjectID: a.InvoiceID,
			Label: "Anzahlungsrechnung " + number + ": nicht mehr in Rechnung " + d.Number + " enthalten, Rechnung " + why, Reason: reason, After: stateJSON(state)}); err != nil {
			return err
		}
	}
	return nil
}

// logFinalCancelled writes the entries of logFinalReleased when a credit note
// completes the cancellation of a final or remainder invoice. before says
// whether that invoice was cancelled in full already.
func (s *Store) logFinalCancelled(tx *sql.Tx, credit model.InvoiceDraft, before bool) error {
	if before || credit.Kind != "credit-note" || credit.CorrectsInvoiceID == "" {
		return nil
	}
	var raw []byte
	err := tx.QueryRow(`SELECT data FROM invoices WHERE id=? AND status<>'draft'`, credit.CorrectsInvoiceID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var original model.InvoiceDraft
	if err = json.Unmarshal(raw, &original); err != nil {
		return err
	}
	if original.FinalBilling == nil {
		return nil
	}
	cancelled, err := cancelledInvoices(tx)
	if err != nil {
		return err
	}
	if _, gone := cancelled[original.ID]; !gone {
		return nil
	}
	return s.logFinalReleased(tx, original, "storniert", "Stornorechnung "+credit.Number)
}

// keepsFinalCancelled names the final or remainder invoice that an issued credit
// note keeps cancelled in full: without it the invoice would hold its advances
// again, which may have gone their own way since.
func keepsFinalCancelled(q numberReader, creditID, originalID string) (string, error) {
	var number, gross string
	var raw []byte
	err := q.QueryRow(`SELECT number,gross,data FROM invoices WHERE id=? AND status<>'draft'`, originalID).Scan(&number, &gross, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var original struct {
		FinalBilling *struct{} `json:"finalBilling"`
	}
	total, e := decimal.NewFromString(gross)
	if json.Unmarshal(raw, &original) != nil || original.FinalBilling == nil || e != nil || total.IsZero() {
		return "", nil
	}
	rows, err := q.Query(`SELECT id,gross FROM invoices WHERE status<>'draft' AND json_extract(data,'$.kind')='credit-note' AND json_extract(data,'$.correctsInvoiceId')=?`, originalID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	all, own := decimal.Zero, decimal.Zero
	for rows.Next() {
		var id, credit string
		if err = rows.Scan(&id, &credit); err != nil {
			return "", err
		}
		amount, e := decimal.NewFromString(credit)
		if e != nil {
			continue
		}
		all = all.Add(amount.Abs())
		if id == creditID {
			own = amount.Abs()
		}
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	if all.GreaterThanOrEqual(total.Abs()) && all.Sub(own).LessThan(total.Abs()) {
		return number, nil
	}
	return "", nil
}

// finalTarget reads what an issued invoice owes after the advances it took over.
// For a final invoice that is the gross amount less what it deducts.
func finalTarget(gross string, f *model.FinalBilling) string {
	if f == nil || f.Mode != model.FinalModeFinal {
		return gross
	}
	total, err := decimal.NewFromString(gross)
	if err != nil {
		return gross
	}
	for _, a := range f.Advances {
		if v, err := decimal.NewFromString(a.Amount); err == nil {
			total = total.Sub(v)
		}
	}
	return total.StringFixed(2)
}

// finalBackup reports whether a backup holds a final or remainder invoice.
func finalBackup(doc backupDocument) bool {
	for _, v := range doc.Invoices {
		var d struct {
			FinalBilling *struct{} `json:"finalBilling"`
		}
		if json.Unmarshal(v.Data, &d) == nil && d.FinalBilling != nil {
			return true
		}
	}
	return false
}
