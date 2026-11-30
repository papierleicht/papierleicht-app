package service

import (
	"testing"

	"papierleicht.de/core/store"
)

func TestAViewNamesItsUserAndSharesTheLocks(t *testing.T) {
	s := newTestService(t)
	view := s.As("anna@example.org")
	if view.sharedState != s.sharedState {
		t.Fatal("a view must share the locks and caches")
	}
	if view.store == s.store {
		t.Fatal("a view must write through its own store view")
	}
	e := store.Expense{Date: "2026-03-02", PaidDate: "2026-03-02", Supplier: "Papierhandel", Category: "arbeitsmittel", Gross: "119.00", TaxRate: "19", PaidWith: "bank"}
	if _, err := view.SaveExpense(ExpenseUpload{Expense: e}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveExpense(ExpenseUpload{Expense: e}); err != nil {
		t.Fatal(err)
	}
	entries, err := s.store.AuditEntries(store.AuditFilter{Object: store.AuditExpense})
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries %+v %v", entries, err)
	}
	// Newest first: the desktop's own change names nobody.
	if entries[0].Actor != "" || entries[1].Actor != "anna@example.org" {
		t.Fatalf("actors %q %q", entries[0].Actor, entries[1].Actor)
	}
}
