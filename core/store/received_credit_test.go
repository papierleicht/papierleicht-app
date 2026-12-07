package store

import (
	"path/filepath"
	"testing"

	"papierleicht.de/core/model"
)

func saveReceivedDoc(t *testing.T, s *Store, id, supplier, number, date string, documentType int, gross string, refs ...string) {
	t.Helper()
	in := model.ImportInspection{InvoiceNumber: number, SellerName: supplier, IssueDate: date, DueDate: "2026-01-01", Currency: "EUR", DocumentType: documentType, Totals: model.Totals{Gross: gross}}
	for _, r := range refs {
		in.PrecedingInvoices = append(in.PrecedingInvoices, model.PrecedingInvoice{Number: r})
	}
	if _, err := s.SaveReceived(model.ReceivedInvoice{ID: id, Inspection: in}, []byte("original")); err != nil {
		t.Fatal(err)
	}
}

// A supplier's credit note is set off against the invoice of the same
// supplier it names; neither of them stays open or overdue.
func TestReceivedCreditNoteSettlesTheSuppliersInvoice(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	saveReceivedDoc(t, s, "inv", "Holz Meier GmbH", "R-100", "2026-03-01", 380, "500.00")
	saveReceivedDoc(t, s, "inv2", "Holz Meier GmbH", "R-101", "2026-03-02", 380, "200.00")
	saveReceivedDoc(t, s, "other", "Anderer Lieferant", "R-100", "2026-03-01", 380, "80.00")
	saveReceivedDoc(t, s, "full", "  holz meier gmbh ", "G-1", "2026-03-05", 381, "500.00", "r-100")
	saveReceivedDoc(t, s, "part", "Holz Meier GmbH", "G-2", "2026-03-06", 381, "50.00", "R-101")
	saveReceivedDoc(t, s, "loose", "Holz Meier GmbH", "G-3", "2026-03-07", 381, "30.00")
	o, err := s.PaymentOverview()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]PaymentBalance{}
	for _, b := range o.Invoices {
		got[b.ID] = b
	}
	for id, want := range map[string]string{
		"inv": "verrechnet 0.00 500.00", "full": "verrechnet 0.00 500.00",
		"inv2": "überfällig 150.00 50.00", "part": "verrechnet 0.00 50.00",
		"other": "überfällig 80.00 ", "loose": "überfällig 30.00 ",
	} {
		b := got[id]
		if have := b.State + " " + b.Remaining + " " + b.Credited; have != want {
			t.Errorf("%s: %q, want %q", id, have, want)
		}
	}
	if got["full"].CorrectsNumber != "r-100" || got["inv"].CorrectsNumber != "" {
		t.Errorf("credit note names %q", got["full"].CorrectsNumber)
	}
}
