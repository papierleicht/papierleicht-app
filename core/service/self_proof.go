package service

import (
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// An entry can be its own proof when there is no other document (Eigenbeleg,
// GoBD Rz. 61). It is complete in the data: number, day, amount, partner and
// what it was for, with the moment of the confirmation in the change log. For
// the tax audit and the tax advisor it is written out as a PDF.

// statementProves reports a receipt the bank statement proves by itself, such
// as account fees: the statement names the recipient, the category the reason.
func statementProves(x store.Expense) bool {
	return x.BookingID != "" && (x.Category == "bank" || x.Category == "zinsen")
}

func (s *InvoiceService) expenseProofPDF(x store.Expense) ([]byte, error) {
	return s.proofPDF(x.Number, x.Date, x.ProofAt, pdfinvoice.Fields{
		{Label: "Ausgabe", Value: categoryLabel(x.Category)},
		{Label: "Wofür", Value: x.Note},
		{Label: "Empfänger", Value: x.Supplier},
		{Label: "Betrag", Value: euroAmount(x.Gross)},
		{Label: "Umsatzsteuer", Value: proofTax(x.Tax)},
		{Label: "Datum", Value: model.FormatDay(x.Date)},
		{Label: "Bezahlt am", Value: model.FormatDay(x.PaidDate)},
		{Label: "Bezahlt", Value: expensePaidNotes[x.PaidWith]},
		{Label: "Nummer", Value: x.DocumentNumber},
		{Label: "Warum es keinen Beleg gibt", Value: x.ProofReason},
	})
}

func (s *InvoiceService) incomeProofPDF(x store.Income) ([]byte, error) {
	return s.proofPDF(x.Number, x.Date, x.ProofAt, pdfinvoice.Fields{
		{Label: "Art", Value: incomeKindLabels[x.Kind]},
		{Label: "Wofür", Value: x.Note},
		{Label: "Von", Value: x.Partner},
		{Label: "Betrag", Value: euroAmount(x.Gross)},
		{Label: "Umsatzsteuer", Value: proofTax(x.Tax)},
		{Label: "Geldeingang am", Value: model.FormatDay(x.Date)},
		{Label: "Erhalten", Value: incomePaidNotes[x.Way()]},
		{Label: "Nummer", Value: x.DocumentNumber},
		{Label: "Warum es keinen Beleg gibt", Value: x.ProofReason},
	})
}

func euroAmount(v string) string { return taxforms.FormatGerman(v, true) + " €" }

func proofTax(v string) string {
	if tax, err := decimal.NewFromString(v); err != nil || tax.IsZero() {
		return "keine"
	}
	return euroAmount(v)
}

func (s *InvoiceService) proofPDF(number, day, at string, fields pdfinvoice.Fields) ([]byte, error) {
	company, err := s.store.Company()
	if err != nil {
		return nil, err
	}
	if company.Name == "" {
		company.Name = "Inhaber" // an export must not fail on an empty profile
	}
	kept := pdfinvoice.Fields{}
	for _, f := range fields {
		if f.Value != "" {
			kept = append(kept, f)
		}
	}
	date, _ := time.Parse(time.DateOnly, day)
	confirmed := "Digital erstellt und bestätigt von " + company.Name + "."
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		t = t.Local()
		confirmed = "Digital erstellt und bestätigt am " + t.Format("02.01.2006") + " um " + t.Format("15:04") + " Uhr von " + company.Name + "."
	}
	return pdfinvoice.RenderDocument(&company, pdfinvoice.Document{Title: "Eigenbeleg", Number: number, Date: date, Blocks: []pdfinvoice.Block{
		kept, pdfinvoice.Space{Millimetres: 4},
		pdfinvoice.Paragraph{Text: pdfinvoice.Plain(confirmed + " Der Inhalt ist im Änderungsprotokoll festgehalten.")},
	}})
}
