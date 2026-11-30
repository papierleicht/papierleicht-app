package service

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// The example of these tests: a supply on 15 June, an advance of 3,570 € and the
// remaining invoice over 8,330 €.
func suppliedInput(on string, payments ...store.Payment) financeInput {
	in := advanceInput(payments...)
	in.Issued[0].SuppliedOn = on
	in.Issued[0].Planned = "2026-06-15"
	return in
}

func advanceCredit(id, date, net, vat, gross string) issuedTax {
	c := advanceInvoice()
	c.ID, c.Number, c.Credit, c.Correction, c.CorrectsID, c.IssueDate = id, "GS-"+id, true, true, "a", date
	c.Gross = d(gross).Neg()
	c.Rates = []taxRate{{Category: "S", Percent: d("19"), Basis: d(net).Neg(), Amount: d(vat).Neg()}}
	return c
}

func TestUnpaidAdvanceCountsWithTheSupply(t *testing.T) {
	in := suppliedInput("2026-06-15")
	assertTax(t, in, "2026-03", "0")
	assertTax(t, in, "2026-06", "1900")
	assertTax(t, in, "2026-07", "0")
	if openIssue(in, "2026-06") != nil {
		t.Fatal("the tax of a supplied advance no longer waits for the payment")
	}
}

func TestAdvancePaidAfterTheSupplyCountsWithTheSupply(t *testing.T) {
	in := suppliedInput("2026-06-15", pay("p", "a", "outgoing", "3570.00", "2026-07-02", ""))
	assertTax(t, in, "2026-06", "1900")
	assertTax(t, in, "2026-07", "0")
}

func TestAdvancePaidBeforeTheSupplyStaysWithThePayment(t *testing.T) {
	in := suppliedInput("2026-06-15", pay("p", "a", "outgoing", "3570.00", "2026-03-10", ""))
	assertTax(t, in, "2026-03", "570")
	assertTax(t, in, "2026-06", "1330")
	in = suppliedInput("2026-06-15", pay("p", "a", "outgoing", "1190.00", "2026-03-10", ""), pay("q", "a", "outgoing", "2380.00", "2026-08-10", ""))
	assertTax(t, in, "2026-03", "190")
	assertTax(t, in, "2026-06", "1710")
	assertTax(t, in, "2026-08", "0")
	// Money on the day of the supply.
	in = suppliedInput("2026-06-15", pay("p", "a", "outgoing", "3570.00", "2026-06-15", ""))
	assertTax(t, in, "2026-06", "1900")
}

func TestAdvanceCentsAddUpWithTheSupply(t *testing.T) {
	in := suppliedInput("2026-06-15", pay("p", "a", "outgoing", "1000.01", "2026-03-10", ""), pay("q", "a", "outgoing", "1000.01", "2026-04-10", ""))
	sum := d("0")
	for _, id := range []string{"2026-03", "2026-04", "2026-06"} {
		p := month(id)
		in.From, in.To = p.From, p.To
		sum = sum.Add(d(buildFinanceReport(in).OutputTax.Amount))
	}
	if !sum.Equal(d("1900")) {
		t.Fatalf("tax adds up to %s", sum)
	}
}

func TestSuppliedAdvanceOverpaidLaterIsReported(t *testing.T) {
	in := suppliedInput("2026-06-15", pay("p", "a", "outgoing", "4000.00", "2026-07-02", ""))
	assertTax(t, in, "2026-07", "0")
	in.From, in.To = "2026-07-01", "2026-07-31"
	if !hasIssue(buildFinanceReport(in), "issued_advance_overpaid") {
		t.Fatal("overpayment after the supply not reported")
	}
}

