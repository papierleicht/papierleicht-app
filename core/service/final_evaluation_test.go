package service

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// The examples of the concept: a supply of 10,000 € plus 1,900 € on 20 June,
// advances A1 of 3,570 € (paid 9 March) and A2 of 2,380 € (paid 12 May).

func advanceDocument(id, number, issued string, net, tax, gross string) issuedTax {
	return issuedTax{ID: id, Number: number, Partner: "Kunde", Currency: "EUR", TaxDate: "2026-06-20", IssueDate: issued, Advance: true, Gross: d(gross),
		Rates: []taxRate{{Category: "S", Percent: d("19"), Basis: d(net), Amount: d(tax)}}}
}

// finalDocument is an issued final or remainder invoice; taken says what it took
// over from each advance when it was issued.
func finalDocument(mode string, rates []taxRate, gross, issued string, taken ...model.FinalAdvance) issuedTax {
	return issuedTax{ID: "f", Number: "SR-1", Partner: "Kunde", Currency: "EUR", TaxDate: "2026-06-20", IssueDate: issued, Gross: d(gross), Rates: rates,
		Billing: &model.FinalBilling{Mode: mode, Advances: taken}}
}

func took(id, net, tax string) model.FinalAdvance {
	a := model.FinalAdvance{InvoiceID: id}
	if net != "" {
		a.Groups = []model.FinalGroup{{Category: "S", Rate: "19.00", Basis: net, Tax: tax}}
	}
	return a
}

func finalInputOf(basis string, issued []issuedTax, payments ...store.Payment) financeInput {
	in := baseInput()
	in.Settings.TaxBasis = basis
	in.Issued = issued
	in.Overview = store.PaymentOverview{Payments: payments}
	applyFinalBilling(in.Issued, in.Overview.Payments)
	return in
}

func wholeSupply() []taxRate {
	return []taxRate{{Category: "S", Percent: d("19"), Basis: d("10000"), Amount: d("1900")}}
}

func TestFinalInvoiceSollCountsAdvancesWithThePaymentAndTheRestWithTheSupply(t *testing.T) {
	in := finalInputOf("soll", []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		finalDocument(model.FinalModeFinal, wholeSupply(), "11900", "2026-06-30", took("a1", "3000", "570"), took("a2", "2000", "380")),
	}, pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-05-12", ""))
	for id, want := range map[string]string{"2026-03": "570", "2026-05": "380", "2026-06": "950", "2026-07": "0"} {
		assertTax(t, in, id, want)
	}
}

func TestFinalInvoiceSollCountsAnUnpaidAdvanceWithTheSupply(t *testing.T) {
	in := finalInputOf("soll", []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		finalDocument(model.FinalModeFinal, wholeSupply(), "11900", "2026-06-30", took("a1", "3000", "570"), took("a2", "", "")),
	}, pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""))
	for id, want := range map[string]string{"2026-03": "570", "2026-05": "0", "2026-06": "1330", "2026-07": "0"} {
		assertTax(t, in, id, want)
	}
	// What is unpaid is part of the invoice and no longer an open point of the advance.
	if openIssue(in, "2026-06") != nil {
		t.Error("the unpaid advance is still reported as open")
	}
}

func TestFinalInvoiceSollCountsAnAdvancePaidAfterTheSupplyWithTheSupply(t *testing.T) {
	in := finalInputOf("soll", []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		finalDocument(model.FinalModeFinal, wholeSupply(), "11900", "2026-07-05", took("a1", "3000", "570"), took("a2", "2000", "380")),
	}, pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-07-02", ""))
	for id, want := range map[string]string{"2026-03": "570", "2026-06": "1330", "2026-07": "0"} {
		assertTax(t, in, id, want)
	}
}

func TestFinalInvoiceIstCountsTheRestWithThePaymentOnTheInvoice(t *testing.T) {
	// The advances stay with their payments, the invoice owes 5,950 and pays it in July.
	in := finalInputOf("ist", []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		finalDocument(model.FinalModeFinal, wholeSupply(), "11900", "2026-06-30", took("a1", "3000", "570"), took("a2", "2000", "380")),
	}, pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-05-12", ""), pay("p3", "f", "outgoing", "5950.00", "2026-07-14", ""))
	for id, want := range map[string]string{"2026-03": "570", "2026-05": "380", "2026-06": "0", "2026-07": "950"} {
		assertTax(t, in, id, want)
	}
}

