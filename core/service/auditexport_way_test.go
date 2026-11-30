package service

import (
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// The payments table names how each payment was made, as its last column,
// and index.xml describes it.
func TestAuditExportNamesThePaymentWay(t *testing.T) {
	a, s, _ := auditTestService(t, false)
	seedAuditData(t, s)
	id := issueTestDoc(t, s, "RE-WEG", "invoice", "", "1000.00")
	add := func(amount, method, reason string) store.Payment {
		t.Helper()
		p, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: "2026-04-01", Source: "manual", Method: method, Reason: reason})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	want := map[string]string{
		add("100.00", model.PaymentCash, "Bar").ID:             "bar",
		add("200.00", model.PaymentNonCash, "Karte").ID:        "nicht bar",
		add("300.00", model.PaymentOffset, "Gegenrechnung").ID: "verrechnet",
	}
	view, err := a.Table(tablePayments, "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	last := len(view.Columns) - 1
	if view.Columns[last] != "Zahlungsweg" || view.Columns[last-1] != "Aufhebungsgrund" || len(view.Columns) != 13 {
		t.Fatalf("columns %v", view.Columns)
	}
	for _, row := range view.Rows {
		if w, ok := want[row[0]]; ok && row[last] != w {
			t.Errorf("%s: %q, want %q", row[0], row[last], w)
		}
		delete(want, row[0])
	}
	if len(want) != 0 {
		t.Fatalf("payments missing: %v", want)
	}
	files := readZipAt(t, a, "2026-01-01", "2026-12-31")
	if !strings.Contains(string(files["index.xml"]), "<Name>Zahlungsweg</Name>") {
		t.Fatal("index.xml does not describe the column")
	}
	if !strings.Contains(string(files[tablePayments+".csv"]), `;"verrechnet"`) {
		t.Fatalf("csv:\n%s", files[tablePayments+".csv"])
	}
}

func TestAuditExportMarksADerivedPaymentWay(t *testing.T) {
	for m, want := range map[store.PaymentMethod]string{
		{Cash: true}:                "bar",
		{Cash: true, Derived: true}: "bar (abgeleitet)",
		{}:                          "nicht bar",
		{Derived: true}:             "nicht bar (abgeleitet)",
		{Offset: true}:              "verrechnet",
	} {
		if got := paymentWay(m); got != want {
			t.Errorf("%+v: %q", m, got)
		}
	}
}

func readZipAt(t *testing.T, a *AuditService, from, to string) map[string][]byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.zip")
	if _, err := a.Export(path, from, to); err != nil {
		t.Fatal(err)
	}
	return readZip(t, path)
}
