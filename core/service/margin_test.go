package service

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func marginDraft(lines ...model.InvoiceLine) model.InvoiceDraft {
	return model.InvoiceDraft{TaxTreatment: "margin-goods", Lines: lines}
}

func marginLine(id, qty, price, purchase string) model.InvoiceLine {
	return model.InvoiceLine{ID: id, Quantity: qty, UnitPrice: price, PurchasePrice: purchase, TaxCategory: "E"}
}

func TestDraftMarginPerItem(t *testing.T) {
	cases := []struct {
		name      string
		draft     model.InvoiceDraft
		code      string
		basis     string
		base, tax string
		ok        bool
	}{
		// 1.190 sale, 0 purchase: the whole price is margin, 190 of it tax.
		{"whole price", marginDraft(marginLine("a", "1", "1190", "0")), "VATEX-EU-F", "1190", "1000.00", "190.00", true},
		// Einzeldifferenz: the loss on b does not reduce the margin on a.
		{"loss counts as zero", marginDraft(marginLine("a", "1", "1500", "1000"), marginLine("b", "1", "200", "300")), "", "1700", "420.17", "79.83", true},
		{"quantity and comma", marginDraft(marginLine("a", "2", "119,00", "59,50")), "", "238", "100.00", "19.00", true},
		// A document allowance of 10 % lowers the sale price of every item.
		{"allowance", marginDraft(marginLine("a", "1", "1000", "500")), "", "900", "336.13", "63.87", true},
		{"missing price", marginDraft(marginLine("a", "1", "1190", ""), marginLine("b", "1", "100", "50")), "", "1290", "0", "0", false},
		{"other group", marginDraft(marginLine("a", "1", "1190", "100")), "VATEX-EU-I", "1190", "0", "0", false},
		{"returned item", model.InvoiceDraft{TaxTreatment: "margin-goods", Lines: []model.InvoiceLine{marginLine("a", "-1", "1190", "990")}}, "", "-1190", "-168.07", "-31.93", true},
	}
	for _, c := range cases {
		base, tax, ok := draftMargin(c.draft, c.code, decimal.RequireFromString(c.basis))
		if ok != c.ok || (ok && (base.StringFixed(2) != c.base || tax.StringFixed(2) != c.tax)) {
			t.Errorf("%s: base %s tax %s ok %v, want %s %s %v", c.name, base.StringFixed(2), tax.StringFixed(2), ok, c.base, c.tax, c.ok)
		}
	}
}

func TestDraftMarginInMixedInvoice(t *testing.T) {
	d := model.InvoiceDraft{TaxTreatment: "mixed", Lines: []model.InvoiceLine{
		{ID: "used", TaxTreatment: "margin-goods", Quantity: "1", UnitPrice: "595", PurchasePrice: "357"},
		{ID: "service", TaxTreatment: "standard", Quantity: "1", UnitPrice: "100"},
	}}
	base, tax, ok := draftMargin(d, "VATEX-EU-F", decimal.RequireFromString("595"))
	if !ok || base.StringFixed(2) != "200.00" || tax.StringFixed(2) != "38.00" {
		t.Fatalf("base %s tax %s ok %v", base, tax, ok)
	}
}

func TestKnownMarginEntersVATFigures(t *testing.T) {
	in := baseInput()
	used := issuedTax{ID: "m", Number: "RE-7", Partner: "Kunde", Currency: "EUR", TaxDate: "2026-10-05", Gross: d("1190"), Rates: []taxRate{{Category: "E", Percent: d("0"), Basis: d("1190"), Amount: d("0"), ReasonCode: "VATEX-EU-F",
		MarginKnown: true, MarginBase: d("400"), MarginTax: d("76")}}}
	in.Issued = []issuedTax{used}
	r := buildFinanceReport(in)
	if hasIssue(r, "margin_scheme") || r.VATPayable.Incomplete {
		t.Fatalf("known margin still flagged: %+v", r.Issues)
	}
	if r.OutputTax.Amount != "76.00" {
		t.Fatalf("output tax %s", r.OutputTax.Amount)
	}
	lines := map[string]string{}
	for _, l := range r.OutputTaxRates {
		lines[l.Category+"|"+l.Percent] = l.Net + "/" + l.Tax
	}
	if lines["S|19"] != "400.00/76.00" || lines["E|0"] != "714.00/0.00" {
		t.Fatalf("rate lines %v", lines)
	}
}

