package service

import (
	"testing"

	"papierleicht.de/core/store"
)

// transitInput has one account whose balance the bank reported on
// 2026-11-02: 2,000 €.
func transitInput() financeInput {
	in := baseInput()
	in.Settings.ReservePercent = "0"
	in.BankBalances = []bankBalance{{Account: "DE02120300000000202051", Currency: "EUR", Date: "2026-11-02", Amount: d("2000")}}
	in.Overview.Methods = map[string]store.PaymentMethod{}
	return in
}

func bankReceipt(id, paid, gross string) store.Expense {
	return store.Expense{ID: id, Supplier: "Lieferant " + id, Date: paid, PaidDate: paid, PaidWith: store.PaidBank, Gross: gross}
}

func transitIDs(f FinanceFigure) []string {
	out := []string{}
	for _, e := range f.Entries {
		out = append(out, e.ID)
	}
	return out
}

func TestReceiptPaidByBankWaitsAsInTransit(t *testing.T) {
	in := transitInput()
	in.Expenses = []store.Expense{
		bankReceipt("today", "2026-11-02", "119.00"),  // the bank may book it later today
		bankReceipt("later", "2026-11-05", "238.00"),  // paid after the balance
		bankReceipt("before", "2026-11-01", "500.00"), // in the balance already
	}
	cash := bankReceipt("cash", "2026-11-03", "50.00")
	cash.PaidWith = store.PaidCash
	private := bankReceipt("private", "2026-11-03", "60.00")
	private.PaidWith = store.PaidPrivate
	linked := bankReceipt("linked", "2026-11-03", "70.00")
	linked.BookingID = "bk-linked"
	unpaid := bankReceipt("unpaid", "", "80.00")
	in.Expenses = append(in.Expenses, cash, private, linked, unpaid)
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	if r.InTransitOut.Amount != "357.00" || len(r.InTransitOut.Entries) != 2 {
		t.Fatalf("in transit %s %v", r.InTransitOut.Amount, transitIDs(r.InTransitOut))
	}
	if r.InTransitIn.Amount != "0.00" {
		t.Fatalf("incoming %+v", r.InTransitIn)
	}
	if r.Available.Amount != "1643.00" {
		t.Fatalf("available %s", r.Available.Amount)
	}
}

func TestBalanceTypedInCoversItsWholeDay(t *testing.T) {
	in := transitInput()
	in.BankBalances = nil
	in.Settings.Balances = []store.AccountBalance{{AccountID: "DE02120300000000202051", Amount: "2000.00", Date: "2026-11-02"}}
	in.Expenses = []store.Expense{bankReceipt("same-day", "2026-11-02", "119.00"), bankReceipt("next-day", "2026-11-03", "238.00")}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	if ids := transitIDs(r.InTransitOut); len(ids) != 1 || ids[0] != "next-day" {
		t.Fatalf("in transit %v", ids)
	}
}

func TestBookingThatArrivedTakesTheReceiptOut(t *testing.T) {
	in := transitInput()
	// Two receipts over the same amount; one booking has arrived but is not
	// assigned yet: it stands for one of them only.
	in.Expenses = []store.Expense{bankReceipt("a", "2026-11-03", "119.00"), bankReceipt("b", "2026-11-04", "119.00")}
	in.Bookings = []PaymentBooking{
		booking("arrived", "2026-11-02", -119_00),
		booking("old", "2026-10-20", -119_00),     // too long before the payment
		booking("incoming", "2026-11-03", 119_00), // the other way
		booking("assigned", "2026-11-03", -119_00),
		booking("treated", "2026-11-03", -119_00),
	}
	in.Overview.Payments = []store.Payment{pay("p", "x", "incoming", "119.00", "2026-11-03", "assigned")}
	in.Treatments["treated"] = store.BookingTreatment{BookingID: "treated", Kind: "private"}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	if r.InTransitOut.Amount != "119.00" || len(r.InTransitOut.Entries) != 1 {
		t.Fatalf("in transit %s %v", r.InTransitOut.Amount, transitIDs(r.InTransitOut))
	}
}

