package service

import (
	"testing"

	"github.com/shopspring/decimal"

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

// Under the Differenzbesteuerung a Skonto or write-off lowers the sale price
// of the vehicle and so its margin by the full amount, at most to zero
// (§ 25a Abs. 3, § 17 Abs. 1 UStG); it is not spread over the margin in
// proportion to the price. Several entries on one invoice continue from
// where the earlier ones left the margin.
func TestAdjustmentLowersTheMarginByItsFullAmount(t *testing.T) {
	s := newTestService(t)
	t.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", t.TempDir())
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "soll", VATPeriod: "monthly"}); err != nil {
		t.Fatal(err)
	}
	sell := func(number, price, purchase string) string {
		t.Helper()
		dr := testDraft()
		dr.Number, dr.TaxTreatment = number, "margin-goods"
		dr.Lines = []model.InvoiceLine{{ID: "car", Name: "Gebrauchtwagen", Quantity: "1", Unit: "C62", UnitPrice: price, PurchasePrice: purchase, TaxCategory: "E"}}
		issued, err := s.IssueInvoice(dr)
		if err != nil {
			t.Fatalf("%v: %+v", err, issued.Validation)
		}
		return issued.Draft.ID
	}
	adjust := func(kind, id, amount string) string {
		t.Helper()
		p, err := s.RecordAdjustment("outgoing", kind, id, amount, "2026-10-02", "Test")
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	skonto := adjust(model.PaymentDiscount, sell("RE-25A-1", "12000", "8000"), "240.00")
	second := sell("RE-25A-2", "9500", "7000")
	if _, err := s.RecordPayment(store.Payment{InvoiceID: second, Direction: "outgoing", Amount: "4000.00", Currency: "EUR", Date: "2026-09-20", Source: "manual", Reason: "Anzahlung"}); err != nil {
		t.Fatal(err)
	}
	writeOff := adjust(model.PaymentWriteOff, second, "")
	third := sell("RE-25A-3", "8100", "8000")
	small := adjust(model.PaymentDiscount, third, "50.00")
	rest := adjust(model.PaymentDiscount, third, "112.00")

	in, err := s.loadFinanceInput("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range in.Issued {
		for _, r := range v.Rates {
			if r.MarginKnown && r.MarginBase.IsNegative() {
				got[v.ID] = r.MarginBase.StringFixed(2) + "/" + r.MarginTax.StringFixed(2)
			}
		}
	}
	for id, want := range map[string]string{
		skonto:   "-201.68/-38.32",   // 240 of a margin of 4,000
		writeOff: "-2100.84/-399.16", // 4,000 received for a car bought for 7,000: no margin left
		small:    "-42.01/-7.99",     // 50 of a margin of 100 (84.03 + 15.97 to 42.02 + 7.98)
		rest:     "-42.02/-7.98",     // the rest of it, not 112: the margin stops at zero
	} {
		if got[id] != want {
			t.Errorf("%s: margin correction %q, want %s", id, got[id], want)
		}
	}
}

// Under Ist the margin is taxed in parts as the money comes in; a Skonto or a
// write-off then brings the margin taxed over all periods to the margin of
// what was received, not to the share of the price.
func TestAdjustmentSettlesTheMarginUnderIst(t *testing.T) {
	s := newTestService(t)
	t.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", t.TempDir())
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "ist", VATPeriod: "monthly"}); err != nil {
		t.Fatal(err)
	}
	sell := func(number, price, purchase string) string {
		t.Helper()
		dr := testDraft()
		dr.Number, dr.TaxTreatment = number, "margin-goods"
		dr.Lines = []model.InvoiceLine{{ID: "car", Name: "Gebrauchtwagen", Quantity: "1", Unit: "C62", UnitPrice: price, PurchasePrice: purchase, TaxCategory: "E"}}
		issued, err := s.IssueInvoice(dr)
		if err != nil {
			t.Fatalf("%v: %+v", err, issued.Validation)
		}
		return issued.Draft.ID
	}
	pay := func(id, amount, day string) {
		t.Helper()
		if _, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: day, Source: "manual", Reason: "Zahlung"}); err != nil {
			t.Fatal(err)
		}
	}
	adjust := func(kind, id, amount, day string) {
		t.Helper()
		if _, err := s.RecordAdjustment("outgoing", kind, id, amount, day, "Test"); err != nil {
			t.Fatal(err)
		}
	}
	yearOf := func() (base, tax decimal.Decimal) {
		t.Helper()
		view, err := s.VATYear(2026)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range view.Return.Fields {
			if f.Kz == "81" {
				for _, e := range f.Entries {
					base = base.Add(d(e.Amount))
				}
			}
		}
		report, err := s.FinanceReport("2026-01-01", "2026-12-31")
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range report.OutputTaxRates {
			if r.Category == "S" && r.Percent == "19" {
				tax = d(r.Tax)
			}
		}
		return base, tax
	}

	// 12,000 for a car bought for 8,000, 11,760 paid in October, 240
	// Skonto: margin 3,760.
	first := sell("RE-25A-1", "12000", "8000")
	pay(first, "11760.00", "2026-10-01")
	adjust(model.PaymentDiscount, first, "240.00", "2026-10-02")
	if base, tax := yearOf(); base.StringFixed(2) != "3159.66" || tax.StringFixed(2) != "600.34" {
		t.Fatalf("Skonto: margin %s, tax %s; want 3159.66, 600.34", base.StringFixed(2), tax.StringFixed(2))
	}

	// 9,500 for a car bought for 7,000, 4,000 paid, the rest written off:
	// no margin left from that car.
	second := sell("RE-25A-2", "9500", "7000")
	pay(second, "4000.00", "2026-09-20")
	adjust(model.PaymentWriteOff, second, "", "2026-11-05")
	if base, tax := yearOf(); base.StringFixed(2) != "3159.66" || tax.StringFixed(2) != "600.34" {
		t.Fatalf("write-off: margin %s, tax %s; want 3159.66, 600.34", base.StringFixed(2), tax.StringFixed(2))
	}
}

// MarginsAt takes the margin at a lowered price, item by item and at most
// down to zero.
func TestMarginsAtALoweredPrice(t *testing.T) {
	dr := testDraft()
	dr.TaxTreatment = "margin-goods"
	dr.Lines = []model.InvoiceLine{{ID: "car", Quantity: "1", UnitPrice: "12000", PurchasePrice: "8000"}}
	for basis, want := range map[string]string{"11760": "3159.66/600.34", "7900": "0.00/0.00"} {
		lines, group, ok := MarginsAt(dr, "", d(basis))
		if !ok || len(lines) != 1 || group.Base.StringFixed(2)+"/"+group.Tax.StringFixed(2) != want || !lines[0].Base.Equal(group.Base) {
			t.Errorf("%s: %v %+v %+v, want %s", basis, ok, group, lines, want)
		}
	}
}