func TestSetPurchasePricesRejectsBadPrice(t *testing.T) {
	s := &InvoiceService{sharedState: &sharedState{}}
	if err := s.SetPurchasePrices("x", map[string]model.PurchaseAssignment{"a": {Price: "zwölf"}}); err == nil || !strings.Contains(err.Error(), "zwölf") {
		t.Fatalf("err %v", err)
	}
	if err := s.SetPurchasePrices("x", map[string]model.PurchaseAssignment{"a": {Price: "-5"}}); err == nil {
		t.Fatal("negative price accepted")
	}
	if err := s.SetPurchasePrices("x", map[string]model.PurchaseAssignment{"a": {Price: "5", Source: &model.Link{Kind: "invoice", ID: "1"}}}); err == nil {
		t.Fatal("unknown document kind accepted")
	}
}

func TestPurchaseDocumentsShowUse(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	e, err := s.store.SaveExpense(store.Expense{Date: "2026-10-01", Supplier: "Max Privat", Category: "sonstige", Gross: "4000.00", TaxRate: "none", PaidWith: "bank"}, func(string) bool { return true }, "asset")
	if err != nil {
		t.Fatal(err)
	}
	d := model.NewDraft()
	d.TaxTreatment = "margin-goods"
	d.Lines = []model.InvoiceLine{{ID: "car", Name: "Golf", Quantity: "1", UnitPrice: "5000", PurchasePrice: "4000.00", PurchaseSource: &model.Link{Kind: model.LinkExpense, ID: e.ID}}}
	if _, err = s.store.SaveInvoice(d, "5000"); err != nil {
		t.Fatal(err)
	}
	docs, err := s.PurchaseDocuments()
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].Link.Key() != "expense:"+e.ID || docs[0].Gross != "4000.00" || !strings.Contains(docs[0].Link.Label, "Max Privat") {
		t.Fatalf("docs %+v", docs)
	}
	if len(docs[0].UsedBy) != 1 || docs[0].UsedBy[0] != "Entwurf" {
		t.Fatalf("used by %v", docs[0].UsedBy)
	}
}

