package store

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func issueAdvance(t *testing.T, s *Store, number string) model.InvoiceDraft {
	t.Helper()
	d := model.NewDraft()
	d.Number, d.IssueDate, d.DeliveryDate = number, "2026-03-01", "2026-06-15"
	d.Customer.Name, d.AdvancePayment, d.SuppliedOn = "Kundin", true, "2026-06-15"
	saved, err := s.SaveInvoice(d, "119.00")
	if err != nil {
		t.Fatal(err)
	}
	if saved.SuppliedOn != "" {
		t.Fatal("a draft has no supply yet")
	}
	saved.SuppliedOn = "2026-06-15"
	issued, err := s.Issue(saved.ID, saved, "119.00", func(model.InvoiceDraft) ([]byte, []byte, error) {
		return []byte("<xml/>"), []byte("%PDF-1.7"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if issued.SuppliedOn != "" {
		t.Fatal("issuing records no supply")
	}
	return issued
}

func TestSupplyOfAnAdvanceIsStoredAndLogged(t *testing.T) {
	s := openTest(t)
	d := issueAdvance(t, s, "AN-1")
	for _, on := range []string{"2026-06-15", "2026-06-15", "2026-06-20", ""} {
		if err := s.SetSupplied(d.ID, on); err != nil {
			t.Fatal(err)
		}
		got, err := s.Invoice(d.ID)
		if err != nil || got.SuppliedOn != on || (got.SuppliedRecordedAt == "") != (on == "") {
			t.Fatalf("stored %q %q: %v", got.SuppliedOn, got.SuppliedRecordedAt, err)
		}
	}
	// The second, equal entry is no change.
	if got := actionsOf(t, s, AuditInvoice, d.ID); strings.Join(got, ",") != "issued,changed,changed,changed" {
		t.Fatalf("log %v", got)
	}
	if r := verified(t, s); !r.OK {
		t.Fatalf("%+v", r.Problems)
	}
}

func TestSupplyNeedsAnIssuedAdvance(t *testing.T) {
	s := openTest(t)
	if err := s.SetSupplied("nope", "2026-06-15"); err == nil {
		t.Fatal("unknown invoice")
	}
	plain := issueTest(t, s, "RE-1")
	if err := s.SetSupplied(plain.ID, "2026-06-15"); err == nil {
		t.Fatal("an ordinary invoice needs no day of supply")
	}
	d := model.NewDraft()
	d.Number, d.Customer.Name, d.AdvancePayment = "AN-2", "Kundin", true
	draft, err := s.SaveInvoice(d, "119.00")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetSupplied(draft.ID, "2026-06-15"); err == nil {
		t.Fatal("a draft is not issued")
	}
}

func TestSupplyInAClosedPeriodIsAddedButNotRemoved(t *testing.T) {
	s := openTest(t)
	d := issueAdvance(t, s, "AN-1")
	if _, err := s.LockPeriod("2026-06-01", "2026-06-30"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSupplied(d.ID, "2026-06-15"); err != nil {
		t.Fatalf("adding it late makes the figures right: %v", err)
	}
	for _, on := range []string{"", "2026-07-01"} {
		if err := s.SetSupplied(d.ID, on); err == nil || !strings.Contains(err.Error(), "festgeschrieben") {
			t.Fatalf("changed to %q: %v", on, err)
		}
	}
}

func TestSupplyRaisesTheBackupVersion(t *testing.T) {
	s := openTest(t)
	d := issueAdvance(t, s, "AN-1")
	backup, err := s.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(backup, `"version": 16`) {
		t.Fatal("an advance alone needs no new version")
	}
	if err = s.SetSupplied(d.ID, "2026-06-15"); err != nil {
		t.Fatal(err)
	}
	if backup, err = s.ExportBackup(); err != nil || !strings.Contains(backup, `"version": 16`) {
		t.Fatalf("older programs must refuse this backup: %v", err)
	}
}
