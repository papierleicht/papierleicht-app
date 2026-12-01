package service

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func adjustmentInput(basis, method string) financeInput {
	in := baseInput()
	in.Settings.TaxBasis = basis
	in.Issued = []issuedTax{invoice19("a", "RE-1", "2026-09-09")}
	in.Overview.Adjustments = []store.Payment{{ID: "adj1", InvoiceID: "a", Direction: "outgoing", Amount: "595.00", Currency: "EUR", Date: "2026-10-15", Method: method, Reason: "x"}}
	in.Issued = append(in.Issued, adjustmentCorrections(in)...)
	return in
}

func TestWriteOffCorrectsTheTaxInItsOwnPeriodUnderSoll(t *testing.T) {
	for _, method := range []string{model.PaymentWriteOff, model.PaymentDiscount} {
		in := adjustmentInput("soll", method)
		if len(in.Issued) != 2 {
			t.Fatalf("%s: corrections %+v", method, in.Issued)
		}
		c := in.Issued[1]
		if !c.Credit || c.TaxDate != "2026-10-15" || !c.Gross.Equal(d("-595")) || len(c.Rates) != 1 || !c.Rates[0].Basis.Equal(d("-500")) || !c.Rates[0].Amount.Equal(d("-95")) {
			t.Fatalf("%s: correction %+v", method, c)
		}
		// The invoice stays in September, the correction counts in October.
		if r := buildFinanceReport(in); !d(r.OutputTax.Amount).Equal(d("-95")) {
			t.Fatalf("%s: October output tax %s", method, r.OutputTax.Amount)
		}
		in.From, in.To = "2026-09-01", "2026-09-30"
		if r := buildFinanceReport(in); !d(r.OutputTax.Amount).Equal(d("190")) {
			t.Fatalf("%s: September output tax %s", method, r.OutputTax.Amount)
		}
		sales, _, _ := vatRecords(in)
		sum := d("0")
		for _, v := range sales {
			sum = sum.Add(v.Tax)
		}
		if !sum.Equal(d("190")) {
			t.Fatalf("%s: Voranmeldung September %s", method, sum)
		}
	}
}

func TestAdjustmentsNeverChangeTheTaxUnderIstOrForSmallBusinesses(t *testing.T) {
	for _, in := range []financeInput{adjustmentInput("ist", model.PaymentWriteOff), func() financeInput {
		in := baseInput()
		in.SmallBusiness = true
		in.Issued = []issuedTax{invoice19("a", "RE-1", "2026-09-09")}
		in.Overview.Adjustments = []store.Payment{{ID: "adj1", InvoiceID: "a", Amount: "595.00", Date: "2026-10-15", Method: model.PaymentWriteOff}}
		in.Issued = append(in.Issued, adjustmentCorrections(in)...)
		return in
	}()} {
		if len(in.Issued) != 1 {
			t.Fatalf("a correction was made: %+v", in.Issued)
		}
	}
}

func TestAnIntraCommunityInvoiceIsLeftToTheUser(t *testing.T) {
	in := baseInput()
	in.Issued = []issuedTax{{ID: "k", Number: "RE-2", Partner: "Kunde FR", Currency: "EUR", TaxDate: "2026-09-09", BuyerCountry: "FR", Gross: d("1000"),
		Rates: []taxRate{{Category: "K", Percent: d("0"), Basis: d("1000"), Amount: d("0")}}}}
	in.Overview.Adjustments = []store.Payment{{ID: "adj1", InvoiceID: "k", Direction: "outgoing", Amount: "1000.00", Currency: "EUR", Date: "2026-10-15", Method: model.PaymentWriteOff}}
	in.Issued = append(in.Issued, adjustmentCorrections(in)...)
	if len(in.Issued) != 1 {
		t.Fatalf("a document-dated group was corrected: %+v", in.Issued)
	}
	if !hasIssue(buildFinanceReport(in), "adjustment_zm") {
		t.Fatal("no notice about the Zusammenfassende Meldung")
	}
}

