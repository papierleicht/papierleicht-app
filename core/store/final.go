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

// absorbingInvoices lists the issued invoices that took over an advance, apart
// from skip. Deleted invoices are gone from the table, so they free the advance.
func absorbingInvoices(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, advanceID, skip string) ([]absorbingInvoice, error) {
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
	return out, rows.Err()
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
			return errors.New(label + " hat eine Korrekturgutschrift und lässt sich nicht mehr abrechnen.")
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
