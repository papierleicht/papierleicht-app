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
