package service

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func TestPurchasesForYearsAreANoteNotATask(t *testing.T) {
	in := baseInput()
	in.From, in.To = "2026-01-01", "2026-12-31"
	in.Expenses = []store.Expense{{ID: "e", Supplier: "Autohaus", Category: "asset", Date: "2026-03-01", PaidDate: "2026-03-01", PaidWith: "bank", Gross: "11900.00"}}
	r := buildFinanceReport(in)
	if hasIssue(r, "assets_depreciated") {
		t.Fatal("there is nothing to do about it")
	}
	if len(r.Notes) != 1 || r.Notes[0].Code != "assets_depreciated" || len(r.Notes[0].Entries) != 1 {
		t.Fatalf("the result must still say why it looks high: %+v", r.Notes)
	}
	if r.Result.Incomplete {
		t.Fatal("the figures are not incomplete")
	}
}

func entryOfKind(f FinanceFigure, kind string) []FinanceEntry {
	var out []FinanceEntry
	for _, e := range f.Entries {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// The result counts an asset with its depreciation by month and the input tax
// paid for it, not with its price.
func TestResultCountsDepreciationByMonth(t *testing.T) {
	in := baseInput()
	in.Today = "2026-11-02"
	// 3,600 € net over 3 years, bought and paid in July: 100 € a month.
	in.Expenses = []store.Expense{{ID: "e", Supplier: "Computerladen", Category: "asset", Years: 3, Date: "2026-07-10", PaidDate: "2026-07-12", PaidWith: "bank", Net: "3600.00", Tax: "684.00", Gross: "4284.00"}}
	for _, c := range []struct{ from, to, expenses, depreciation string }{
		{"2026-07-01", "2026-07-31", "784.00", "100.00"},  // the input tax and one month
		{"2026-07-01", "2026-09-30", "984.00", "300.00"},  // the third quarter
		{"2026-10-01", "2026-12-31", "200.00", "200.00"},  // October and the running November
		{"2026-01-01", "2026-12-31", "1184.00", "500.00"}, // the year up to today
		{"2026-06-01", "2026-06-30", "0.00", ""},          // before the purchase
	} {
		in.From, in.To = c.from, c.to
		r := buildFinanceReport(in)
		assertTraceable(t, r)
		if r.Expenses.Amount != c.expenses {
			t.Errorf("%s to %s: expenses %s, want %s", c.from, c.to, r.Expenses.Amount, c.expenses)
		}
		got := entryOfKind(r.Expenses, "depreciation")
		if (c.depreciation == "") != (len(got) == 0) || (len(got) == 1 && got[0].Amount != c.depreciation) {
			t.Errorf("%s to %s: depreciation %+v, want %q", c.from, c.to, got, c.depreciation)
		}
		// The price itself left the account, but is no expense of the period.
		if c.from == "2026-07-01" && r.Outflows.Amount != "4284.00" {
			t.Errorf("outflows %s", r.Outflows.Amount)
		}
	}
	// A past year counts in full, like the EÜR.
	in.From, in.To, in.Today = "2027-01-01", "2027-12-31", "2028-02-01"
	if r := buildFinanceReport(in); r.Expenses.Amount != "1200.00" {
		t.Errorf("2027: %s", r.Expenses.Amount)
	}
	// A small business deducts no input tax and depreciates the gross price.
	in.SmallBusiness = true
	in.From, in.To, in.Today = "2026-07-01", "2026-07-31", "2026-11-02"
	if r := buildFinanceReport(in); r.Expenses.Amount != "119.00" {
		t.Errorf("small business: %s", r.Expenses.Amount)
	}
}

// A received invoice in the asset category counts the same way.
func TestResultDepreciatesReceivedAssets(t *testing.T) {
	in := baseInput()
	in.From, in.To, in.Today = "2026-01-01", "2026-12-31", "2026-12-15"
	in.Received = []model.ReceivedInvoice{{ID: "r1", Status: "active", Inspection: model.ImportInspection{InvoiceNumber: "M-1", SellerName: "Maschinenbau", IssueDate: "2026-01-20", Currency: "EUR",
		Totals: model.Totals{Net: "6000.00", Tax: "1140.00", Gross: "7140.00"}, Validation: model.ValidationResult{State: "valid"}}}}
	in.Categories = map[string]store.ReceivedCategory{"r1": {ReceivedID: "r1", Category: "asset", Years: 5}}
	// Half of it is paid.
	in.Overview = store.PaymentOverview{Payments: []store.Payment{pay("p1", "r1", "incoming", "3570.00", "2026-02-01", "")}}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	// 1,200 € depreciation for the year and half of the input tax.
	if r.Expenses.Amount != "1770.00" || r.Outflows.Amount != "3570.00" {
		t.Fatalf("expenses %s outflows %s: %+v", r.Expenses.Amount, r.Outflows.Amount, r.Expenses.Entries)
	}
	if len(r.Notes) != 1 || r.Notes[0].Code != "assets_depreciated" {
		t.Fatalf("notes %+v", r.Notes)
	}
}