// The exported margins are the ones an issued invoice enters the finances
// and the DATEV export with, rounding included.
func TestExportedMarginsMatchTheIssuedInvoice(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	mixed := testDraft()
	mixed.Number = "TEST-2026-101"
	mixed.TaxTreatment = "mixed"
	mixed.Lines = append(mixed.Lines,
		model.InvoiceLine{ID: "2", Name: "Gebrauchtware", Quantity: "3", Unit: "C62", UnitPrice: "33,33", PurchasePrice: "20,01", TaxTreatment: "margin-goods"},
		model.InvoiceLine{ID: "3", Name: "Gebrauchtware", Quantity: "1", Unit: "C62", UnitPrice: "70", PurchasePrice: "80", TaxTreatment: "margin-goods"},
		model.InvoiceLine{ID: "4", Name: "Gebrauchtware", Quantity: "2", Unit: "C62", UnitPrice: "70.07", PurchasePrice: "12.5", TaxTreatment: "margin-goods"})
	mixed.Adjustments = []model.InvoiceAdjustment{{ID: "a", Amount: "10", Reason: "Nachlass", TaxCategory: "E", TaxRate: "0"}}
	art := testDraft()
	art.Number = "TEST-2026-102"
	art.TaxTreatment = "margin-art"
	art.Lines = []model.InvoiceLine{{ID: "1", Name: "Bild", Quantity: "1", Unit: "C62", UnitPrice: "333.33", PurchasePrice: "111,11"}, {ID: "2", Name: "Rahmen", Quantity: "1", Unit: "C62", UnitPrice: "17", PurchasePrice: "18"}}
	for _, d := range []model.InvoiceDraft{mixed, art} {
		lines, groups, err := DraftMargins(d, testCompany())
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 3 && len(lines) != 2 || len(groups) != 1 {
			t.Fatalf("%s: lines %+v groups %+v", d.Number, lines, groups)
		}
		issued, err := s.IssueInvoice(d)
		if err != nil {
			t.Fatal(err)
		}
		docs, err := s.store.IssuedDocuments()
		if err != nil {
			t.Fatal(err)
		}
		var doc store.IssuedDocument
		for _, v := range docs {
			if v.Draft.ID == issued.Draft.ID {
				doc = v
			}
		}
		finance, datev := issuedFromDocument(doc), issuedDatevDoc(doc)
		compared := 0
		for _, r := range finance.Rates {
			if !r.MarginKnown {
				continue
			}
			g, ok := groups[r.ReasonCode]
			if !ok || !g.Base.Equal(r.MarginBase) || !g.Tax.Equal(r.MarginTax) || !g.Margin.Equal(r.MarginBase.Add(r.MarginTax)) {
				t.Errorf("%s %s: exported %+v, finances %s %s", d.Number, r.ReasonCode, g, r.MarginBase, r.MarginTax)
			}
			compared++
		}
		for _, tax := range datev.Taxes {
			if g := groups[tax.ReasonCode]; tax.MarginKnown && (!g.Base.Equal(tax.MarginBase) || !g.Tax.Equal(tax.MarginTax)) {
				t.Errorf("%s %s: exported %+v, DATEV %s %s", d.Number, tax.ReasonCode, g, tax.MarginBase, tax.MarginTax)
			}
		}
		if compared != 1 {
			t.Fatalf("%s: compared %d groups: %+v", d.Number, compared, finance.Rates)
		}
	}
	// One item: the sale margin is the invoice's margin.
	for _, c := range []struct{ sale, purchase string }{{"1190", "0"}, {"1500", "1000"}, {"200", "300"}, {"-1190", "-990"}, {"99.99", "33.33"}} {
		sale, purchase := decimal.RequireFromString(c.sale), decimal.RequireFromString(c.purchase)
		qty := "1"
		if sale.IsNegative() {
			qty, sale, purchase = "-1", sale.Neg(), purchase.Neg()
		}
		draft := marginDraft(marginLine("a", qty, sale.String(), purchase.String()))
		base, tax, ok := draftMargin(draft, "", decimal.RequireFromString(c.sale))
		got := SaleMargin(decimal.RequireFromString(c.sale), decimal.RequireFromString(c.purchase))
		if !ok || !got.Base.Equal(base) || !got.Tax.Equal(tax) {
			t.Errorf("%v: sale margin %+v, invoice %s %s", c, got, base, tax)
		}
	}
}

