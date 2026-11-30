package service

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func offsetPay(id, invoice, direction, amount, date string) store.Payment {
	p := pay(id, invoice, direction, amount, date, "")
	p.Source, p.Method = "manual", model.PaymentOffset
	return p
}

var offset = store.PaymentMethod{Offset: true}

// offsetInput is the cash case with the cash payments settled by offset.
func offsetInput() datevInput {
	in := cashInput()
	in.Payments = []store.Payment{
		offsetPay("ver", "a", "outgoing", "300.00", "2026-01-10"),
		pay("bank", "a", "outgoing", "890.00", "2026-01-20", ""),
		offsetPay("lieferant", "er1", "incoming", "172.50", "2026-01-25"),
	}
	in.Methods = map[string]store.PaymentMethod{"ver": offset, "lieferant": offset}
	return in
}

func TestDatevOffsetPaymentsStayOffTheBankAccount(t *testing.T) {
	in := offsetInput()
	// Accounts for cash do not take offsets.
	in.Settings.Accounts.CashReceived, in.Settings.Accounts.CashPaid = "1360", "1890"
	b := buildDatevExport(in)
	got := paymentBookings(b)
	if len(got) != 1 || got["bank"].Account != "1200" || b.Preview.Payments != 1 {
		t.Fatalf("payment bookings %+v", got)
	}
	listed := issueEntries(b.Preview, "payment_offset")
	if !listed["ver"] || !listed["lieferant"] || listed["bank"] || datevIssue(b.Preview, "payment_offset").Severity != severityReview {
		t.Fatalf("checklist %+v", datevIssue(b.Preview, "payment_offset"))
	}
	if datevIssue(b.Preview, "payment_cash") != nil || datevIssue(b.Preview, "payment_cash_account") != nil || datevIssue(b.Preview, "payment_offset_account") != nil {
		t.Fatalf("offsets reported as cash: %+v", b.Preview.Issues)
	}
	if e := datevIssue(b.Preview, "payment_offset").Entries[0]; e.Note != "manuell erfasst, verrechnet" {
		t.Fatalf("note %q", e.Note)
	}
	if !b.Preview.Ready {
		t.Fatalf("preview %+v", b.Preview)
	}
}

func TestDatevOffsetPaymentsUseTheirOwnAccount(t *testing.T) {
	in := offsetInput()
	in.Settings.Accounts.Offset = "1590"
	b := buildDatevExport(in)
	got := paymentBookings(b)
	if v := got["ver"]; v.Account != "1590" || v.CounterAccount != "10000" || v.Side != "S" || v.Amount.String() != "300" {
		t.Fatalf("offset on an issued invoice: %+v", v)
	}
	if v := got["lieferant"]; v.Account != "1590" || v.CounterAccount != "70000" || v.Side != "H" || v.Amount.String() != "172.5" {
		t.Fatalf("offset on a received invoice: %+v", v)
	}
	if v := got["bank"]; v.Account != "1200" || b.Preview.Payments != 3 {
		t.Fatalf("bank part %+v, %d payments", v, b.Preview.Payments)
	}
	listed := issueEntries(b.Preview, "payment_offset_account")
	if !listed["ver"] || !listed["lieferant"] || datevIssue(b.Preview, "payment_offset") != nil {
		t.Fatalf("checklist %+v", b.Preview.Issues)
	}
}

func TestDatevOffsetAccountIsCheckedAndKeptEmpty(t *testing.T) {
	s := receivedService(t)
	settings := datevSettings("SKR03")
	settings.Accounts.Offset = "abc"
	if _, err := s.SaveDatevSettings(settings); err == nil {
		t.Fatal("accepted an account that is no number")
	}
	settings.Accounts.Offset = " 1590 "
	saved, err := s.SaveDatevSettings(settings)
	if err != nil || saved.Accounts.Offset != "1590" {
		t.Fatalf("%+v %v", saved.Accounts, err)
	}
	if def := datevSettings("SKR04"); def.Accounts.Offset != "" {
		t.Fatalf("the offset account has no standard: %q", def.Accounts.Offset)
	}
}