func TestCreditNoteOnASuppliedAdvance(t *testing.T) {
	run := func(name string, in financeInput, want map[string]string) {
		t.Run(name, func(t *testing.T) {
			applyCorrectionDates(in.Issued)
			for id, tax := range want {
				assertTax(t, in, id, tax)
			}
		})
	}
	// Cancelled unpaid before the supply: nothing but the remaining invoice.
	in := suppliedInput("2026-06-15")
	in.Issued = append(in.Issued, advanceCredit("c", "2026-05-02", "3000", "570", "3570"))
	run("unpaid, credited before", in, map[string]string{"2026-05": "0", "2026-06": "1330"})

	// Cancelled unpaid after the supply: goes back with the credit note.
	in = suppliedInput("2026-06-15")
	in.Issued = append(in.Issued, advanceCredit("c", "2026-08-02", "3000", "570", "3570"))
	run("unpaid, credited after", in, map[string]string{"2026-06": "1900", "2026-08": "-570"})

	// Paid: goes back with the payout only (Abschnitt 17.1 Abs. 2 UStAE).
	in = suppliedInput("2026-06-15", pay("p", "a", "outgoing", "3570.00", "2026-03-10", ""), pay("o", "c", "outgoing", "3570.00", "2026-09-05", ""))
	in.Issued = append(in.Issued, advanceCredit("c", "2026-08-02", "3000", "570", "3570"))
	run("paid, repaid in September", in, map[string]string{"2026-03": "570", "2026-06": "1330", "2026-08": "0", "2026-09": "-570"})

	// A partial credit note takes the unpaid part first.
	in = suppliedInput("2026-06-15", pay("p", "a", "outgoing", "2380.00", "2026-03-10", ""))
	in.Issued = append(in.Issued, advanceCredit("c", "2026-08-02", "1000", "190", "1190"))
	run("partly paid, partly credited", in, map[string]string{"2026-03": "380", "2026-06": "1520", "2026-08": "-190"})
}

func plannedIssue(in financeInput, id string) bool {
	p := month(id)
	in.From, in.To = p.From, p.To
	for _, i := range buildVATReturn(in, p, taxSetup(in.Settings, in.SmallBusiness)).Issues {
		if i.Code == "issued_advance_due" {
			return hasIssue(buildFinanceReport(in), "issued_advance_due")
		}
	}
	return false
}

func TestPassedSupplyDateAsksForTheSupply(t *testing.T) {
	if plannedIssue(suppliedInput(""), "2026-05") {
		t.Fatal("asked before the date")
	}
	if !plannedIssue(suppliedInput(""), "2026-06") || !plannedIssue(suppliedInput(""), "2026-09") {
		t.Fatal("an unpaid advance must ask once its date has passed")
	}
	if plannedIssue(suppliedInput("2026-06-15"), "2026-06") {
		t.Fatal("answered, still asked")
	}
	onTime := suppliedInput("", pay("p", "a", "outgoing", "3570.00", "2026-03-10", ""))
	if plannedIssue(onTime, "2026-06") {
		t.Fatal("paid before the date: nothing to ask")
	}
	late := suppliedInput("", pay("p", "a", "outgoing", "3570.00", "2026-07-02", ""))
	if !plannedIssue(late, "2026-06") || !plannedIssue(late, "2026-07") || plannedIssue(late, "2026-09") {
		t.Fatal("paid after the date: ask in the period of the date and of the payment only")
	}
	cancelled := suppliedInput("")
	cancelled.Issued = append(cancelled.Issued, advanceCredit("c", "2026-05-02", "3000", "570", "3570"))
	if plannedIssue(cancelled, "2026-06") {
		t.Fatal("a cancelled advance asks nothing")
	}
	noDate := suppliedInput("")
	noDate.Issued[0].Planned = ""
	if plannedIssue(noDate, "2026-06") {
		t.Fatal("no date on the invoice, nothing to derive")
	}
	ist := suppliedInput("")
	ist.Settings.TaxBasis = "ist"
	if plannedIssue(ist, "2026-06") {
		t.Fatal("Ist-Versteuerung does not need the supply")
	}
	small := suppliedInput("")
	small.SmallBusiness = true
	if plannedIssue(small, "2026-06") {
		t.Fatal("small businesses report no tax")
	}
}