func TestFinalInvoiceIstSplitsAnUnpaidAdvanceOverThePaymentsOnTheInvoice(t *testing.T) {
	in := finalInputOf("ist", []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		finalDocument(model.FinalModeFinal, wholeSupply(), "11900", "2026-06-30", took("a1", "3000", "570"), took("a2", "", "")),
	}, pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p3", "f", "outgoing", "4165.00", "2026-07-14", ""), pay("p4", "f", "outgoing", "4165.00", "2026-08-14", ""))
	for id, want := range map[string]string{"2026-03": "570", "2026-07": "665", "2026-08": "665"} {
		assertTax(t, in, id, want)
	}
}

func TestRemainderInvoiceCountsWhatItStatesAndTheAdvancesTheirPayments(t *testing.T) {
	rest := []taxRate{{Category: "S", Percent: d("19"), Basis: d("5000"), Amount: d("950")}}
	issued := []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
		finalDocument(model.FinalModeRemainder, rest, "5950", "2026-06-30", took("a1", "3000", "570"), took("a2", "2000", "380")),
	}
	pays := []store.Payment{pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-05-12", ""), pay("p3", "f", "outgoing", "5950.00", "2026-07-14", "")}
	soll := finalInputOf("soll", issued, pays...)
	for id, want := range map[string]string{"2026-03": "570", "2026-05": "380", "2026-06": "950", "2026-07": "0"} {
		assertTax(t, soll, id, want)
	}
	ist := finalInputOf("ist", append([]issuedTax(nil), issued...), pays...)
	for id, want := range map[string]string{"2026-03": "570", "2026-05": "380", "2026-06": "0", "2026-07": "950"} {
		assertTax(t, ist, id, want)
	}
}

func TestRemainderInvoiceCountsAPaymentEnteredAgainOnce(t *testing.T) {
	// The payment on the advance was taken back and entered again with a day after
	// the remainder invoice. Its tax counts with the supply under Soll-Versteuerung
	// and with the payment under Ist-Versteuerung, not twice and not never.
	rest := []taxRate{{Category: "S", Percent: d("19"), Basis: d("7000"), Amount: d("1330")}}
	issued := []issuedTax{
		advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
		finalDocument(model.FinalModeRemainder, rest, "8330", "2026-06-30", took("a1", "3000", "570")),
	}
	revoked := pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", "")
	revoked.RevokedAt = "2026-07-02T09:00:00Z"
	pays := []store.Payment{revoked, pay("p2", "a1", "outgoing", "3570.00", "2026-07-03", "")}
	soll := finalInputOf("soll", append([]issuedTax(nil), issued...), pays...)
	for id, want := range map[string]string{"2026-03": "0", "2026-06": "1900", "2026-07": "0"} {
		assertTax(t, soll, id, want)
	}
	ist := finalInputOf("ist", append([]issuedTax(nil), issued...), pays...)
	for id, want := range map[string]string{"2026-03": "0", "2026-06": "0", "2026-07": "570"} {
		assertTax(t, ist, id, want)
	}
	// Until it is entered again the supply counts without it.
	open := finalInputOf("soll", append([]issuedTax(nil), issued...), revoked)
	assertTax(t, open, "2026-06", "1330")
}

func TestFinalInvoiceMixedRatesCountEachGroup(t *testing.T) {
	// 6,000 at 19 % and 4,000 at 7 %: 11,420 €. The advance of 4,640 € paid in March.
	rates := []taxRate{
		{Category: "S", Percent: d("19"), Basis: d("6000"), Amount: d("1140")},
		{Category: "S", Percent: d("7"), Basis: d("4000"), Amount: d("280")},
	}
	advance := issuedTax{ID: "a", Number: "AR-1", Partner: "Kunde", Currency: "EUR", TaxDate: "2026-06-20", IssueDate: "2026-03-02", Advance: true, Gross: d("4640"),
		Rates: []taxRate{{Category: "S", Percent: d("19"), Basis: d("3000"), Amount: d("570")}, {Category: "S", Percent: d("7"), Basis: d("1000"), Amount: d("70")}}}
	billed := model.FinalAdvance{InvoiceID: "a", Groups: []model.FinalGroup{
		{Category: "S", Rate: "19.00", Basis: "3000", Tax: "570"}, {Category: "S", Rate: "7.00", Basis: "1000", Tax: "70"}}}
	in := finalInputOf("soll", []issuedTax{advance, finalDocument(model.FinalModeFinal, rates, "11420", "2026-06-30", billed)},
		pay("p", "a", "outgoing", "4640.00", "2026-03-09", ""))
	assertTax(t, in, "2026-03", "640")
	assertTax(t, in, "2026-06", "780") // 570 + 210 left of 1,140 + 280
	// The Voranmeldung names the bases per rate: 3,000 at 19 % and 3,000 at 7 % in June.
	p := month("2026-06")
	in.From, in.To = p.From, p.To
	v := buildVATReturn(in, p, taxSetup(in.Settings, in.SmallBusiness))
	if kzAmount(v, "81") != "3000" || kzAmount(v, "86") != "3000" {
		t.Errorf("bases in June: Kz 81 %s, Kz 86 %s", kzAmount(v, "81"), kzAmount(v, "86"))
	}
}

