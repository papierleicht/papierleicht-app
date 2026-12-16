package service

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// acceptedQuote is a quote over 1,000.00 at 19 % and 333.33 at 7 %, accepted.
func acceptedQuote(t *testing.T, s *InvoiceService) model.QuoteView {
	t.Helper()
	q := testQuote()
	q.Document.Adjustments = nil
	q.Document.Lines = []model.InvoiceLine{
		{ID: "1", Name: "Umbau", Quantity: "10", Unit: "HUR", UnitPrice: "100.00", TaxRate: "19", TaxCategory: "S"},
		{ID: "2", Name: "Fachbuch", Quantity: "1", Unit: "C62", UnitPrice: "333.33", TaxRate: "7", TaxCategory: "S"},
	}
	saved, err := s.SaveQuote(q)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := s.MarkQuoteSent(saved.Quote)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := s.SetQuoteStatus(sent.Quote.ID, "accepted")
	if err != nil {
		t.Fatal(err)
	}
	// 1,000.00 + 190.00 + 333.33 + 23.33
	if accepted.Totals.Gross != "1546.66" {
		t.Fatalf("quote gross %s", accepted.Totals.Gross)
	}
	return accepted
}

func quoteAmount(t *testing.T, v string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(v)
	if err != nil {
		t.Fatalf("amount %q: %v", v, err)
	}
	return d
}

// planAddsUp checks that the groups add up to the totals of the plan.
func planAddsUp(t *testing.T, plan QuoteAdvancePlan) {
	t.Helper()
	net, tax, gross := decimal.Zero, decimal.Zero, decimal.Zero
	for _, g := range plan.Groups {
		if !quoteAmount(t, g.Net).Add(quoteAmount(t, g.Tax)).Equal(quoteAmount(t, g.Gross)) {
			t.Errorf("group %+v does not add up", g)
		}
		net, tax, gross = net.Add(quoteAmount(t, g.Net)), tax.Add(quoteAmount(t, g.Tax)), gross.Add(quoteAmount(t, g.Gross))
	}
	if !net.Equal(quoteAmount(t, plan.Net)) || !tax.Equal(quoteAmount(t, plan.Tax)) || !gross.Equal(quoteAmount(t, plan.Gross)) {
		t.Errorf("groups %s/%s/%s, plan %s/%s/%s", net, tax, gross, plan.Net, plan.Tax, plan.Gross)
	}
}

