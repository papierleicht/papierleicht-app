package service

import (
	"testing"

	"papierleicht.de/core/datev"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func cashPay(id, invoice, direction, amount, date string) store.Payment {
	p := pay(id, invoice, direction, amount, date, "")
	p.Source, p.Method = "manual", model.PaymentCash
	return p
}

var cash = store.PaymentMethod{Cash: true}

// cashInput is an invoice over 1190.00 paid 300.00 in cash and 890.00 by
// bank, and a received invoice over 172.50 paid in cash.
func cashInput() datevInput {
	in := datevCases("SKR03")
	in.Issued = []datevDoc{issuedDoc("a", "RE-1", "2026-01-05", tax("S", "19", "1000", "190"))}
	in.Received = in.Received[:1]
	in.Payments = []store.Payment{
		cashPay("bar", "a", "outgoing", "300.00", "2026-01-10"),
		pay("bank", "a", "outgoing", "890.00", "2026-01-20", ""),
		cashPay("lieferant", "er1", "incoming", "172.50", "2026-01-25"),
	}
	in.Methods = map[string]store.PaymentMethod{"bar": cash, "lieferant": cash}
	return in
}

func paymentBookings(b datevBuild) map[string]datev.Booking {
	out := map[string]datev.Booking{}
	for _, v := range b.Bookings {
		if v.DocKind == "payment" {
			out[v.DocID] = v.Booking
		}
	}
	return out
}

func issueEntries(p DatevPreview, code string) map[string]bool {
	out := map[string]bool{}
	if issue := datevIssue(p, code); issue != nil {
		for _, e := range issue.Entries {
			out[e.ID] = true
		}
	}
	return out
}

func TestDatevCashPaymentsStayOutWithoutACashAccount(t *testing.T) {
	for _, basis := range []string{"soll", "ist"} {
		in := cashInput()
		in.TaxBasis = basis
		b := buildDatevExport(in)
		got := paymentBookings(b)
		if len(got) != 1 || got["bank"].Account != "1200" || got["bank"].Side != "S" || got["bank"].Amount.String() != "890" {
			t.Fatalf("%s: payment bookings %+v", basis, got)
		}
		if b.Preview.Payments != 1 {
			t.Fatalf("%s: counted %d payments", basis, b.Preview.Payments)
		}
		listed := issueEntries(b.Preview, "payment_cash")
		if !listed["bar"] || !listed["lieferant"] || listed["bank"] || datevIssue(b.Preview, "payment_cash").Severity != severityReview {
			t.Fatalf("%s: checklist %+v", basis, datevIssue(b.Preview, "payment_cash"))
		}
		if datevIssue(b.Preview, "payment_cash_account") != nil || !b.Preview.Ready {
			t.Fatalf("%s: preview %+v", basis, b.Preview)
		}
	}
}

func TestDatevCashPaymentsUseTheAccountOfTheirDirection(t *testing.T) {
	in := cashInput()
	in.Settings.Accounts.CashReceived = "1360"
	b := buildDatevExport(in)
	got := paymentBookings(b)
	if v := got["bar"]; v.Account != "1360" || v.CounterAccount != "10000" || v.Side != "S" || v.Amount.String() != "300" {
		t.Fatalf("cash received: %+v", v)
	}
	if v := got["bank"]; v.Account != "1200" {
		t.Fatalf("bank part of a mixed payment: %+v", v)
	}
	if _, booked := got["lieferant"]; booked || !issueEntries(b.Preview, "payment_cash")["lieferant"] {
		t.Fatal("cash paid out booked without an account for it")
	}
	if !issueEntries(b.Preview, "payment_cash_account")["bar"] {
		t.Fatal("the preview does not say that cash went to the cash account")
	}

	in.Settings.Accounts.CashReceived, in.Settings.Accounts.CashPaid = "", "1890"
	b = buildDatevExport(in)
	got = paymentBookings(b)
	if v := got["lieferant"]; v.Account != "1890" || v.CounterAccount != "70000" || v.Side != "H" || v.Amount.String() != "172.5" {
		t.Fatalf("cash paid to a supplier: %+v", v)
	}
	if _, booked := got["bar"]; booked {
		t.Fatal("cash received booked against the account for cash paid out")
	}
	for _, v := range b.Bookings {
		if v.DocKind == "payment" && (v.DocID == "bar" || v.DocID == "lieferant") && v.Account == "1200" {
			t.Fatalf("cash booked against the bank: %+v", v)
		}
	}
}

func TestDatevCashRefundsArePaidOut(t *testing.T) {
	in := cashInput()
	credit := issuedDoc("gs", "GS-1", "2026-01-15", tax("S", "19", "100", "19"))
	credit.Credit = true
	in.Issued = append(in.Issued, credit)
	in.Payments = []store.Payment{
		cashPay("erstattung", "gs", "outgoing", "119.00", "2026-01-16"),
		cashPay("zurück", "a", "outgoing", "-50.00", "2026-01-17"),
	}
	in.Methods = map[string]store.PaymentMethod{"erstattung": cash, "zurück": cash}
	in.Settings.Accounts.CashReceived, in.Settings.Accounts.CashPaid = "1360", "1890"
	got := paymentBookings(buildDatevExport(in))
	if v := got["erstattung"]; v.Account != "1890" || v.Side != "H" || v.Amount.String() != "119" {
		t.Fatalf("cash refund on a credit note: %+v", v)
	}
	if v := got["zurück"]; v.Account != "1890" || v.Side != "H" || v.Amount.String() != "50" {
		t.Fatalf("cash refund on an invoice: %+v", v)
	}
}

// A payment from before payments had a method counts as cash when the store
// derives it so; the export treats it like any other cash payment.
func TestDatevDerivedCashPayment(t *testing.T) {
	in := cashInput()
	older := pay("alt", "a", "outgoing", "300.00", "2026-01-10", "")
	older.Source = "manual"
	in.Payments = []store.Payment{older}
	in.Methods = map[string]store.PaymentMethod{"alt": {Cash: true, Derived: true}}
	b := buildDatevExport(in)
	if len(paymentBookings(b)) != 0 {
		t.Fatal("derived cash payment booked against the bank")
	}
	issue := datevIssue(b.Preview, "payment_cash")
	if issue == nil || len(issue.Entries) != 1 || issue.Entries[0].Note != "manuell erfasst, bar (abgeleitet aus der Zahlungsart der Rechnung)" {
		t.Fatalf("checklist %+v", issue)
	}
}

func TestDatevCashForSmallBusinessesAndAdvanceInvoices(t *testing.T) {
	in := cashInput()
	in.SmallBusiness = true
	in.Settings.Accounts.CashReceived = "1360"
	if v := paymentBookings(buildDatevExport(in))["bar"]; v.Account != "1360" || v.TaxKey != "" {
		t.Fatalf("small business: %+v", v)
	}

	adv := advanceDatevInput(cashPay("anz", "a", "outgoing", "1190.00", "2026-03-10"))
	adv.Methods = map[string]store.PaymentMethod{"anz": cash}
	b := buildDatevExport(adv)
	if _, booked := paymentBookings(b)["anz"]; booked || !issueEntries(b.Preview, "payment_cash")["anz"] {
		t.Fatal("cash payment on an advance invoice")
	}
	// The revenue of the advance invoice still follows the cash payment.
	revenue := false
	for _, v := range b.Bookings {
		if v.DocKind != "payment" && v.DocID == "a" && v.CounterAccount == "8400" && v.Amount.String() == "1190" {
			revenue = true
		}
	}
	if !revenue {
		t.Fatalf("advance revenue missing: %+v", b.Bookings)
	}
}

// The service reads the method from the store: a cash payment recorded by hand
// never reaches the bank account in the export.
func TestDatevExportReadsThePaymentMethod(t *testing.T) {
	s := receivedService(t)
	settings := datevSettings("SKR03")
	if _, err := s.SaveDatevSettings(settings); err != nil {
		t.Fatal(err)
	}
	id := issueTestDoc(t, s, "RE-100", "invoice", "", "119.00")
	if _, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: "119.00", Currency: "EUR", Date: "2026-01-10", Source: "manual", Method: model.PaymentCash, Reason: "Bar"}); err != nil {
		t.Fatal(err)
	}
	in, err := s.loadDatevInput("2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Payments) != 1 || !in.Methods[in.Payments[0].ID].Cash {
		t.Fatalf("methods %+v", in.Methods)
	}
}

