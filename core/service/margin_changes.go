package service

import (
	"fmt"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/extension"
)

// Later changes of a purchase price under the Differenzbesteuerung come from
// modules with a MarginChanges hook (see extension.Hooks): a dealer who gets a
// Skonto on a car he already sold pays less for it, and the margin of the sale
// rises on the day of the Skonto (§ 17 Abs. 1 UStG). The core turns them into
// corrections of the issued invoice in adjustmentCorrections.

const marginChangesUnavailable = "Eine Änderung des Einkaufspreises bei Differenzbesteuerung fehlt, weil sie nicht gemeldet werden konnte. Die Umsatzsteuer auf die Marge kann deshalb zu niedrig oder zu hoch sein."

// moduleMargin is what one module with a MarginChanges hook reported.
type moduleMargin struct {
	ID, Title string
	Changes   []extension.MarginChange
	Err       error
}

// moduleMargins asks every module with a MarginChanges hook for its changes.
// A module that fails, even by panicking, is reported in the result.
func (s *InvoiceService) moduleMargins() []moduleMargin {
	var out []moduleMargin
	for _, e := range s.store.Extensions() {
		if e.Hooks.MarginChanges != nil {
			out = append(out, askMargins(s.store.DB(), e))
		}
	}
	return out
}

func askMargins(q extension.Querier, e extension.Extension) (m moduleMargin) {
	m = moduleMargin{ID: e.ID, Title: e.Title()}
	defer func() {
		if r := recover(); r != nil {
			m.Changes, m.Err = nil, fmt.Errorf("%v", r)
		}
	}()
	m.Changes, m.Err = e.Hooks.MarginChanges(q)
	return m
}

// marginChange is a readable change of a purchase price, keyed for the
// report.
type marginChange struct {
	ID, InvoiceID, LineID, Date, Label string
	Cut                                decimal.Decimal
}

// readMarginChanges keeps the changes that can be read and names the others:
// a module that failed and changes without a valid day or amount.
func readMarginChanges(modules []moduleMargin) (changes []marginChange, unreadable []FinanceEntry) {
	for _, m := range modules {
		if m.Err != nil {
			unreadable = append(unreadable, FinanceEntry{Kind: "margin", ID: m.ID, Label: m.Title, Note: "Änderungen nicht abrufbar"})
			continue
		}
		for _, c := range m.Changes {
			id := m.ID + ":" + c.ID
			cut, err := decimal.NewFromString(c.PurchaseCut)
			if err != nil || c.ID == "" || c.InvoiceID == "" || c.LineID == "" || !validDay(c.Date) {
				unreadable = append(unreadable, FinanceEntry{Kind: "margin", ID: id, Date: c.Date, Label: firstNonEmpty(c.Label, m.Title), Note: "Änderung nicht lesbar"})
				continue
			}
			if cut.IsZero() {
				continue
			}
			changes = append(changes, marginChange{ID: id, InvoiceID: c.InvoiceID, LineID: c.LineID, Date: c.Date, Label: firstNonEmpty(c.Label, "Geänderter Einkaufspreis"), Cut: cut})
		}
	}
	return changes, unreadable
}
