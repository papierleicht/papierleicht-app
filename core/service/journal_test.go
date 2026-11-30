package service

import (
	"testing"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// The journal shows every movement once, with the Umsatzsteuer paid to the
// tax office as an expense, and sums up to the figures of the report.
func TestJournalHoldsEveryMovementOnce(t *testing.T) {
	s, id := reconciliationService(t)
	o, _ := s.Payments()
	if _, err := s.ImportPaymentCSV("DE1", csvHead+
		"2026-10-01;400;EUR;Musterkunde;;"+o.Invoices[0].Number+";\n"+
		"2026-10-02;-50;EUR;Laden;;Kauf;\n"+
		"2026-10-03;-190;EUR;Finanzamt;;USt;\n"+
		"2026-10-04;300;EUR;Agentur;;Provision;\n"+
		"2026-10-05;-20;EUR;Unklar;;?;\n"+
		"2026-10-06;-70;EUR;Ich;;Privat;\n"); err != nil {
		t.Fatal(err)
	}
	r, err := s.ReconcilePayments()
	if err != nil || r.Automatic != 0 && r.Automatic != 1 {
		t.Fatal(r.Automatic, err)
	}
	by := map[string]string{}
	for _, p := range r.Pending {
		by[p.Booking.Data.CounterpartyName] = p.Booking.ID
	}
	if _, err = s.SaveExpense(ExpenseUpload{Expense: store.Expense{Date: "2026-10-02", PaidDate: "2026-10-02", Supplier: "Laden", Category: "edv", Gross: "50", TaxRate: "none", PaidWith: "bank", BookingID: by["Laden"]}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveExpense(ExpenseUpload{Expense: store.Expense{Date: "2026-10-07", Supplier: "Offen", Category: "edv", Gross: "9", TaxRate: "none", PaidWith: "bank"}}); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTreatment(by["Finanzamt"], "vat", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTreatment(by["Ich"], "private", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Partner: "Agentur", Gross: "250", TaxRate: "none", BookingID: by["Agentur"]}}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Journal("2026-10-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	got, seen := map[string]string{}, map[string]bool{}
	sums := map[string]decimal.Decimal{}
	for _, e := range list {
		if seen[e.Key] {
			t.Fatalf("twice: %s", e.Key)
		}
		seen[e.Key] = true
		got[e.Partner+"|"+e.Kind] = e.Group + " " + e.Amount
		v, _ := decimal.NewFromString(e.Amount)
		sums[e.Group] = sums[e.Group].Add(v)
	}
	for key, want := range map[string]string{
		"Musterkunde|payment": "in 400.00", "Laden|expense": "out -50.00", "Finanzamt|treatment": "out -190.00", "Agentur|income": "in 250.00",
		"Agentur|open": "open 50.00", "Unklar|open": "open -20.00", "Ich|treatment": "other -70.00",
	} {
		if got[key] != want {
			t.Errorf("%s: %q, want %q", key, got[key], want)
		}
	}
	// Recorded but not paid, "Offen" has not moved money yet.
	if len(list) != 7 || list[0].Date != "2026-10-06" {
		t.Fatalf("list %+v", list)
	}
	report, err := s.FinanceReport("2026-10-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	if money(sums["in"]) != report.Income.Amount || money(sums["out"].Neg()) != report.Expenses.Amount {
		t.Fatalf("journal %s/%s report %s/%s", sums["in"], sums["out"], report.Income.Amount, report.Expenses.Amount)
	}
	_ = id
	tasks, err := s.JournalTasks()
	if err != nil {
		t.Fatal(err)
	}
	// Two bookings wait for an assignment, an income and a receipt for a
	// document; whatever the period, they are all found.
	kinds := map[string]int{}
	for _, e := range tasks {
		kinds[e.Kind]++
	}
	if len(tasks) != 4 || kinds["open"] != 2 || kinds["income"] != 1 || kinds["expense"] != 1 {
		t.Fatalf("tasks %+v", tasks)
	}
	if _, err = s.Journal("2026-13-01", "x"); err == nil {
		t.Fatal("invalid period accepted")
	}
}

func TestJournalJoinsOnlyNames(t *testing.T) {
	for _, c := range [][3]string{{"", "RE-2", "RE-2"}, {"RE-1", "", "RE-1"}, {"RE-1", "RE-2", "RE-1, RE-2"}, {"RE-1, RE-2", "RE-2", "RE-1, RE-2"}, {"RE-11", "RE-1", "RE-11, RE-1"}} {
		if got := joinName(c[0], c[1]); got != c[2] {
			t.Errorf("%q + %q = %q", c[0], c[1], got)
		}
	}
}
