package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReceiptSettledByOffsetNeedsItsDayAndNoBooking(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	any := func(string) bool { return true }
	base := Expense{Date: "2026-10-01", Supplier: "Druckerei", Category: "werbung", Gross: "500.00", TaxRate: "19", PaidWith: PaidOffset}
	if _, err = s.SaveExpense(base, any, "asset"); err == nil || !strings.Contains(err.Error(), "verrechnet") {
		t.Fatalf("offset without a day: %v", err)
	}
	linked := base
	linked.PaidDate, linked.BookingID = "2026-10-05", "bk-1"
	if _, err = s.SaveExpense(linked, any, "asset"); err == nil {
		t.Fatal("offset with a bank booking")
	}
	base.PaidDate = "2026-10-05"
	saved, err := s.SaveExpense(base, any, "asset")
	if err != nil || saved.PaidWith != PaidOffset {
		t.Fatalf("%+v %v", saved, err)
	}
	backup, err := s.ExportBackup()
	if err != nil || !strings.Contains(backup, `"version": 13`) {
		t.Fatal("a backup with a receipt settled by offset must say version 13", err)
	}
	b, err := Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.RestoreBackup(backup); err != nil {
		t.Fatal(err)
	}
	list, err := b.Expenses()
	if err != nil || len(list) != 1 || list[0].PaidWith != PaidOffset || list[0].PaidDate != "2026-10-05" {
		t.Fatalf("restored %+v %v", list, err)
	}
	verifyClean(t, b)

	// Receipts paid by bank, in cash or privately keep the version.
	c, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, way := range []string{PaidBank, PaidCash, PaidPrivate} {
		x := base
		x.PaidWith, x.Gross = way, "10.00"
		if _, err = c.SaveExpense(x, any, "asset"); err != nil {
			t.Fatal(err)
		}
	}
	plain, err := c.ExportBackup()
	if err != nil || !strings.Contains(plain, `"version": 10`) {
		t.Fatal("version raised without offsets", err)
	}
}
