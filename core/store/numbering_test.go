package store

import (
	"errors"
	"papierleicht.de/core/model"
	"path/filepath"
	"testing"
)

func TestAutomaticNumberSequence(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	fresh := model.NewDraft()
	fresh.IssueDate = "2026-09-15"
	refresh := func(d model.InvoiceDraft) model.InvoiceDraft {
		t.Helper()
		d, e := s.RefreshDraftNumber(d)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	issue := func(d model.InvoiceDraft) model.InvoiceDraft {
		t.Helper()
		d, e := s.SaveInvoice(d, "100")
		if e != nil {
			t.Fatal(e)
		}
		d, e = s.Issue(d.ID, d, "100", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil })
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	a, b := refresh(fresh), refresh(fresh)
	if a.Number != "RE-2026-0001" || a.PaymentReference != a.Number || !a.AutomaticNumber || b.Number != a.Number {
		t.Fatalf("bad initial previews: %+v / %+v", a, b)
	}
	a = issue(a)
	b = refresh(b)
	if b.Number != "RE-2026-0002" || b.PaymentReference != b.Number {
		t.Fatalf("stale preview %+v", b)
	}
	// A stale preview is resolved again in the issuance transaction.
	c := refresh(fresh)
	b = issue(b)
	c = issue(c)
	if c.Number != "RE-2026-0003" || c.PaymentReference != c.Number {
		t.Fatalf("stale issuance %+v", c)
	}
	if refresh(a).Number != a.Number {
		t.Fatal("issued number changed")
	}
	custom := fresh
	custom.Number = "RE-2026-0042"
	custom.PaymentReference = "Bestellung 7"
	custom = issue(custom)
	next := refresh(fresh)
	if next.Number != "RE-2026-0043" {
		t.Fatalf("manual standard number ignored: %s", next.Number)
	}
	next.PaymentReference = "Mein Verwendungszweck"
	next.IssueDate = "2027-01-01"
	next = refresh(next)
	if next.Number != "RE-2027-0001" || next.PaymentReference != "Mein Verwendungszweck" {
		t.Fatalf("year/custom reference: %+v", next)
	}
	// Failed artifact generation must not consume a sequence number.
	failed, e := s.SaveInvoice(refresh(fresh), "100")
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Issue(failed.ID, failed, "100", func(model.InvoiceDraft) ([]byte, []byte, error) { return nil, nil, errors.New("test") })
	if e == nil {
		t.Fatal("expected failure")
	}
	if refresh(fresh).Number != "RE-2026-0043" {
		t.Fatal("failed issuance consumed number")
	}
}

// A draft's number is only a preview, so lists name no number for it: the
// preview saved with the draft may meanwhile belong to an issued invoice.
func TestListsShowNoNumberForDrafts(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	fresh := model.NewDraft()
	fresh.IssueDate = "2026-09-15"
	preview, err := s.RefreshDraftNumber(fresh)
	if err != nil || preview.Number != "RE-2026-0001" {
		t.Fatalf("preview: %s %v", preview.Number, err)
	}
	draft, err := s.SaveInvoice(preview, "100")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.SaveInvoice(preview, "100")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := s.Issue(other.ID, other, "100", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil })
	if err != nil || issued.Number != "RE-2026-0001" {
		t.Fatalf("issued: %s %v", issued.Number, err)
	}
	q, err := s.SaveQuote(testQuote(), "100.00")
	if err != nil {
		t.Fatal(err)
	}
	if q, err = s.MarkQuoteSent(q, "100.00"); err != nil {
		t.Fatal(err)
	}
	converted, err := s.ConvertQuote(q.ID, preview, "100")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.Invoices()
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %+v %v", list, err)
	}
	for _, v := range list {
		switch v.ID {
		case issued.ID:
			if v.Number != "RE-2026-0001" || v.Status != "issued" {
				t.Fatalf("issued row: %+v", v)
			}
		case draft.ID, converted.ID:
			if v.Number != "" || v.Status != "draft" {
				t.Fatalf("draft row shows a number: %+v", v)
			}
		}
	}
	quotes, err := s.Quotes()
	if err != nil || len(quotes) != 1 || quotes[0].InvoiceID != converted.ID || quotes[0].InvoiceNumber != "" {
		t.Fatalf("quote row: %+v %v", quotes, err)
	}
	if number, err := s.QuoteInvoiceNumber(converted.ID); err != nil || number != "" {
		t.Fatalf("quote link: %q %v", number, err)
	}
	// Once issued, the lists show the number the invoice received.
	stored, err := s.Invoice(converted.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored, err = s.Issue(stored.ID, stored, "100", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil }); err != nil || stored.Number != "RE-2026-0002" {
		t.Fatalf("issue converted: %s %v", stored.Number, err)
	}
	if number, _ := s.QuoteInvoiceNumber(converted.ID); number != "RE-2026-0002" {
		t.Fatalf("quote link after issue: %q", number)
	}
	if quotes, _ = s.Quotes(); quotes[0].InvoiceNumber != "RE-2026-0002" {
		t.Fatalf("quote row after issue: %+v", quotes[0])
	}
}