// A credit note that only lowers the price of a position under the
// Differenzbesteuerung still carries the purchase price the correction
// copied: it then takes back no margin, and the advice says how to change
// that. A credit note for goods that come back, for fewer pieces or with the
// purchase price 0 gets none, and neither does one outside the scheme.
func TestAdviceForAPriceReductionUnderTheMarginScheme(t *testing.T) {
	s := newTestService(t)
	t.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", t.TempDir())
	issue := func(treatment string, lines ...model.InvoiceLine) model.InvoiceDraft {
		t.Helper()
		d := testDraft()
		d.Number, d.TaxTreatment, d.Lines = "", treatment, lines
		issued, err := s.IssueInvoice(d)
		if err != nil {
			t.Fatalf("%v: %+v", err, issued.Validation)
		}
		return issued.Draft
	}
	correction := func(id string) model.InvoiceDraft {
		t.Helper()
		c, err := s.CreateCorrectionDraft(id)
		if err != nil {
			t.Fatal(err)
		}
		return c.Draft
	}
	advice := func(c model.InvoiceDraft) []model.ValidationIssue {
		t.Helper()
		v, err := s.SaveInvoice(c)
		if err != nil || v.Validation.State != "valid" {
			t.Fatalf("%v: %+v", err, v.Validation)
		}
		var out []model.ValidationIssue
		for _, issue := range v.Validation.Issues {
			if issue.RuleID == "APP-MARGIN-REDUCTION" {
				out = append(out, issue)
			}
		}
		return out
	}
	margin := func(c model.InvoiceDraft) string {
		t.Helper()
		_, groups, err := DraftMargins(c, testCompany())
		if err != nil {
			t.Fatal(err)
		}
		return groups["VATEX-EU-F"].Margin.StringFixed(2)
	}
	sold := issue("margin-goods",
		model.InvoiceLine{ID: "car", Name: "Gebrauchtwagen", Quantity: "1", Unit: "C62", UnitPrice: "12000", PurchasePrice: "8000", TaxCategory: "E"},
		model.InvoiceLine{ID: "tyres", Name: "Winterreifen gebraucht", Quantity: "4", Unit: "C62", UnitPrice: "100", PurchasePrice: "60", TaxCategory: "E"})

	// The vehicle and the tyres come back: the credit note takes their margin back.
	back := correction(sold.ID)
	if got := advice(back); len(got) != 0 || margin(back) != "4160.00" {
		t.Fatalf("return: %+v, margin %s", got, margin(back))
	}
	// Two of the four tyres come back at their price: still no reduction.
	fewer := back
	fewer.Lines = []model.InvoiceLine{back.Lines[1]}
	fewer.Lines[0].Quantity = "2"
	if got := advice(fewer); len(got) != 0 || margin(fewer) != "80.00" {
		t.Fatalf("fewer pieces: %+v, margin %s", got, margin(fewer))
	}
	// 1,000 euro off the vehicle: with the copied purchase price the credit
	// note takes no margin back, and the advice names the position.
	reduced := back
	reduced.Lines = []model.InvoiceLine{back.Lines[0]}
	reduced.Lines[0].UnitPrice = "1000"
	got := advice(reduced)
	want := "Position 1 („Gebrauchtwagen“): Der Preis ist niedriger als in der Rechnung, und in der Position steht noch ein Einkaufspreis. So nimmt die Gutschrift keine oder zu wenig Marge zurück. Mindert sie nur den Preis, trage als Einkaufspreis 0 ein. Dann sinkt die Marge um den Betrag der Gutschrift."
	if len(got) != 1 || got[0].Message != want || got[0].Field != "lines.0.purchasePrice" || got[0].Stage != "advice" || got[0].Severity != "information" || margin(reduced) != "0.00" {
		t.Fatalf("reduction: %+v, margin %s", got, margin(reduced))
	}
	// More than the purchase price off: some margin, but too little.
	reduced.Lines[0].UnitPrice = "9000,00"
	if got := advice(reduced); len(got) != 1 || margin(reduced) != "1000.00" {
		t.Fatalf("large reduction: %+v, margin %s", got, margin(reduced))
	}
	// With the purchase price 0 the margin goes down by the amount.
	reduced.Lines[0].UnitPrice, reduced.Lines[0].PurchasePrice = "1000", "0"
	if got := advice(reduced); len(got) != 0 || margin(reduced) != "1000.00" {
		t.Fatalf("purchase price 0: %+v, margin %s", got, margin(reduced))
	}
	// Outside the scheme a lower price is no matter of a purchase price.
	plain := issue("standard", model.InvoiceLine{ID: "1", Name: "Beratung", Quantity: "2", Unit: "HUR", UnitPrice: "100.00", TaxRate: "19", TaxCategory: "S"})
	lower := correction(plain.ID)
	lower.Lines[0].UnitPrice = "50"
	if got := advice(lower); len(got) != 0 {
		t.Fatalf("standard: %+v", got)
	}
}
