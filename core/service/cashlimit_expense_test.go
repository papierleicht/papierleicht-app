package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func cashReceipt(gross, paid, way string) store.Expense {
	return store.Expense{Date: "2027-01-05", PaidDate: paid, Supplier: "Maschinenhandel", Category: "arbeitsmittel", Gross: gross, TaxRate: "19", PaidWith: way}
}

func TestExpenseCashLimitAtTheThresholds(t *testing.T) {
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
		// Unsaved, as the form asks before saving, and saved.
		n, err := s.ExpenseCashLimit(cashReceipt(strings.Replace(c.amount, ".", ",", 1), c.date, store.PaidCash))
		if err != nil {
			t.Fatal(err)
		}
		saved, err := s.SaveExpense(ExpenseUpload{Expense: cashReceipt(c.amount, c.date, store.PaidCash)})
		if err != nil {
			t.Fatal(err)
		}
		again, err := s.ExpenseCashLimit(saved)
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []*CashNotice{n, again} {
			switch {
			case c.rule == "" && got != nil:
				t.Errorf("%s on %s: unexpected %+v", c.amount, c.date, got)
			case c.rule != "" && (got == nil || got.Rule != c.rule || got.Received || got.Date != c.date || got.Total != c.amount || got.Invoices != 1):
				t.Errorf("%s on %s: got %+v, want %s", c.amount, c.date, got, c.rule)
			}
		}
		// The stored receipt gives way to what the form says now.
		if c.rule != "" {
			saved.Gross = "100.00"
			if n, err = s.ExpenseCashLimit(saved); err != nil || n != nil {
				t.Errorf("%s on %s: counted the stored amount again: %+v %v", c.amount, c.date, n, err)
			}
		}
	}
}

func TestExpenseCashLimitTexts(t *testing.T) {
	s := receivedService(t)
	n, err := s.ExpenseCashLimit(cashReceipt("12000.00", "2027-03-01", store.PaidCash))
	if err != nil || n == nil {
		t.Fatalf("%+v %v", n, err)
	}
	_, general := CashRuleText(CashRuleDueDiligence)
	if n.General != general || !strings.HasPrefix(n.Message, "Zu dieser Ausgabe hast du 12.000,00 € bar geleistet, die Schwelle von 10.000 € ist mit der Zahlung vom 01.03.2027 erreicht. ") || !strings.HasSuffix(n.Message, general) || n.Title != "Barzahlungen ab 10.000 €" {
		t.Fatalf("due diligence %+v", n)
	}
	if n, err = s.ExpenseCashLimit(cashReceipt("12000.00", "2027-08-01", store.PaidCash)); err != nil || n == nil || n.Rule != CashRuleBan || !strings.Contains(n.Message, "Zu dieser Ausgabe hast du 12.000,00 € bar geleistet, mehr als 10.000 € ab der Zahlung vom 01.08.2027.") || !strings.Contains(n.Message, "Art. 80 der Verordnung (EU) 2024/1624") {
		t.Fatalf("ban %+v %v", n, err)
	}
}

