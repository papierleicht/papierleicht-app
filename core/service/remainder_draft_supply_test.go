package service

import (
	"testing"

	"papierleicht.de/core/model"
)

// The remainder invoice bills the supply: its draft states the day the
// advances recorded as the day of the supply, not the day they planned.
func TestRemainderDraftStatesTheDayOfTheSupply(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	totals := []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}}

	view, err := s.RemainderDraft([]string{a1.Draft.ID, a2.Draft.ID}, totals)
	if err != nil {
		t.Fatal(err)
	}
	if view.Draft.DeliveryDate != "2026-06-20" || view.Draft.SuppliedOn != "" {
		t.Errorf("without a recorded day: delivery %q, supplied %q, want the planned day", view.Draft.DeliveryDate, view.Draft.SuppliedOn)
	}
	if err = s.DeleteDraft(view.Draft.ID); err != nil {
		t.Fatal(err)
	}

	for id, day := range map[string]string{a1.Draft.ID: "2026-06-12", a2.Draft.ID: "2026-06-18"} {
		if err = s.SetInvoiceSupplied(id, day); err != nil {
			t.Fatal(err)
		}
	}
	if view, err = s.RemainderDraft([]string{a1.Draft.ID, a2.Draft.ID}, totals); err != nil {
		t.Fatal(err)
	}
	if view.Draft.DeliveryDate != "2026-06-18" || view.Draft.SuppliedOn != "" {
		t.Errorf("recorded days: delivery %q, supplied %q, want the later day 2026-06-18", view.Draft.DeliveryDate, view.Draft.SuppliedOn)
	}
}

// A module links its records to the invoices it made; the remainder draft
// keeps only the core's own links of the advance, like a copy.
func TestRemainderDraftLeavesTheLinksOfModules(t *testing.T) {
	s := receivedService(t)
	d := testDraft()
	d.Number, d.IssueDate, d.DeliveryDate, d.AdvancePayment = "AR-1", "2026-03-02", "2026-06-20", true
	d.Lines[0].Quantity, d.Lines[0].Unit, d.Lines[0].UnitPrice = "1", "C62", "3000"
	d.Links = []model.Link{{Kind: "ext:projects:project", ID: "p1", Label: "Projekt Bad"}}
	advance, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(advance.Draft.Links) != 1 {
		t.Fatalf("the advance lost its link: %+v", advance.Draft.Links)
	}
	view, err := s.RemainderDraft([]string{advance.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Draft.Links) != 0 {
		t.Errorf("the remainder draft took over %+v", view.Draft.Links)
	}
}