func TestSupplyChangesNothingUnderIst(t *testing.T) {
	with := suppliedInput("2026-06-15", pay("p", "a", "outgoing", "1190.00", "2026-07-10", ""))
	with.Settings.TaxBasis = "ist"
	assertTax(t, with, "2026-06", "0")
	assertTax(t, with, "2026-07", "190")
}

func TestSupplyRecordedAfterClosingIsReported(t *testing.T) {
	in := suppliedInput("2026-06-15")
	in.Issued[0].SuppliedRecordedAt = "2026-08-01T10:00:00Z"
	in.Locks = []store.PeriodLock{{ID: "l", From: "2026-06-01", To: "2026-06-30", At: "2026-07-15T10:00:00Z"}}
	in.From, in.To = "2026-06-01", "2026-06-30"
	if !hasIssue(buildFinanceReport(in), "issued_advance_late") {
		t.Fatal("supply recorded after the closing not reported")
	}
	in.Issued[0].SuppliedRecordedAt = "2026-07-01T10:00:00Z"
	if hasIssue(buildFinanceReport(in), "issued_advance_late") {
		t.Fatal("recorded before the closing, reported as late")
	}
}

func TestDatevBooksTheSupplyLikeTheVoranmeldung(t *testing.T) {
	cases := []struct {
		name     string
		payments []store.Payment
		months   map[string]string
	}{
		{"unbezahlt", nil, map[string]string{"2026-03": "0", "2026-06": "11900", "2026-07": "0"}},
		{"nach der Leistung bezahlt", []store.Payment{pay("p", "a", "outgoing", "3570.00", "2026-07-02", "")}, map[string]string{"2026-06": "11900", "2026-07": "0"}},
		{"teils vorher", []store.Payment{pay("p", "a", "outgoing", "1190.00", "2026-03-10", "")}, map[string]string{"2026-03": "1190", "2026-06": "10710"}},
	}
	for _, c := range cases {
		for id, want := range c.months {
			in := advanceDatevInput(c.payments...)
			in.Issued[0].SuppliedOn = "2026-06-15"
			p := month(id)
			in.From, in.To = p.From, p.To
			b := buildDatevExport(in)
			if got := datevGross(b); !got.Equal(d(want)) {
				t.Errorf("%s %s: %s, erwartet %s", c.name, id, got, want)
			}
			for _, i := range b.Preview.Issues {
				if i.Code == "issued_advance_open" {
					t.Errorf("%s %s: supplied advance reported as missing", c.name, id)
				}
			}
			for _, row := range b.Bookings {
				if strings.HasPrefix(row.Text, "Anzahlung ") && id == "2026-06" && row.Date.Format("2006-01-02") != "2026-06-15" {
					t.Errorf("%s: booked on %s", c.name, row.Date)
				}
			}
		}
	}
}

func TestSuppliedAdvanceLeavesNoTaxToCome(t *testing.T) {
	v := advanceInvoice()
	issued := map[string]issuedTax{"a": v}
	e := FinanceEntry{Kind: "invoice", ID: "a"}
	if _, vat, _ := openShares(financeInput{}, issued, e, d("3570"), false); !vat.Equal(d("570")) {
		t.Fatalf("tax to come %s", vat)
	}
	v.SuppliedOn = "2026-06-15"
	issued["a"] = v
	if _, vat, _ := openShares(financeInput{}, issued, e, d("3570"), false); !vat.IsZero() {
		t.Fatalf("tax counted twice: %s", vat)
	}
}