func TestExpenseCashLimitOnlyForCash(t *testing.T) {
	s := receivedService(t)
	for _, x := range []store.Expense{
		cashReceipt("12000.00", "2027-03-01", store.PaidBank),
		cashReceipt("12000.00", "2027-03-01", store.PaidPrivate),
		cashReceipt("12000.00", "2027-03-01", store.PaidOffset),
		cashReceipt("12000.00", "", store.PaidCash),
		cashReceipt("zwölf", "2027-03-01", store.PaidCash),
	} {
		if n, err := s.ExpenseCashLimit(x); err != nil || n != nil {
			t.Errorf("%s %q: %+v %v", x.PaidWith, x.PaidDate, n, err)
		}
	}
	// A cancelled receipt counts no longer.
	saved, err := s.SaveExpense(ExpenseUpload{Expense: cashReceipt("12000.00", "2027-03-01", store.PaidCash)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CancelExpense(saved.ID, "Doppelt erfasst"); err != nil {
		t.Fatal(err)
	}
	check, err := s.CashCheck([]store.InvoiceRef{{Direction: store.RefExpense, ID: saved.ID}})
	if err != nil || check.Paid != "0.00" || check.Notice != nil {
		t.Fatalf("cancelled %+v %v", check, err)
	}
}

// A received invoice paid partly in cash and a receipt paid in cash count
// together when a program puts them into one set.
func TestCashCheckMixesReceivedInvoicesAndReceipts(t *testing.T) {
	s := receivedService(t)
	if _, err := s.store.SaveReceived(model.ReceivedInvoice{ID: "er", Inspection: model.ImportInspection{Currency: "EUR", SellerName: "Händler", InvoiceNumber: "A-1", Totals: model.Totals{Gross: "8000.00"}}}, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordPayment(store.Payment{InvoiceID: "er", Direction: "incoming", Amount: "6000.00", Currency: "EUR", Date: "2027-07-05", Source: "manual", Method: model.PaymentCash, Reason: "Bar"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordPayment(store.Payment{InvoiceID: "er", Direction: "incoming", Amount: "2000.00", Currency: "EUR", Date: "2027-07-06", Source: "manual", Method: model.PaymentNonCash, Reason: "Überweisung"}); err != nil {
		t.Fatal(err)
	}
	x, err := s.SaveExpense(ExpenseUpload{Expense: cashReceipt("4000.01", "2027-07-12", store.PaidCash)})
	if err != nil {
		t.Fatal(err)
	}
	refs := []store.InvoiceRef{{Direction: "incoming", ID: "er"}, {Direction: store.RefExpense, ID: x.ID}}
	check, err := s.CashCheck(refs)
	if err != nil {
		t.Fatal(err)
	}
	if check.Paid != "10000.01" || check.Received != "0.00" || len(check.Payments) != 2 {
		t.Fatalf("totals %+v", check)
	}
	first, second := check.Payments[0], check.Payments[1]
	if first.Document.Direction != "incoming" || first.Rule != CashRuleDueDiligence || first.Amount != "6000.00" || first.Payment.ID == "" {
		t.Fatalf("invoice payment %+v", first)
	}
	if second.Document != (store.InvoiceRef{Direction: store.RefExpense, ID: x.ID}) || second.ID != x.ID || second.Rule != CashRuleBan || second.Amount != "4000.01" || second.Payment.ID != "" {
		t.Fatalf("receipt %+v", second)
	}
	n := check.Notice
	if n == nil || n.Rule != CashRuleBan || n.PaymentID != x.ID || n.Total != "10000.01" || n.Invoices != 2 || !strings.HasPrefix(n.Message, "Zu diesen Belegen hast du 10.000,01 € bar geleistet") {
		t.Fatalf("notice %+v", n)
	}
	// Each alone stays below the limit, and nothing links them.
	if n, err := s.CashLimit("incoming", "er"); err != nil || n != nil {
		t.Fatalf("invoice alone %+v %v", n, err)
	}
	if n, err := s.ExpenseCashLimit(x); err != nil || n != nil {
		t.Fatalf("receipt alone %+v %v", n, err)
	}
	// Up to 9 July 2027 the same 10,000.01 € reach the due-diligence amount.
	x.PaidDate = "2027-07-09"
	if _, err = s.SaveExpense(ExpenseUpload{Expense: x}); err != nil {
		t.Fatal(err)
	}
	if check, err = s.CashCheck(refs); err != nil || check.Notice == nil || check.Notice.Rule != CashRuleDueDiligence || check.Notice.Date != "2027-07-09" {
		t.Fatalf("before the ban %+v %v", check.Notice, err)
	}
}

func TestCashRuleOnTheDay(t *testing.T) {
	if CashRuleOn("2027-07-09") != CashRuleDueDiligence || CashRuleOn("2027-07-10") != CashRuleBan {
		t.Fatal("rule changes on 10.07.2027")
	}
}