// A receipt paid in cash goes against the account for cash paid out once it
// is filled in; without it, and for receipts paid privately, nothing changes.
func TestDatevCashReceiptsUseTheAccountForCashPaidOut(t *testing.T) {
	in := datevInput{From: "2026-10-01", To: "2026-12-31", Settings: datevSettings("SKR03"), TaxBasis: "soll"}
	in.Expenses = []store.Expense{
		{ID: "bar", Number: "B-1", Supplier: "Kiosk", Date: "2026-10-12", Category: "arbeitsmittel", Gross: "59.90", TaxRate: "19", PaidDate: "2026-10-12", PaidWith: store.PaidCash},
		{ID: "privat", Number: "B-2", Supplier: "Tankstelle", Date: "2026-10-13", Category: "fahrzeug", Gross: "80.00", TaxRate: "19", PaidDate: "2026-10-13", PaidWith: store.PaidPrivate},
	}
	b := buildDatevExport(in)
	if len(paymentBookings(b)) != 0 || !issueEntries(b.Preview, "expense_not_bank")["bar"] || !issueEntries(b.Preview, "expense_not_bank")["privat"] {
		t.Fatalf("without an account: %+v", b.Preview.Issues)
	}
	in.Settings.Accounts.CashReceived = "1360" // the other direction changes nothing
	if len(paymentBookings(buildDatevExport(in))) != 0 {
		t.Fatal("cash paid out booked against the account for cash received")
	}
	in.Settings.Accounts.CashPaid = "1890"
	b = buildDatevExport(in)
	got := paymentBookings(b)
	if v := got["bar"]; len(got) != 1 || v.Account != "1890" || v.CounterAccount != "70000" || v.Side != "H" || v.Amount.String() != "59.9" {
		t.Fatalf("cash receipt: %+v", got)
	}
	if !issueEntries(b.Preview, "payment_cash_account")["bar"] || issueEntries(b.Preview, "expense_not_bank")["bar"] || !issueEntries(b.Preview, "expense_not_bank")["privat"] {
		t.Fatalf("checklist %+v", b.Preview.Issues)
	}
	if b.Preview.Payments != 1 {
		t.Fatalf("%d payments", b.Preview.Payments)
	}
}
