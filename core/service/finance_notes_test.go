package service

import (
	"testing"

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
