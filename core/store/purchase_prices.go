package store

import (
	"bytes"
	"encoding/json"
	"errors"

	"papierleicht.de/core/model"
)

// SetPurchasePrices records the purchase prices of items an issued invoice
// sold under the Differenzbesteuerung and the documents they come from, by
// line ID; empty values remove them. They are internal records (§ 25a Abs. 6 UStG): the invoice document
// stays unchanged. A period that is closed or whose return is filed keeps
// its figures, so the prices of its invoices no longer change.
func (s *Store) SetPurchasePrices(id string, prices map[string]model.PurchaseAssignment) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	var status string
	if err = tx.QueryRow(`SELECT data,status FROM invoices WHERE id=?`, id).Scan(&raw, &status); err != nil {
		return errors.New("Die Rechnung wurde nicht gefunden.")
	}
	if status == "draft" {
		return errors.New("Einkaufspreise eines Entwurfs trägst du in den Positionen ein.")
	}
	// Numbers stay as written: only the purchase prices change.
	var d map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err = dec.Decode(&d); err != nil {
		return err
	}
	lines, _ := d["lines"].([]any)
	before, after := map[string]model.PurchaseAssignment{}, map[string]model.PurchaseAssignment{}
	changed := false
	for _, l := range lines {
		line, ok := l.(map[string]any)
		if !ok {
			continue
		}
		lineID, _ := line["id"].(string)
		old, err := storedAssignment(line)
		if err != nil {
			return err
		}
		before[lineID], after[lineID] = old, old
		next, set := prices[lineID]
		if next.Source != nil && (next.Source.Kind == "" || next.Source.ID == "") {
			next.Source = nil
		}
		if !set || sameAssignment(next, old) {
			continue
		}
		changed = true
		after[lineID] = next
		// The legacy text form goes with the first change, see
		// model.InvoiceLine.UnmarshalJSON.
		delete(line, "purchaseSource")
		delete(line, "purchaseSourceLabel")
		if next.Price == "" {
			delete(line, "purchasePrice")
		} else {
			line["purchasePrice"] = next.Price
		}
		if next.Source == nil {
			delete(line, "purchaseLink")
		} else {
			line["purchaseLink"] = *next.Source
		}
	}
	if !changed {
		return nil
	}
	var draft struct {
		Number       string `json:"number"`
		IssueDate    string `json:"issueDate"`
		DeliveryDate string `json:"deliveryDate"`
		PeriodEnd    string `json:"periodEnd"`
	}
	_ = json.Unmarshal(raw, &draft)
	rules, err := lockRules(tx)
	if err != nil {
		return err
	}
	taxDate := draft.DeliveryDate
	if taxDate == "" {
		taxDate = draft.PeriodEnd
	}
	if taxDate == "" {
		taxDate = draft.IssueDate
	}
	if why := lockedBy(rules, "", taxDate, draft.IssueDate); why != "" {
		return errors.New(why + " Einkaufspreise von Rechnungen dieses Zeitraums lassen sich nicht mehr ändern.")
	}
	updated, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE invoices SET data=? WHERE id=?`, updated, id); err != nil {
		return err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditInvoice, ObjectID: id, Label: "Rechnung " + draft.Number + ": Einkaufspreise",
		Before: stateJSON(before), After: stateJSON(after)}); err != nil {
		return err
	}
	return tx.Commit()
}

// storedAssignment reads the purchase price and source of a stored line,
// also in the text form of older invoices.
func storedAssignment(line map[string]any) (model.PurchaseAssignment, error) {
	raw, err := json.Marshal(line)
	if err != nil {
		return model.PurchaseAssignment{}, err
	}
	var l model.InvoiceLine
	if err = json.Unmarshal(raw, &l); err != nil {
		return model.PurchaseAssignment{}, err
	}
	return model.PurchaseAssignment{Price: l.PurchasePrice, Source: l.PurchaseSource}, nil
}

func sameAssignment(a, b model.PurchaseAssignment) bool {
	if a.Price != b.Price || (a.Source == nil) != (b.Source == nil) {
		return false
	}
	return a.Source == nil || *a.Source == *b.Source
}

// storedLinks is what the queries of links read from a stored invoice.
type storedLinks struct {
	Kind  string              `json:"kind"`
	Links []model.Link        `json:"links"`
	Lines []model.InvoiceLine `json:"lines"`
}

// eachLinkingInvoice calls fn with the links of every invoice, drafts included.
func eachLinkingInvoice(q rowQuerier, fn func(id, number, status, issueDate string, d model.InvoiceDraft)) error {
	rows, err := q.Query(`SELECT id,CASE WHEN status='draft' THEN '' ELSE number END,customer_name,status,issue_date,data FROM invoices ORDER BY created_at DESC,id DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, number, customer, status, issueDate string
		var raw []byte
		if err = rows.Scan(&id, &number, &customer, &status, &issueDate, &raw); err != nil {
			return err
		}
		var v storedLinks
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		fn(id, number, status, issueDate, model.InvoiceDraft{Kind: v.Kind, Customer: model.Customer{Name: customer}, Links: v.Links, Lines: v.Lines})
	}
	return rows.Err()
}

// PurchaseSourceUses names, per linked record (model.Link.Key), the invoices
// whose lines take their purchase price from it: the number, or "Entwurf".
func (s *Store) PurchaseSourceUses() (map[string][]string, error) {
	uses := map[string][]string{}
	err := eachLinkingInvoice(s.db, func(_, number, status, _ string, d model.InvoiceDraft) {
		label := number
		if status == "draft" || label == "" {
			label = "Entwurf"
		}
		for _, l := range d.Lines {
			if l.PurchaseSource != nil {
				key := l.PurchaseSource.Key()
				uses[key] = append(uses[key], label)
			}
		}
	})
	return uses, err
}

// InvoicesLinkingTo lists the invoices, drafts and issued ones, that point
// to the record of kind and id by their own links or those of their lines,
// purchase sources included. Newest first.
func (s *Store) InvoicesLinkingTo(kind, id string) ([]model.LinkingInvoice, error) {
	return Records(s.db).InvoicesLinkingTo(kind, id)
}

// InvoicesLinkingTo lists the invoices that point to a record, see
// Store.InvoicesLinkingTo.
func (r CoreReader) InvoicesLinkingTo(kind, id string) ([]model.LinkingInvoice, error) {
	out := []model.LinkingInvoice{}
	err := eachLinkingInvoice(r.q, func(invoiceID, number, status, issueDate string, d model.InvoiceDraft) {
		lines := d.LinkedLines(kind, id)
		own := linksAny(d.Links, kind, id)
		if !own && len(lines) == 0 {
			return
		}
		out = append(out, model.LinkingInvoice{ID: invoiceID, Number: number, Kind: d.Kind, Status: status, IssueDate: issueDate, CustomerName: d.Customer.Name, Invoice: own, Lines: lines})
	})
	return out, err
}

func linksAny(links []model.Link, kind, id string) bool {
	for _, l := range links {
		if l.Is(kind, id) {
			return true
		}
	}
	return false
}