func TestQuoteAdvanceTakesItsShareOfEachTaxRate(t *testing.T) {
	s := newTestService(t)
	quote := acceptedQuote(t, s)
	id := quote.Quote.ID

	plan, err := s.PlanQuoteAdvance(id, QuoteAdvanceRequest{Mode: "percent", Value: "30"})
	if err != nil {
		t.Fatal(err)
	}
	planAddsUp(t, plan)
	// 30 % of 333.33 is 99.999, rounded to the cent; the tax follows per rate.
	if len(plan.Groups) != 2 || plan.Groups[0].Rate != "19" || plan.Groups[0].Net != "300.00" || plan.Groups[0].Tax != "57.00" ||
		plan.Groups[1].Rate != "7" || plan.Groups[1].Net != "100.00" || plan.Groups[1].Tax != "7.00" || plan.Gross != "464.00" {
		t.Fatalf("plan: %+v", plan)
	}
	if plan.QuoteNet != "1333.33" || plan.QuoteGross != "1546.66" || plan.Earlier != "0.00" {
		t.Errorf("quote amounts: %+v", plan)
	}
	if plan.Description != "Anzahlung 30 % gemäß Angebot AN-2026-0001 vom 09.09.2026" {
		t.Errorf("description %q", plan.Description)
	}

	view, err := s.CreateQuoteAdvance(id, QuoteAdvanceRequest{Mode: "percent", Value: "30"})
	if err != nil {
		t.Fatal(err)
	}
	d := view.Draft
	if !d.AdvancePayment || d.QuoteID != id || d.QuoteNumber != "AN-2026-0001" || d.Status != "draft" || len(d.Lines) != 2 || d.Notes != "" {
		t.Fatalf("advance draft: %+v", d)
	}
	if d.Lines[0].Name != plan.Description || d.Lines[0].UnitPrice != "300.00" || d.Lines[1].TaxRate != "7" || d.Lines[1].Description != "Leistungen mit 7 % Umsatzsteuer" {
		t.Errorf("lines: %+v", d.Lines)
	}
	// The draft states exactly what the plan showed.
	if view.Totals.Gross != plan.Gross || view.Totals.Net != plan.Net || view.Totals.Tax != plan.Tax {
		t.Errorf("draft totals %+v, plan %+v", view.Totals, plan)
	}

	opened, err := s.OpenQuote(id)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Quote.Status != model.QuotePartial || len(opened.Advances) != 1 || opened.Advances[0].Status != "draft" || opened.Advances[0].Gross != "464.00" || opened.Remaining != "1082.66" {
		t.Fatalf("partly billed quote: %+v %+v %s", opened.Quote.Status, opened.Advances, opened.Remaining)
	}
	invoices, err := s.ListInvoices()
	if err != nil || len(invoices) != 1 || invoices[0].QuoteNumber != "AN-2026-0001" {
		t.Errorf("invoice list: %+v %v", invoices, err)
	}
	list, err := s.ListQuotes()
	if err != nil || len(list) != 1 || list[0].Status != model.QuotePartial || len(list[0].Advances) != 1 || list[0].Remaining != "1082.66" {
		t.Fatalf("list: %+v %v", list, err)
	}

	// A second advance may not ask for more than is left.
	if _, err = s.PlanQuoteAdvance(id, QuoteAdvanceRequest{Mode: "percent", Value: "80"}); err == nil || !strings.Contains(err.Error(), "1.082,66 €") {
		t.Errorf("too much: %v", err)
	}
	again, err := s.PlanQuoteAdvance(id, QuoteAdvanceRequest{Mode: "percent", Value: "40"})
	if err != nil || again.Earlier != "464.00" {
		t.Errorf("second advance: %+v %v", again, err)
	}
}