func TestPaymentsByHandInTransit(t *testing.T) {
	in := transitInput()
	in.Issued = []issuedTax{invoice19("sale", "RE-1", "2026-10-20"), {ID: "credit", Number: "GS-1", Partner: "Kunde", Currency: "EUR", Credit: true, Gross: d("-100")}}
	manual := func(id, invoice, direction, amount string) store.Payment {
		p := pay(id, invoice, direction, amount, "2026-11-03", "")
		p.Source = "manual"
		return p
	}
	in.Overview.Payments = []store.Payment{
		manual("paid-out", "bill", "incoming", "300.00"),
		manual("cash-out", "bill", "incoming", "40.00"),
		manual("offset", "bill", "incoming", "20.00"),
		manual("customer", "sale", "outgoing", "1190.00"),
		manual("credit-out", "credit", "outgoing", "100.00"),
		manual("revoked", "bill", "incoming", "10.00"),
		pay("from-bank", "bill", "incoming", "30.00", "2026-11-03", "bk"),
	}
	in.Overview.Payments[5].RevokedAt = "2026-11-03T10:00:00Z"
	in.Overview.Methods["cash-out"] = store.PaymentMethod{Cash: true}
	in.Overview.Methods["offset"] = store.PaymentMethod{Offset: true}
	in.Incomes = []store.Income{
		{ID: "tip", Kind: store.IncomeOther, Date: "2026-11-04", Gross: "50.00", Partner: "Kunde"},
		{ID: "till", Kind: store.IncomeOther, Date: "2026-11-04", Gross: "70.00", PaidWith: store.PaidCash},
		{ID: "booked", Kind: store.IncomeOther, Date: "2026-11-04", Gross: "90.00", BookingID: "bk2"},
	}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	if r.InTransitOut.Amount != "400.00" || len(r.InTransitOut.Entries) != 2 {
		t.Fatalf("out %s %v", r.InTransitOut.Amount, transitIDs(r.InTransitOut))
	}
	if r.InTransitIn.Amount != "1240.00" || len(r.InTransitIn.Entries) != 2 {
		t.Fatalf("in %s %v", r.InTransitIn.Amount, transitIDs(r.InTransitIn))
	}
	// Money on its way in is not free yet, like an open invoice: 2,000 €
	// less 400 € paid out and the 190 € Umsatzsteuer of RE-1.
	if r.Available.Amount != "1410.00" {
		t.Fatalf("available %s", r.Available.Amount)
	}
	for _, e := range r.InTransitIn.Entries {
		if e.ID == "customer" && e.Label != "Zahlung zu RE-1 · Kunde" {
			t.Fatalf("label %q", e.Label)
		}
	}
}

func TestNoBalanceNothingInTransit(t *testing.T) {
	in := transitInput()
	in.BankBalances = nil
	in.Expenses = []store.Expense{bankReceipt("a", "2026-11-03", "119.00")}
	r := buildFinanceReport(in)
	if len(r.InTransitOut.Entries) != 0 || r.Available.Available {
		t.Fatalf("without a balance nothing is in transit: %+v", r.InTransitOut)
	}
}

func TestNewestBalanceDecidesForSeveralAccounts(t *testing.T) {
	in := transitInput()
	in.BankBalances = append(in.BankBalances, bankBalance{Account: "DE89370400440532013000", Currency: "EUR", Date: "2026-10-20", Amount: d("100")})
	in.Expenses = []store.Expense{bankReceipt("between", "2026-10-25", "119.00")}
	r := buildFinanceReport(in)
	if len(r.InTransitOut.Entries) != 0 {
		t.Fatalf("a payment before the newest balance may be in it: %v", transitIDs(r.InTransitOut))
	}
}
