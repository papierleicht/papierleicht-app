package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/model"
)

// PurchaseDocument is a received invoice or recorded receipt a purchase price
// can come from, e.g. the Ankaufbeleg of a used car.
type PurchaseDocument struct {
	// Link is what an invoice line stores as its purchase source, with the
	// label it shows.
	Link    model.Link `json:"link"`
	Number  string     `json:"number"`
	Partner string     `json:"partner"`
	Date    string     `json:"date"`
	Gross   string     `json:"gross"`
	// UsedBy names the invoices that already take a purchase price from it.
	UsedBy []string `json:"usedBy"`
}

// PurchaseDocuments lists the documents a purchase price can be taken from,
// newest first. Misimported invoices and cancelled receipts are left out.
func (s *InvoiceService) PurchaseDocuments() ([]PurchaseDocument, error) {
	uses, err := s.store.PurchaseSourceUses()
	if err != nil {
		return nil, err
	}
	out := []PurchaseDocument{}
	received, err := s.store.ListReceived()
	if err != nil {
		return nil, err
	}
	for _, r := range received {
		if r.Status == "misimport" {
			continue
		}
		in := r.Inspection
		d := PurchaseDocument{Link: model.Link{Kind: model.LinkReceived, ID: r.ID}, Number: in.InvoiceNumber, Partner: in.SellerName, Date: in.IssueDate, Gross: in.Totals.Gross}
		d.Link.Label = purchaseLabel("Eingangsrechnung", firstNonEmpty(d.Number, r.ReceiptNumber), d.Partner)
		out = append(out, d)
	}
	expenses, err := s.store.Expenses()
	if err != nil {
		return nil, err
	}
	for _, e := range expenses {
		if e.CancelledAt != "" {
			continue
		}
		d := PurchaseDocument{Link: model.Link{Kind: model.LinkExpense, ID: e.ID}, Number: firstNonEmpty(e.DocumentNumber, e.Number), Partner: e.Supplier, Date: e.Date, Gross: e.Gross}
		d.Link.Label = purchaseLabel("Beleg", e.Number, e.Supplier)
		out = append(out, d)
	}
	for i := range out {
		out[i].UsedBy = append([]string{}, uses[out[i].Link.Key()]...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out, nil
}

func purchaseLabel(kind, number, partner string) string {
	parts := []string{kind}
	if number != "" {
		parts = append(parts, number)
	}
	label := strings.Join(parts, " ")
	if partner != "" {
		label += " · " + partner
	}
	return label
}

// SetPurchasePrices records the purchase prices of Differenzbesteuerung items
// on an issued invoice and the records they come from, by line ID: a received
// invoice, a receipt or a module's own record. They never appear on the
// invoice; the finance figures use them for the tax on the margin.
func (s *InvoiceService) SetPurchasePrices(id string, prices map[string]model.PurchaseAssignment) error {
	if id == "" {
		return errors.New("Die Rechnung wurde nicht gefunden.")
	}
	clean := map[string]model.PurchaseAssignment{}
	for lineID, a := range prices {
		a.Price = strings.TrimSpace(a.Price)
		if a.Source != nil {
			source := model.Link{Kind: strings.TrimSpace(a.Source.Kind), ID: strings.TrimSpace(a.Source.ID), Label: strings.TrimSpace(a.Source.Label)}
			a.Source = &source
			if source.Kind == "" && source.ID == "" {
				a.Source = nil
			} else if !purchaseSourceKind(source) {
				return errors.New("Der gewählte Beleg ist unbekannt.")
			}
		}
		if a.Price != "" {
			v, ok := parsePurchasePrice(a.Price)
			if !ok {
				return fmt.Errorf("„%s“ ist kein gültiger Einkaufspreis.", a.Price)
			}
			a.Price = v.StringFixed(2)
		}
		clean[lineID] = a
	}
	return s.store.SetPurchasePrices(id, clean)
}

// purchaseSourceKind reports whether a purchase price can come from the
// record: a received invoice, a receipt or a module's record.
func purchaseSourceKind(l model.Link) bool {
	if l.ID == "" {
		return false
	}
	if l.Module() {
		_, _, ok := extension.SplitKind(l.Kind)
		return ok
	}
	return l.Kind == model.LinkReceived || l.Kind == model.LinkExpense
}

// InvoicesLinkingTo lists the invoices, drafts and issued ones with their
// status, that point to the record of kind and id: by their own links, those
// of their lines or the purchase source of a line. kind is model.LinkReceived,
// model.LinkExpense or a module's "ext:<module>:<object>".
//
//wails:ignore
func (s *InvoiceService) InvoicesLinkingTo(kind, id string) ([]model.LinkingInvoice, error) {
	return s.store.InvoicesLinkingTo(kind, id)
}