// TestFinalInvoiceSumsOfAllPeriodsAreTheSupply holds the evaluations to the
// invariant of the arithmetic: whatever the advances paid and when, the tax over
// all months is the tax of the supply.
func TestFinalInvoiceSumsOfAllPeriodsAreTheSupply(t *testing.T) {
	for _, basis := range []string{"soll", "ist"} {
		for _, late := range []string{"2026-04-10", "2026-07-02"} {
			in := finalInputOf(basis, []issuedTax{
				advanceDocument("a1", "AR-1", "2026-03-02", "3000", "570", "3570"),
				advanceDocument("a2", "AR-2", "2026-05-04", "2000", "380", "2380"),
				finalDocument(model.FinalModeFinal, wholeSupply(), "11900", "2026-07-05", took("a1", "3000", "570"), took("a2", "2000", "380")),
			}, pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", late, ""),
				pay("p3", "f", "outgoing", "2000.00", "2026-07-20", ""), pay("p4", "f", "outgoing", "3950.00", "2026-08-20", ""))
			total := d("0")
			for m := 1; m <= 12; m++ {
				id := "2026-" + twoDigits(m)
				p := month(id)
				in.From, in.To = p.From, p.To
				total = total.Add(d(buildFinanceReport(in).OutputTax.Amount))
			}
			if !total.Equal(d("1900")) {
				t.Errorf("%s, advance paid %s: tax over the year is %s, want 1900", basis, late, total)
			}
		}
	}
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// The export books by the day of the invoice. A final invoice books what is left
// of each group after the advances; an advance booked whole gets its unpaid part
// back on the day of that invoice.

func finalDatevInput(basis string, advances []datevDoc, final datevDoc, payments ...store.Payment) datevInput {
	in := datevCases("SKR03")
	in.TaxBasis = basis
	in.Received = nil
	in.Issued = append(advances, final)
	in.Payments = payments
	applyFinalDatev(in.Issued, in.Payments, nil)
	return in
}

func datevAdvance(id, number, date, net, vat string) datevDoc {
	a := issuedDoc(id, number, date, tax("S", "19", net, vat))
	a.Advance = true
	return a
}

func datevFinal(mode, date string, taxes []datevTax, taken ...model.FinalAdvance) datevDoc {
	f := issuedDoc("f", "SR-1", date, taxes...)
	f.Billing = &model.FinalBilling{Mode: mode, Advances: taken}
	return f
}

func datevMonth(t *testing.T, in datevInput, id, want string) {
	t.Helper()
	p := month(id)
	in.From, in.To = p.From, p.To
	if got := datevGross(buildDatevExport(in)); !got.Equal(d(want)) {
		t.Errorf("DATEV %s: %s, erwartet %s", id, got, want)
	}
}

func TestDatevFinalInvoiceBooksWhatIsLeftAfterTheAdvances(t *testing.T) {
	whole := []datevTax{tax("S", "19", "10000", "1900")}
	for _, basis := range []string{"soll", "ist"} {
		in := finalDatevInput(basis, []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "3000", "570"), datevAdvance("a2", "AR-2", "2026-05-04", "2000", "380")},
			datevFinal(model.FinalModeFinal, "2026-06-30", whole, took("a1", "3000", "570"), took("a2", "2000", "380")),
			pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-05-12", ""))
		datevMonth(t, in, "2026-03", "3570")
		datevMonth(t, in, "2026-05", "2380")
		datevMonth(t, in, "2026-06", "5950")
	}
}

