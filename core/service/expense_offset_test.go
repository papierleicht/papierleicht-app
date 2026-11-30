package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/store"
)

// A receipt settled by offset counts on its day like a paid one: in the EÜR,
// for an advance in the Voranmeldung and in the finance overview.
func TestReceiptSettledByOffsetCountsOnItsDay(t *testing.T) {
	results := map[string][3]string{}
	for _, way := range []string{store.PaidBank, store.PaidOffset} {
		s := selfFilingService(t, "quarterly")
		// An advance: its Vorsteuer follows the payment into Q4.
		if _, err := s.SaveExpense(ExpenseUpload{Expense: store.Expense{Date: "2026-09-20", PaidDate: "2026-10-02", Supplier: "Messebau", Category: "werbung", Gross: "119.00", TaxRate: "19", PaidWith: way, Advance: true}}); err != nil {
			t.Fatal(err)
		}
		q3, err := s.VATReturn("2026-Q3")
		if err != nil {
			t.Fatal(err)
		}
		q4, err := s.VATReturn("2026-Q4")
		if err != nil {
			t.Fatal(err)
		}
		eur, err := s.EUR(2026)
		if err != nil {
			t.Fatal(err)
		}
		report, err := s.FinanceReport("2026-10-01", "2026-10-31")
		if err != nil || len(report.Outflows.Entries) != 1 {
			t.Fatalf("%s: %+v %v", way, report.Outflows, err)
		}
		if note := report.Outflows.Entries[0].Note; (note == "verrechnet") != (way == store.PaidOffset) {
			t.Fatalf("%s: note %q", way, note)
		}
		if kz(q3.Return.Fields, "66") != "" {
			t.Fatalf("%s: advance counted before it was paid", way)
		}
		results[way] = [3]string{kz(q4.Return.Fields, "66"), eur.EUR.ExpenseTotal, report.Outflows.Amount}
	}
	if results[store.PaidOffset] != results[store.PaidBank] || results[store.PaidOffset][0] != "19.00" {
		t.Fatalf("offset %v, bank %v", results[store.PaidOffset], results[store.PaidBank])
	}
}

func TestReceiptSettledByOffsetTakesNoBankBooking(t *testing.T) {
	for _, c := range []struct {
		x    store.Expense
		want bool
	}{
		{store.Expense{}, true},
		{store.Expense{PaidDate: "2026-10-01", PaidWith: store.PaidBank}, true},
		{store.Expense{PaidDate: "2026-10-01", PaidWith: store.PaidCash}, false},
		{store.Expense{PaidDate: "2026-10-01", PaidWith: store.PaidPrivate}, false},
		{store.Expense{PaidDate: "2026-10-01", PaidWith: store.PaidOffset}, false},
		{store.Expense{PaidDate: "2026-10-01", PaidWith: store.PaidBank, BookingID: "bk"}, false},
	} {
		if got := awaitsBooking(c.x); got != c.want {
			t.Errorf("%+v: %v", c.x, got)
		}
	}
}

func TestDatevReceiptSettledByOffset(t *testing.T) {
	in := datevInput{From: "2026-10-01", To: "2026-12-31", Settings: datevSettings("SKR03"), TaxBasis: "soll"}
	in.Expenses = []store.Expense{{ID: "v", Number: "B-9", Supplier: "Druckerei", Date: "2026-10-12", Category: "werbung", Gross: "500.00", TaxRate: "19", PaidDate: "2026-10-20", PaidWith: store.PaidOffset}}
	b := buildDatevExport(in)
	if got := paymentBookings(b); len(got) != 0 || b.Preview.Expenses != 1 {
		t.Fatalf("payment bookings %+v", got)
	}
	issue := datevIssue(b.Preview, "payment_offset")
	if issue == nil || len(issue.Entries) != 1 || issue.Entries[0].Note != "verrechnet" || datevIssue(b.Preview, "expense_not_bank") != nil {
		t.Fatalf("checklist %+v", b.Preview.Issues)
	}
	in.Settings.Accounts.Offset = "1590"
	b = buildDatevExport(in)
	if v := paymentBookings(b)["v"]; v.Account != "1590" || v.Side != "H" || v.CounterAccount != "70000" || v.Amount.String() != "500" {
		t.Fatalf("booking %+v", v)
	}
	if !issueEntries(b.Preview, "payment_offset_account")["v"] {
		t.Fatalf("checklist %+v", b.Preview.Issues)
	}
}

func TestAuditNamesOffsetsAndTheirWay(t *testing.T) {
	a, s, _ := auditTestService(t, false)
	seedAuditData(t, s)
	if _, err := s.SaveExpense(ExpenseUpload{Expense: store.Expense{Date: "2026-03-03", PaidDate: "2026-03-04", Supplier: "Druckerei", Category: "werbung", Gross: "500.00", TaxRate: "19", PaidWith: store.PaidOffset}}); err != nil {
		t.Fatal(err)
	}
	findings, err := a.Findings("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range findings {
		if f.Title == "Verrechnete Zahlungen" {
			found = len(f.Items) == 1 && strings.Contains(f.Items[0], "Druckerei")
		}
		if f.Title == "Barzahlungen" && strings.Contains(strings.Join(f.Items, " "), "Druckerei") {
			t.Fatal("an offset listed as cash")
		}
	}
	if !found {
		t.Fatalf("findings %+v", findings)
	}
	view, err := a.Table(tableReceipts, "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	col := -1
	for i, c := range view.Columns {
		if c == "Zahlart" {
			col = i
		}
	}
	way := ""
	for _, row := range view.Rows {
		if strings.Contains(strings.Join(row, " "), "Druckerei") {
			way = row[col]
		}
	}
	if way != "Verrechnet" {
		t.Fatalf("Zahlart %q", way)
	}
}