func TestSetInvoiceSuppliedThroughTheService(t *testing.T) {
	s := newTestService(t)
	draft := testDraft()
	draft.AdvancePayment = true
	saved, err := s.SaveInvoice(draft)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := s.IssueInvoice(saved.Draft)
	if err != nil {
		t.Fatal(err)
	}
	id := issued.Draft.ID
	for _, bad := range []string{"15.06.2026", time.Now().AddDate(0, 0, 1).Format(time.DateOnly)} {
		if err = s.SetInvoiceSupplied(id, bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if err = s.SetInvoiceSupplied(id, "2026-06-15"); err != nil {
		t.Fatal(err)
	}
	docs, err := s.store.IssuedDocuments()
	if err != nil || issuedFromDocument(docs[0]).SuppliedOn != "2026-06-15" || issuedDatevDoc(docs[0]).SuppliedOn != "2026-06-15" {
		t.Fatalf("day lost: %v", err)
	}
	check, err := s.InvoiceDeletionCheck(id)
	if err != nil || check.Allowed {
		t.Fatalf("the day of the supply entered the books: %+v %v", check, err)
	}
	correction, err := s.CreateCorrectionDraft(id)
	if err != nil || correction.Draft.SuppliedOn != "" {
		t.Fatalf("the credit note carries the day: %v", err)
	}
	if err = s.SetInvoiceSupplied(id, ""); err != nil {
		t.Fatal(err)
	}
	// Issued before the day can be taken back, so the invoice may go again.
	if check, _ = s.InvoiceDeletionCheck(id); check.Allowed == (len(check.Blockers) > 0) {
		t.Fatalf("%+v", check)
	}
}

func TestDatevReportsAnOverpaymentAfterTheSupply(t *testing.T) {
	in := advanceDatevInput(pay("p", "a", "outgoing", "4000.00", "2026-07-02", ""))
	in.Issued[0].SuppliedOn = "2026-06-15"
	in.From, in.To = "2026-07-01", "2026-07-31"
	if datevIssue(buildDatevExport(in).Preview, "issued_advance_overpaid") == nil {
		t.Fatal("overpayment not reported")
	}
}

func TestOneHintPerAdvance(t *testing.T) {
	in := suppliedInput("")
	in.From, in.To = "2026-06-01", "2026-06-30"
	r := buildFinanceReport(in)
	if !hasIssue(r, "issued_advance_due") || hasIssue(r, "issued_advance_open") {
		t.Fatalf("%+v", r.Issues)
	}
}

// Whatever was paid, refunded or credited when: a supplied advance reports its
// whole amount once, less what its credit notes take back.
func TestSuppliedAdvanceAddsUpToTheInvoice(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	day := func() string {
		return time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, rnd.IntN(250)).Format(time.DateOnly)
	}
	for range 3000 {
		original := advanceDoc{ID: "a", IssueDate: "2026-03-01", SuppliedOn: "2026-06-15", Gross: d("3570")}
		all, payments := []advanceDoc{original}, []store.Payment{}
		credited := decimal.Zero
		for i := range rnd.IntN(3) {
			gross := decimal.NewFromInt(int64(1 + rnd.IntN(1700)))
			credited = credited.Add(gross)
			all = append(all, advanceDoc{ID: fmt.Sprint("c", i), CorrectsID: "a", IssueDate: day(), Credit: true, Gross: gross})
		}
		for i := range rnd.IntN(5) {
			payments = append(payments, pay(fmt.Sprint("p", i), all[rnd.IntN(len(all))].ID, "outgoing", decimal.New(int64(rnd.IntN(250000)), -2).StringFixed(2), day(), ""))
		}
		sums := map[string]decimal.Decimal{}
		for _, doc := range all {
			for _, part := range advanceSchedule(doc, all, payments) {
				sums[doc.ID] = sums[doc.ID].Add(part.of(doc.Gross))
			}
		}
		if !sums["a"].Equal(original.Gross) {
			t.Fatalf("advance adds up to %s: %+v", sums["a"], payments)
		}
		taken := decimal.Zero
		for _, doc := range all[1:] {
			if sum := sums[doc.ID]; sum.IsNegative() || sum.GreaterThan(doc.Gross) {
				t.Fatalf("credit note of %s takes back %s: %+v", doc.Gross, sum, payments)
			}
			taken = taken.Add(sums[doc.ID])
		}
		// Unpaid money a credit note covers never stays taxed.
		unpaid := original.Gross.Sub(advancePaid(original, payments, allDates))
		if least := decimal.Min(credited, unpaid); taken.LessThan(least.Sub(d("0.05"))) {
			t.Fatalf("credited %s, unpaid %s, taken back %s: %+v", credited, unpaid, taken, payments)
		}
	}
}