func TestDatevFinalInvoiceTakesAnUnpaidAdvanceBackFromTheAdvance(t *testing.T) {
	whole := []datevTax{tax("S", "19", "10000", "1900")}
	taken := []model.FinalAdvance{took("a1", "3000", "570"), took("a2", "", "")}
	pays := []store.Payment{pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", "")}
	// Soll: the unpaid advance was never booked, the invoice books it with the rest.
	soll := finalDatevInput("soll", []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "3000", "570"), datevAdvance("a2", "AR-2", "2026-05-04", "2000", "380")},
		datevFinal(model.FinalModeFinal, "2026-06-30", whole, taken...), pays...)
	datevMonth(t, soll, "2026-03", "3570")
	datevMonth(t, soll, "2026-05", "0")
	datevMonth(t, soll, "2026-06", "8330")
	// Ist: the advance was booked whole in May. It goes back in June and the
	// invoice books 8,330; what stays is the 5,950 still owed.
	ist := finalDatevInput("ist", []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "3000", "570"), datevAdvance("a2", "AR-2", "2026-05-04", "2000", "380")},
		datevFinal(model.FinalModeFinal, "2026-06-30", whole, taken...), pays...)
	datevMonth(t, ist, "2026-05", "2380")
	datevMonth(t, ist, "2026-06", "5950")
	p := month("2026-06")
	ist.From, ist.To = p.From, p.To
	if datevIssue(buildDatevExport(ist).Preview, "final_advance_reversed") == nil {
		t.Error("the reversal is not on the checklist")
	}
}

func TestDatevRemainderInvoiceBooksWhatItStates(t *testing.T) {
	rest := []datevTax{tax("S", "19", "5000", "950")}
	in := finalDatevInput("ist", []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "3000", "570"), datevAdvance("a2", "AR-2", "2026-05-04", "2000", "380")},
		datevFinal(model.FinalModeRemainder, "2026-06-30", rest, took("a1", "3000", "570"), took("a2", "2000", "380")),
		pay("p1", "a1", "outgoing", "3570.00", "2026-03-09", ""), pay("p2", "a2", "outgoing", "2380.00", "2026-05-12", ""))
	datevMonth(t, in, "2026-06", "5950")
}

func TestDatevFinalInvoiceFullyPaidByAdvancesHasNothingLeftToBook(t *testing.T) {
	in := finalDatevInput("ist", []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "10000", "1900")},
		datevFinal(model.FinalModeFinal, "2026-06-30", []datevTax{tax("S", "19", "10000", "1900")}, took("a1", "10000", "1900")),
		pay("p1", "a1", "outgoing", "11900.00", "2026-03-09", ""))
	p := month("2026-06")
	in.From, in.To = p.From, p.To
	b := buildDatevExport(in)
	if datevIssue(b.Preview, "zero_amount") != nil || !datevGross(b).IsZero() {
		t.Errorf("nothing is left to book: %+v", b.Preview.Issues)
	}
}

func TestDatevRemainderInvoiceDoesNotBookASkontoBackTwice(t *testing.T) {
	// Ist: AR-1 was booked whole in March; the customer paid 3,498.60 and took
	// 71.40 Skonto. The firm books the Skonto (payment_adjustment), so the
	// invoice that takes AR-1 over books nothing back against it.
	rest := []datevTax{tax("S", "19", "7000", "1330")}
	in := datevCases("SKR03")
	in.TaxBasis = "ist"
	in.Received = nil
	in.Issued = []datevDoc{datevAdvance("a1", "AR-1", "2026-03-02", "3000", "570"),
		datevFinal(model.FinalModeRemainder, "2026-06-30", rest, took("a1", "2940", "558.60"))}
	in.Payments = []store.Payment{pay("p1", "a1", "outgoing", "3498.60", "2026-03-09", "")}
	skonto := pay("s1", "a1", "outgoing", "71.40", "2026-03-09", "")
	skonto.Method, skonto.Source = model.PaymentDiscount, "manual"
	in.Adjustments = []store.Payment{skonto}
	applyFinalDatev(in.Issued, in.Payments, in.Adjustments)
	if len(in.Issued[0].Reversal) != 0 {
		t.Errorf("the Skonto is booked back: %+v", in.Issued[0].Reversal)
	}
	datevMonth(t, in, "2026-06", "8330")
}
