package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func cashLimitDoc(t *testing.T, s *InvoiceService, number string, change func(*model.InvoiceDraft)) string {
	t.Helper()
	d := model.NewDraft()
	d.Customer.Name, d.Number, d.Currency = "Musterkunde", number, "EUR"
	if change != nil {
		change(&d)
	}
	d, err := s.store.SaveInvoice(d, "20000.00")
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.store.Issue(d.ID, d, "20000.00", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return d.ID
}

func recordCash(t *testing.T, s *InvoiceService, id, amount, date, method string) store.Payment {
	t.Helper()
	p, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: date, Source: "manual", Method: method, Reason: "Test"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func cashNotice(t *testing.T, s *InvoiceService, id string) *CashNotice {
	t.Helper()
	n, err := s.CashLimit("outgoing", id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCashLimitAtTheThresholds(t *testing.T) {
	for _, c := range []struct {
		amount, date, rule string
	}{
		{"9999.99", "2027-07-09", ""},
		{"10000.00", "2027-07-09", CashRuleDueDiligence},
		{"10000.01", "2027-07-09", CashRuleDueDiligence},
		{"9999.99", "2027-07-10", ""},
		{"10000.00", "2027-07-10", ""},
		{"10000.01", "2027-07-10", CashRuleBan},
	} {
		s := receivedService(t)
		id := cashLimitDoc(t, s, "RE-1", nil)
		p := recordCash(t, s, id, c.amount, c.date, model.PaymentCash)
		n := cashNotice(t, s, id)
		switch {
		case c.rule == "" && n != nil:
			t.Errorf("%s on %s: unexpected %+v", c.amount, c.date, n)
		case c.rule != "" && (n == nil || n.Rule != c.rule || n.PaymentID != p.ID || n.Date != c.date || !n.Received):
			t.Errorf("%s on %s: got %+v, want %s", c.amount, c.date, n, c.rule)
		}
	}
}

func TestCashLimitTexts(t *testing.T) {
	s := receivedService(t)
	id := cashLimitDoc(t, s, "RE-1", nil)
	recordCash(t, s, id, "10000.00", "2027-07-09", model.PaymentCash)
	n := cashNotice(t, s, id)
	if n == nil || !strings.Contains(n.Message, "§ 10 Abs. 6a des Geldwäschegesetzes") || !strings.Contains(n.Message, "10.000,00 € bar erhalten") || !strings.Contains(n.Message, "09.07.2027") || !strings.Contains(n.Message, "Ausnahmen") {
		t.Fatalf("due diligence %+v", n)
	}
	recordCash(t, s, id, "0.01", "2027-07-10", model.PaymentCash)
	n = cashNotice(t, s, id)
	if n == nil || n.Rule != CashRuleBan || !strings.Contains(n.Message, "Art. 80 der Verordnung (EU) 2024/1624") || !strings.Contains(n.Message, "10.000,01 €") || !strings.Contains(n.Message, "Ausnahmen") {
		t.Fatalf("ban %+v", n)
	}
}

func TestCashLimitCountsLinkedDocuments(t *testing.T) {
	s := receivedService(t)
	advance := cashLimitDoc(t, s, "AN-1", nil)
	final := cashLimitDoc(t, s, "RE-2", func(d *model.InvoiceDraft) { d.PrecedingInvoiceNumber = "AN-1" })
	other := cashLimitDoc(t, s, "RE-3", nil)
	recordCash(t, s, advance, "3000.00", "2026-05-02", model.PaymentCash)
	if n := cashNotice(t, s, final); n != nil {
		t.Fatalf("3.000 € reported: %+v", n)
	}
	recordCash(t, s, final, "8000.00", "2026-06-10", model.PaymentCash)
	for _, id := range []string{advance, final} {
		n := cashNotice(t, s, id)
		if n == nil || n.Rule != CashRuleDueDiligence || n.Total != "11000.00" || n.Invoices != 2 || n.Date != "2026-06-10" {
			t.Fatalf("linked documents: %+v", n)
		}
		if !strings.Contains(n.Message, "einem mit ihr verknüpften Beleg") {
			t.Fatalf("text %q", n.Message)
		}
	}
	if n := cashNotice(t, s, other); n != nil {
		t.Fatalf("unlinked invoice: %+v", n)
	}

	// A credit note correcting the invoice joins the group; its cash refund
	// is money paid out and does not lower the cash taken in.
	credit := cashLimitDoc(t, s, "GS-1", func(d *model.InvoiceDraft) { d.Kind, d.CorrectsInvoiceID = "credit-note", final })
	recordCash(t, s, credit, "500.00", "2026-06-20", model.PaymentCash)
	sum, err := s.store.CashSum([]store.InvoiceRef{{Direction: "outgoing", ID: credit}})
	if err != nil || sum.Paid != "500.00" || sum.Received != "0.00" {
		t.Fatalf("credit note refund %+v %v", sum, err)
	}
	if n := cashNotice(t, s, credit); n == nil || n.Invoices != 3 || n.Total != "11000.00" || !n.Received {
		t.Fatalf("group with credit note: %+v", n)
	}
}

// A remainder invoice names its advance invoices only in finalBilling: the
// cash on all of them belongs to one supply.
func TestCashLimitCountsTheAdvancesOfARemainderInvoice(t *testing.T) {
	s := receivedService(t)
	advance := func(d *model.InvoiceDraft) { d.AdvancePayment = true }
	first := cashLimitDoc(t, s, "AN-1", advance)
	second := cashLimitDoc(t, s, "AN-2", advance)
	recordCash(t, s, first, "4000.00", "2026-05-02", model.PaymentCash)
	recordCash(t, s, second, "4000.00", "2026-05-20", model.PaymentCash)
	remainder := cashLimitDoc(t, s, "RE-3", func(d *model.InvoiceDraft) {
		d.FinalBilling = &model.FinalBilling{Mode: model.FinalModeRemainder, Advances: []model.FinalAdvance{{InvoiceID: first}, {InvoiceID: second}}}
	})
	other := cashLimitDoc(t, s, "RE-4", nil)
	recordCash(t, s, remainder, "3000.00", "2026-06-10", model.PaymentCash)
	for _, id := range []string{first, second, remainder} {
		n := cashNotice(t, s, id)
		if n == nil || n.Rule != CashRuleDueDiligence || n.Total != "11000.00" || n.Invoices != 3 || n.Date != "2026-06-10" {
			t.Fatalf("advances and remainder: %+v", n)
		}
	}
	if n := cashNotice(t, s, other); n != nil {
		t.Fatalf("unlinked invoice: %+v", n)
	}
}

func TestCashLimitIgnoresRevokedAndNonCashPayments(t *testing.T) {
	s := receivedService(t)
	id := cashLimitDoc(t, s, "RE-1", nil)
	revoked := recordCash(t, s, id, "6000.00", "2026-05-02", model.PaymentCash)
	if err := s.RevokePayment(revoked.ID, "Falsch erfasst"); err != nil {
		t.Fatal(err)
	}
	recordCash(t, s, id, "6000.00", "2026-05-03", model.PaymentNonCash)
	recordCash(t, s, id, "5000.00", "2026-05-04", model.PaymentCash)
	if n := cashNotice(t, s, id); n != nil {
		t.Fatalf("revoked or non-cash payment counted: %+v", n)
	}
	sum, err := s.store.CashSum([]store.InvoiceRef{{Direction: "outgoing", ID: id}})
	if err != nil || sum.Received != "5000.00" || len(sum.Payments) != 1 {
		t.Fatalf("sum %+v %v", sum, err)
	}
}

func TestCashLimitSumTakesAnyInvoices(t *testing.T) {
	s := receivedService(t)
	a := cashLimitDoc(t, s, "RE-1", nil)
	b := cashLimitDoc(t, s, "RE-2", nil)
	recordCash(t, s, a, "3000.00", "2026-05-02", model.PaymentCash)
	recordCash(t, s, b, "8000.00", "2026-05-03", model.PaymentCash)
	sum, err := s.store.CashSum([]store.InvoiceRef{{Direction: "outgoing", ID: a}, {Direction: "outgoing", ID: b}, {Direction: "incoming", ID: "unbekannt"}})
	if err != nil || sum.Received != "11000.00" || sum.Paid != "0.00" || len(sum.Payments) != 2 {
		t.Fatalf("sum %+v %v", sum, err)
	}
	if n := checkCashLimit(sum, 2); n == nil || n.Rule != CashRuleDueDiligence {
		t.Fatalf("notice %+v", n)
	}
}

func TestCashLimitPreviewBeforeSaving(t *testing.T) {
	s := receivedService(t)
	id := cashLimitDoc(t, s, "RE-1", nil)
	recordCash(t, s, id, "3000.00", "2027-08-01", model.PaymentCash)
	p := store.Payment{InvoiceID: id, Direction: "outgoing", Amount: "8000,00", Currency: "EUR", Date: "2027-08-02", Source: "manual", Method: model.PaymentCash}
	n, err := s.CashLimitPreview(p)
	if err != nil || n == nil || n.Rule != CashRuleBan || n.PaymentID != "preview" || n.Total != "11000.00" {
		t.Fatalf("preview %+v %v", n, err)
	}
	p.Method = model.PaymentNonCash
	if n, err = s.CashLimitPreview(p); err != nil || n != nil {
		t.Fatalf("non-cash preview %+v %v", n, err)
	}
	if n := cashNotice(t, s, id); n != nil {
		t.Fatalf("the preview saved something: %+v", n)
	}
}

func TestCashLimitForCashPaidToASupplier(t *testing.T) {
	s := receivedService(t)
	if _, err := s.store.SaveReceived(model.ReceivedInvoice{ID: "er", Inspection: model.ImportInspection{Currency: "EUR", SellerName: "Händler", InvoiceNumber: "A-1", Totals: model.Totals{Gross: "12000.00"}}}, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordPayment(store.Payment{InvoiceID: "er", Direction: "incoming", Amount: "12000.00", Currency: "EUR", Date: "2027-09-01", Source: "manual", Method: model.PaymentCash, Reason: "Bar"}); err != nil {
		t.Fatal(err)
	}
	n, err := s.CashLimit("incoming", "er")
	if err != nil || n == nil || n.Rule != CashRuleBan || n.Received || !strings.Contains(n.Message, "bar geleistet") {
		t.Fatalf("supplier %+v %v", n, err)
	}
}