func receivedSkontoInput(basis string) financeInput {
	in := baseInput()
	in.Settings.TaxBasis = basis
	valid := model.ValidationResult{State: "valid"}
	in.Received = []model.ReceivedInvoice{{ID: "bill", Status: "active", Inspection: model.ImportInspection{InvoiceNumber: "L-1", SellerName: "Lieferant", IssueDate: "2026-09-02", Currency: "EUR",
		Totals: model.Totals{Net: "1000.00", Tax: "190.00", Gross: "1190.00"}, Validation: valid}}}
	in.ReceivedTax = map[string]receivedTax{"bill": {Country: "DE", Rates: []taxRate{{Category: "S", Percent: d("19"), Basis: d("1000"), Amount: d("190")}}}}
	in.Overview.Adjustments = []store.Payment{{ID: "adj1", InvoiceID: "bill", Direction: "incoming", Amount: "23.80", Currency: "EUR", Date: "2026-10-12", Method: model.PaymentDiscount, Reason: "2 % Skonto"}}
	return in
}

func TestSkontoOnAReceivedInvoiceLowersTheInputTaxInItsOwnPeriod(t *testing.T) {
	for _, basis := range []string{"soll", "ist"} {
		in := receivedSkontoInput(basis)
		// October: the Skonto of 2 % takes 2 % of the 190 € input tax back.
		r := buildFinanceReport(in)
		if !d(r.InputTax.Amount).Equal(d("-3.80")) {
			t.Fatalf("%s: October input tax %s", basis, r.InputTax.Amount)
		}
		assertTraceable(t, r)
		_, purchases, _ := vatRecords(in)
		if len(purchases) != 1 || !purchases[0].Tax.Equal(d("-3.80")) || !purchases[0].Net.Equal(d("-20.00")) {
			t.Fatalf("%s: Voranmeldung October %+v", basis, purchases)
		}
		// September keeps the whole invoice.
		in.From, in.To = "2026-09-01", "2026-09-30"
		if r = buildFinanceReport(in); !d(r.InputTax.Amount).Equal(d("190")) {
			t.Fatalf("%s: September input tax %s", basis, r.InputTax.Amount)
		}
	}
}

func TestSkontoOnAReceivedInvoiceWithAFixedTaxIsLeftToTheUser(t *testing.T) {
	in := receivedSkontoInput("soll")
	in.InputTaxChoices = map[string]model.InputTaxChoice{"bill": {Mode: model.InputTaxAmount, Amount: "100.00"}}
	_, purchases, issues := vatRecords(in)
	if len(purchases) != 0 {
		t.Fatalf("a Skonto was corrected on a fixed amount: %+v", purchases)
	}
	found := false
	for _, i := range issues {
		found = found || i.Code == "received_skonto_review"
	}
	if !found || !hasIssue(buildFinanceReport(in), "received_skonto_review") {
		t.Fatal("no notice about the Skonto")
	}
}

func TestSkontoOnAKeptOutReceivedInvoiceChangesNothing(t *testing.T) {
	in := receivedSkontoInput("soll")
	in.InputTaxChoices = map[string]model.InputTaxChoice{"bill": {Mode: model.InputTaxNone}}
	if _, purchases, _ := vatRecords(in); len(purchases) != 0 {
		t.Fatalf("a correction for tax that was never counted: %+v", purchases)
	}
	if r := buildFinanceReport(in); r.InputTax.Amount != "0.00" {
		t.Fatalf("input tax %s", r.InputTax.Amount)
	}
}

func TestSkontoOnAnAdvanceIsLeftToTheUser(t *testing.T) {
	in := baseInput()
	in.Received = []model.ReceivedInvoice{advance("a", 386, advanceTotals)}
	in.Overview.Adjustments = []store.Payment{{ID: "adj1", InvoiceID: "a", Direction: "incoming", Amount: "10.00", Currency: "EUR", Date: "2026-10-12", Method: model.PaymentDiscount, Reason: "Skonto"}}
	if _, purchases, _ := vatRecords(in); len(purchases) != 0 {
		t.Fatalf("an advance was corrected: %+v", purchases)
	}
	if _, listed := returnIssue(in, "received_skonto_review"); !listed {
		t.Fatal("no notice about the Skonto")
	}
}