func TestQuoteAdvanceOfAFixedAmountMeetsItToTheCent(t *testing.T) {
	s := newTestService(t)
	id := acceptedQuote(t, s).Quote.ID
	for _, amount := range []string{"500.00", "487.31", "1000.00", "0.05", "1546.66", "123.45"} {
		plan, err := s.PlanQuoteAdvance(id, QuoteAdvanceRequest{Mode: "amount", Value: amount})
		if err != nil {
			t.Fatalf("%s: %v", amount, err)
		}
		planAddsUp(t, plan)
		if diff := quoteAmount(t, plan.Gross).Sub(quoteAmount(t, amount)).Abs(); diff.GreaterThan(decimal.New(1, -2)) {
			t.Errorf("%s: plan gross %s", amount, plan.Gross)
		}
		if plan.Description != "Anzahlung gemäß Angebot AN-2026-0001 vom 09.09.2026" {
			t.Errorf("description %q", plan.Description)
		}
	}
	// Both rates take part in the quote's proportion.
	plan, err := s.PlanQuoteAdvance(id, QuoteAdvanceRequest{Mode: "amount", Value: "500"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Gross != "500.00" || plan.Groups[0].Net == "0.00" || plan.Groups[1].Net == "0.00" {
		t.Errorf("500: %+v", plan)
	}
	view, err := s.CreateQuoteAdvance(id, QuoteAdvanceRequest{Mode: "amount", Value: "500"})
	if err != nil || view.Totals.Gross != plan.Gross {
		t.Fatalf("draft %+v %v", view.Totals, err)
	}
}

func TestQuoteAdvanceRefusesWhatDoesNotFit(t *testing.T) {
	s := newTestService(t)
	q, err := s.SaveQuote(testQuote())
	if err != nil {
		t.Fatal(err)
	}
	sent, err := s.MarkQuoteSent(q.Quote)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateQuoteAdvance(sent.Quote.ID, QuoteAdvanceRequest{Mode: "percent", Value: "30"}); err == nil || !strings.Contains(err.Error(), "angenommen") {
		t.Errorf("advance on a sent quote: %v", err)
	}
	if _, err = s.SetQuoteStatus(sent.Quote.ID, "accepted"); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		request QuoteAdvanceRequest
		want    string
	}{
		"no percent":   {QuoteAdvanceRequest{Mode: "percent", Value: ""}, "Prozent"},
		"over 100":     {QuoteAdvanceRequest{Mode: "percent", Value: "120"}, "100 %"},
		"no amount":    {QuoteAdvanceRequest{Mode: "amount", Value: "0"}, "Betrag"},
		"above quote":  {QuoteAdvanceRequest{Mode: "amount", Value: "1000"}, "höher"},
		"unknown mode": {QuoteAdvanceRequest{Mode: "", Value: "30"}, "Wähle"},
	} {
		if _, err := s.PlanQuoteAdvance(sent.Quote.ID, c.request); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestQuoteStatusFollowsItsBilling(t *testing.T) {
	s := newTestService(t)
	id := acceptedQuote(t, s).Quote.ID
	advance, err := s.CreateQuoteAdvance(id, QuoteAdvanceRequest{Mode: "percent", Value: "30"})
	if err != nil {
		t.Fatal(err)
	}
	// With an advance the quote can neither go back to open nor be billed whole.
	if _, err = s.SetQuoteStatus(id, "sent"); err == nil || !strings.Contains(err.Error(), "Anzahlungsrechnung") {
		t.Errorf("reopened with an advance: %v", err)
	}
	if _, err = s.ConvertQuoteToInvoice(id); err == nil || !strings.Contains(err.Error(), "Restrechnung") {
		t.Errorf("whole invoice despite the advance: %v", err)
	}
	// The remainder waits until the advance is issued.
	if _, err = s.QuoteRemainder(id); err == nil || !strings.Contains(err.Error(), "Entwurf") {
		t.Errorf("remainder over a draft advance: %v", err)
	}
	// Deleting the draft gives the quote back as accepted.
	if err = s.DeleteDraft(advance.Draft.ID); err != nil {
		t.Fatal(err)
	}
	if opened, err := s.OpenQuote(id); err != nil || opened.Quote.Status != "accepted" || len(opened.Advances) != 0 || opened.Remaining != "" {
		t.Fatalf("after deleting the advance: %+v %v", opened.Quote.Status, err)
	}
	if _, err = s.SetQuoteStatus(id, "sent"); err != nil {
		t.Errorf("reopen without advances: %v", err)
	}
}

func TestQuoteRemainderStartsFromTheQuote(t *testing.T) {
	s := newTestService(t)
	id := acceptedQuote(t, s).Quote.ID
	created, err := s.CreateQuoteAdvance(id, QuoteAdvanceRequest{Mode: "percent", Value: "30"})
	if err != nil {
		t.Fatal(err)
	}
	d := created.Draft
	d.DeliveryDate = "2026-10-30"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%v %+v", err, issued.Validation)
	}
	paidOn(t, s, issued.Draft.ID, "2026-09-20", "464.00")
	opened, err := s.OpenQuote(id)
	if err != nil || opened.Quote.Status != model.QuotePartial || opened.Advances[0].Status != "paid" || opened.Advances[0].Number == "" {
		t.Fatalf("paid advance: %+v %v", opened.Advances, err)
	}

	remainder, err := s.QuoteRemainder(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(remainder.Advances) != 1 || remainder.Advances[0].ID != issued.Draft.ID || remainder.Advances[0].Received != "464.00" {
		t.Fatalf("advances: %+v", remainder.Advances)
	}
	if len(remainder.Totals) != 2 || remainder.Totals[0] != (RemainderTotal{Category: "S", Rate: "19", Net: "1000.00"}) || remainder.Totals[1] != (RemainderTotal{Category: "S", Rate: "7", Net: "333.33"}) {
		t.Fatalf("totals: %+v", remainder.Totals)
	}

	// The work grew at 19 %: the user raises the total there.
	totals := remainder.Totals
	totals[0].Net = "1100.00"
	view, err := s.QuoteRemainderDraft(id, totals)
	if err != nil {
		t.Fatal(err)
	}
	r := view.Draft
	if r.QuoteID != id || r.AdvancePayment || r.FinalBilling == nil || r.FinalBilling.Mode != model.FinalModeRemainder || len(r.FinalBilling.Advances) != 1 ||
		!strings.Contains(r.Notes, "Angebot AN-2026-0001") {
		t.Fatalf("remainder: %+v", r)
	}
	if len(r.Lines) != 2 || r.Lines[0].UnitPrice != "800.00" || r.Lines[1].UnitPrice != "233.33" || r.Lines[1].TaxRate != "7" {
		t.Fatalf("remainder lines: %+v", r.Lines)
	}
	converted, err := s.OpenQuote(id)
	if err != nil || converted.Quote.Status != "converted" || converted.Quote.InvoiceID != r.ID || converted.Remaining != "" {
		t.Fatalf("quote after the remainder: %+v %v", converted.Quote, err)
	}
	if _, err = s.QuoteRemainderDraft(id, totals); err == nil {
		t.Error("a second remainder")
	}
	r.DeliveryDate = "2026-10-30"
	if _, err = s.IssueInvoice(r); err != nil {
		t.Fatal(err)
	}
	if final, _ := s.OpenQuote(id); final.Quote.Status != "converted" || final.InvoiceNumber == "" {
		t.Errorf("issued remainder: %+v %q", final.Quote.Status, final.InvoiceNumber)
	}
}

func TestRestAbrechnenOnAnAdvanceOfAQuoteBillsTheQuote(t *testing.T) {
	s := newTestService(t)
	id := acceptedQuote(t, s).Quote.ID
	created, err := s.CreateQuoteAdvance(id, QuoteAdvanceRequest{Mode: "amount", Value: "500"})
	if err != nil {
		t.Fatal(err)
	}
	d := created.Draft
	d.DeliveryDate = "2026-10-30"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.RemainderDraft([]string{issued.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "1000"}, {Category: "S", Rate: "7", Net: "333.33"}})
	if err != nil {
		t.Fatal(err)
	}
	if view.Draft.QuoteID != id {
		t.Errorf("remainder not linked: %+v", view.Draft)
	}
	if q, _ := s.OpenQuote(id); q.Quote.Status != "converted" || q.Quote.InvoiceID != view.Draft.ID {
		t.Errorf("quote: %+v", q.Quote)
	}
}

// Quotes saved before advances existed name their one invoice in InvoiceID only.
func TestOldConvertedQuoteStillOpens(t *testing.T) {
	s := newTestService(t)
	invoice, err := s.SaveInvoice(testDraft())
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"id":"quo-old","number":"AN-2025-0007","status":"converted","validUntil":"2025-05-01","invoiceId":"` + invoice.Draft.ID + `",` +
		`"document":{"id":"","number":"AN-2025-0007","kind":"invoice","status":"draft","issueDate":"2025-04-01","currency":"EUR","profile":"facturx-en16931","syntax":"cii","taxTreatment":"standard",` +
		`"customer":{"name":"Beispielkunde AG","address":{"street":"Rue Exemple 2","postcode":"75001","city":"Paris","country":"FR"}},` +
		`"lines":[{"id":"1","name":"Beratung","quantity":"2","unit":"HUR","unitPrice":"100.00","taxRate":"19","taxCategory":"S"}]},"createdAt":"2025-04-01T09:00:00Z","updatedAt":"2025-04-02T09:00:00Z"}`
	if _, err = s.store.DB().Exec(`INSERT INTO quotes(id,number,customer_name,status,issue_date,valid_until,gross,invoice_id,data,created_at,updated_at) VALUES('quo-old','AN-2025-0007','Beispielkunde AG','converted','2025-04-01','2025-05-01','238.00',?,?,'2025-04-01T09:00:00Z','2025-04-02T09:00:00Z')`, invoice.Draft.ID, raw); err != nil {
		t.Fatal(err)
	}
	opened, err := s.OpenQuote("quo-old")
	if err != nil || opened.Quote.Status != "converted" || opened.Quote.InvoiceID != invoice.Draft.ID || len(opened.Advances) != 0 || opened.Remaining != "" {
		t.Fatalf("old quote: %+v %+v %v", opened.Quote, opened.Advances, err)
	}
	list, err := s.ListQuotes()
	if err != nil || len(list) != 1 || list[0].Status != "converted" || list[0].InvoiceID != invoice.Draft.ID || list[0].Advances != nil {
		t.Fatalf("list: %+v %v", list, err)
	}
	if _, err = s.CreateQuoteAdvance("quo-old", QuoteAdvanceRequest{Mode: "percent", Value: "30"}); err == nil {
		t.Error("advance on a converted quote")
	}
}
