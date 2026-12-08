package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// issueRemainder issues a Restrechnung over the given advances and a supply of
// 10,000 € plus Umsatzsteuer.
func issueRemainder(t *testing.T, s *InvoiceService, ids ...string) model.InvoiceView {
	t.Helper()
	view, err := s.RemainderDraft(ids, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	d := view.Draft
	d.DeliveryDate = "2026-06-20"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	return issued
}

// auditLabels lists the log entries of one object, oldest first.
func auditLabels(t *testing.T, s *InvoiceService, id string) []string {
	t.Helper()
	entries, err := s.store.AuditEntries(store.AuditFilter{})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].ObjectID == id {
			out = append(out, entries[i].Label+" | "+entries[i].Reason)
		}
	}
	return out
}

func TestRemainderInvoiceCancelledInFullFreesItsAdvances(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")
	rest := issueRemainder(t, s, a1.Draft.ID, a2.Draft.ID)

	view, err := s.CreateCorrectionDraft(rest.Draft.ID)
	if err != nil {
		t.Fatalf("correction of a remainder invoice: %v", err)
	}
	c := view.Draft
	if c.Kind != "credit-note" || c.FinalBilling != nil || c.CorrectsInvoiceID != rest.Draft.ID || len(c.Lines) != 1 || c.Lines[0].UnitPrice != "7000.00" {
		t.Fatalf("correction draft: %+v %+v", c, c.Lines)
	}
	// The draft alone changes nothing.
	if got := finalBalanceOf(t, s, a2.Draft.ID); got.AbsorbedBy != rest.Draft.Number {
		t.Fatalf("a draft freed the advance: %+v", got)
	}
	credit, err := s.IssueInvoice(c)
	if err != nil {
		t.Fatalf("%v: %+v", err, view.Validation)
	}

	// Both advances stand on their own again: the unpaid one is open with its amount.
	if got := finalBalanceOf(t, s, a2.Draft.ID); got.AbsorbedBy != "" || got.Gross != "2380.00" || got.Remaining != "2380.00" {
		t.Errorf("unpaid advance after the cancellation: %+v", got)
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.AbsorbedBy != "" || got.State != "bezahlt" {
		t.Errorf("paid advance after the cancellation: %+v", got)
	}
	for _, id := range []string{a1.Draft.ID, a2.Draft.ID} {
		labels := auditLabels(t, s, id)
		last := labels[len(labels)-1]
		if !strings.Contains(last, "nicht mehr in Rechnung "+rest.Draft.Number+" enthalten, Rechnung storniert | Korrekturgutschrift "+credit.Draft.Number) {
			t.Errorf("log of the advance: %v", labels)
		}
	}
	// The credit note keeps the invoice cancelled, so it stays.
	check, err := s.InvoiceDeletionCheck(credit.Draft.ID)
	if err != nil || check.Allowed || !strings.Contains(strings.Join(check.Blockers, " "), "storniert die Rechnung "+rest.Draft.Number) {
		t.Errorf("deleting the credit note: %+v %v", check, err)
	}
	// Money on the unpaid advance is its own again, and the rest can be billed anew.
	paidOn(t, s, a2.Draft.ID, "2026-07-01", "2380.00")
	options, err := s.RemainderAdvances(a1.Draft.ID)
	if err != nil || len(options) != 2 {
		t.Fatalf("advances to bill again: %+v %v", options, err)
	}
	second := issueRemainder(t, s, a1.Draft.ID, a2.Draft.ID)
	if got := finalBalanceOf(t, s, second.Draft.ID); got.Gross != "5950.00" {
		t.Errorf("the new remainder invoice owes %s, want 5950.00", got.Gross)
	}
	if got := finalBalanceOf(t, s, a2.Draft.ID); got.AbsorbedBy != second.Draft.Number {
		t.Errorf("the advance in the new remainder invoice: %+v", got)
	}
	// One more credit note on the first invoice writes no second entry.
	before := len(auditLabels(t, s, a1.Draft.ID))
	again, err := s.CreateCorrectionDraft(rest.Draft.ID)
	if err == nil {
		if _, err = s.IssueInvoice(again.Draft); err == nil && len(auditLabels(t, s, a1.Draft.ID)) != before {
			t.Errorf("a second credit note logged the advance again: %v", auditLabels(t, s, a1.Draft.ID))
		}
	}
}

func TestRemainderInvoiceCorrectedInPartKeepsItsAdvances(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	rest := issueRemainder(t, s, a1.Draft.ID)
	view, err := s.CreateCorrectionDraft(rest.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := view.Draft
	c.Lines[0].UnitPrice = "1000.00"
	credit, err := s.IssueInvoice(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.AbsorbedBy != rest.Draft.Number {
		t.Errorf("a partial correction freed the advance: %+v", got)
	}
	if _, err = s.CreateCorrectionDraft(a1.Draft.ID); err == nil || !strings.Contains(err.Error(), rest.Draft.Number) {
		t.Errorf("correction of the advance while the invoice stands: %v", err)
	}
	for _, label := range auditLabels(t, s, a1.Draft.ID) {
		if strings.Contains(label, "nicht mehr in Rechnung") {
			t.Errorf("log says the advance is open again: %s", label)
		}
	}
	// A partial credit note cancels nothing, so it can go like any other.
	check, err := s.InvoiceDeletionCheck(credit.Draft.ID)
	if err != nil || strings.Contains(strings.Join(check.Blockers, " "), "storniert die Rechnung") {
		t.Errorf("deleting a partial credit note: %+v %v", check, err)
	}
	// The second credit note completes the cancellation.
	view, err = s.CreateCorrectionDraft(rest.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	c = view.Draft
	// The advance was unpaid, so the remainder invoice states all 10,000 €.
	c.Lines[0].UnitPrice = "9000.00"
	if _, err = s.IssueInvoice(c); err != nil {
		t.Fatal(err)
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.AbsorbedBy != "" {
		t.Errorf("the advance after both credit notes: %+v", got)
	}
}

func TestCancelledRemainderInvoiceCountsLikeAnyOtherInvoice(t *testing.T) {
	// A1 was paid in March, A2 never. The remainder invoice of June is taken back
	// in full in July. Its own amount and the credit note cancel out, and the
	// advances count on their own again: the unpaid one is an open point.
	rest := []taxRate{{Category: "S", Percent: d("19"), Basis: d("7000"), Amount: d("1330")}}
	remainder := finalDocument(model.FinalModeRemainder, rest, "8330", "2026-06-30", took("a1", "3000", "570"), took("a2", "", ""))
	remainder.Cancelled = "2026-07-10"
	credit := issuedTax{ID: "c", Number: "GS-1", Partner: "Kunde", Currency: "EUR", TaxDate: "2026-07-10", IssueDate: "2026-07-10", Credit: true, Correction: true, CorrectsID: "f",
		Gross: d("-8330"), Rates: []taxRate{{Category: "S", Percent: d("19"), Basis: d("-7000"), Amount: d("-1330")}}}
	issued := []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		remainder, credit,
	}
	pays := []store.Payment{pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-08-03", "")}
	soll := finalInputOf("soll", append([]issuedTax(nil), issued...), pays...)
	for id, want := range map[string]string{"2026-03": "570", "2026-06": "1330", "2026-07": "-1330", "2026-08": "380"} {
		assertTax(t, soll, id, want)
	}
	for _, v := range soll.Issued {
		if v.TakenOver != "" {
			t.Errorf("%s is still taken over", v.Number)
		}
	}
	// While nothing came in on it, the unpaid advance is an open point again.
	unpaid := finalInputOf("soll", append([]issuedTax(nil), issued...), pays[0])
	if openIssue(unpaid, "2026-07") == nil {
		t.Error("the unpaid advance is not reported as open again")
	}
}

func TestDatevCancelledRemainderInvoiceBooksTheUnpaidAdvanceBackAgain(t *testing.T) {
	// Ist-Versteuerung: the unpaid advance of 2,380 € was booked whole in May and
	// went back in June, when the remainder invoice took it over. The credit note
	// of July takes the invoice back in full, and the advance is open again.
	rest := []datevTax{tax("S", "19", "7000", "1330")}
	remainder := datevFinal(model.FinalModeRemainder, "2026-06-30", rest, took("a1", "3000", "570"), took("a2", "", ""))
	remainder.Cancelled = "2026-07-10"
	credit := issuedDoc("c", "GS-1", "2026-07-10", rest...)
	credit.Credit, credit.CorrectsID = true, "f"
	in := datevCases("SKR03")
	in.TaxBasis = "ist"
	in.Received = nil
	in.Issued = []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "3000", "570"), datevAdvance("a2", "AR-2", "2026-05-04", "2000", "380"), remainder, credit}
	in.Payments = []store.Payment{pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-08-03", "")}
	applyFinalDatev(in.Issued, in.Payments, nil)
	datevMonth(t, in, "2026-05", "2380")
	datevMonth(t, in, "2026-06", "5950")
	datevMonth(t, in, "2026-07", "-5950")
	datevMonth(t, in, "2026-08", "0")
	p := month("2026-07")
	in.From, in.To = p.From, p.To
	if datevIssue(buildDatevExport(in).Preview, "final_advance_reopened") == nil {
		t.Error("the advance booked back again is not on the checklist")
	}
	p = month("2026-06")
	in.From, in.To = p.From, p.To
	if datevIssue(buildDatevExport(in).Preview, "final_advance_reversed") == nil {
		t.Error("the reversal of June is gone")
	}
}
