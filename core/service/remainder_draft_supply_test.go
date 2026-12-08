package service

import "testing"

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
