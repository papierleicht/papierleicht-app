package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// cutRemainder issues a Restrechnung over one paid advance of 3,000 € net and a
// supply of 4,000 € net, so 1,000 € net (1,190 € gross) are left, and then a
// credit note on it over net (the price of the whole supply fell).
func cutRemainder(t *testing.T, basis, net, effect string) (s *InvoiceService, advance, rest, credit model.InvoiceView) {
	t.Helper()
	s = receivedService(t)
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: basis, VATPeriod: "monthly"}); err != nil {
		t.Fatal(err)
	}
	advance = advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, advance.Draft.ID, "2026-03-09", "3570.00")
	view, err := s.RemainderDraft([]string{advance.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "4000"}})
	if err != nil {
		t.Fatal(err)
	}
	d := view.Draft
	d.DeliveryDate, d.IssueDate = "2026-06-20", "2026-06-30"
	if rest, err = s.IssueInvoice(d); err != nil {
		t.Fatal(err)
	}
	cv, err := s.CreateCorrectionDraft(rest.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := cv.Draft
	if c.RemainderEffect != model.RemainderCancel {
		t.Fatalf("a correction of a remainder invoice starts as a cancellation, got %q", c.RemainderEffect)
	}
	c.IssueDate = "2026-07-10"
	c.Lines[0].UnitPrice = net
	if effect != "" {
		c.RemainderEffect = effect
	}
	if credit, err = s.IssueInvoice(c); err != nil {
		t.Fatal(err)
	}
	return s, advance, rest, credit
}

// A credit note above what a remainder invoice states is a cut of the price
// (§ 17 Abs. 1 UStG), not a cancellation: the supply was made and billed. The
// advance stays taken over, nothing offers it again, and the tax follows the
// lower price.
func TestACutAboveTheRemainderKeepsTheAdvance(t *testing.T) {
	for _, basis := range []string{"soll", "ist"} {
		t.Run(basis, func(t *testing.T) {
			s, advance, rest, credit := cutRemainder(t, basis, "1500.00", "")
			if credit.Draft.RemainderEffect != model.RemainderReduce {
				t.Fatalf("effect %q, want reduce", credit.Draft.RemainderEffect)
			}
			if cancelled, _ := s.store.CancelledInvoices(); cancelled[rest.Draft.ID] != "" {
				t.Fatalf("remainder invoice counts as cancelled: %v", cancelled)
			}
			if got := finalBalanceOf(t, s, advance.Draft.ID); got.AbsorbedBy != rest.Draft.Number {
				t.Fatalf("advance no longer taken over: %+v", got)
			}
			open, err := s.OpenAdvances(model.InvoiceDraft{Kind: "invoice", Status: "draft", Customer: advance.Draft.Customer, Currency: advance.Draft.Currency})
			if err != nil || len(open) != 0 {
				t.Fatalf("a new invoice for the customer points to the advance again: %d %v", len(open), err)
			}
			if _, err := s.CreateCorrectionDraft(advance.Draft.ID); err == nil {
				t.Fatal("the advance could be credited on its own, the cut would count twice")
			}
			for _, label := range auditLabels(t, s, advance.Draft.ID) {
				if strings.Contains(label, "storniert") {
					t.Fatalf("log says cancelled: %s", label)
				}
			}
			if basis == "soll" {
				r, err := s.FinanceReport("2026-01-01", "2026-12-31")
				if err != nil {
					t.Fatal(err)
				}
				// 3,000 + 1,000 - 1,500 = 2,500 € net at 19 %.
				if r.OutputTax.Amount != "475.00" {
					t.Fatalf("output tax %s, want 475.00", r.OutputTax.Amount)
				}
			}
		})
	}
}

// A credit note over exactly what is left cancels the remainder invoice, as it
// always did, unless the user marks it as a cut: then the advance stays.
func TestACreditOfTheWholeRestCancelsUnlessMarkedAsACut(t *testing.T) {
	s, advance, rest, credit := cutRemainder(t, "soll", "1000.00", "")
	if credit.Draft.RemainderEffect != model.RemainderCancel {
		t.Fatalf("effect %q, want cancel", credit.Draft.RemainderEffect)
	}
	if got := finalBalanceOf(t, s, advance.Draft.ID); got.AbsorbedBy != "" {
		t.Fatalf("cancelled remainder invoice still holds the advance: %+v", got)
	}
	if cancelled, _ := s.store.CancelledInvoices(); cancelled[rest.Draft.ID] != "2026-07-10" {
		t.Fatalf("cancelled: %v", cancelled)
	}

	s, advance, rest, credit = cutRemainder(t, "soll", "1000.00", model.RemainderReduce)
	if credit.Draft.RemainderEffect != model.RemainderReduce {
		t.Fatalf("effect %q, want reduce", credit.Draft.RemainderEffect)
	}
	if got := finalBalanceOf(t, s, advance.Draft.ID); got.AbsorbedBy != rest.Draft.Number {
		t.Fatalf("cut released the advance: %+v", got)
	}
}

// A credit note issued before 1.5.6 carries no effect. It keeps what it did:
// reaching the gross, it cancelled the remainder invoice.
func TestOlderCreditNotesKeepTheirEffect(t *testing.T) {
	s, advance, rest, credit := cutRemainder(t, "soll", "1500.00", "")
	if _, err := s.store.DB().Exec(`UPDATE invoices SET data=json_remove(data,'$.remainderEffect') WHERE id=?`, credit.Draft.ID); err != nil {
		t.Fatal(err)
	}
	if cancelled, _ := s.store.CancelledInvoices(); cancelled[rest.Draft.ID] != "2026-07-10" {
		t.Fatalf("older credit note lost its cancellation: %v", cancelled)
	}
	if got := finalBalanceOf(t, s, advance.Draft.ID); got.AbsorbedBy != "" {
		t.Fatalf("advance: %+v", got)
	}
}
