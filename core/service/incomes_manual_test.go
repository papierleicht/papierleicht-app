package service

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// An income without a bank booking counts like one with it, and says how the
// money came.
func TestIncomeRecordedByHand(t *testing.T) {
	s, _ := reconciliationService(t)
	base := store.Income{Kind: store.IncomeOther, Date: "2026-02-03", Partner: "Agentur", Gross: "119,00", TaxRate: "19", PaidWith: store.PaidCash, BookingAmount: "77"}
	for name, change := range map[string]func(*store.Income){
		"no day":             func(x *store.Income) { x.Date = "" },
		"no way":             func(x *store.Income) { x.PaidWith = "" },
		"unknown way":        func(x *store.Income) { x.PaidWith = "paypal" },
		"returned debit":     func(x *store.Income) { x.Kind, x.Category = store.IncomeReturn, "edv" },
		"unknown booking":    func(x *store.Income) { x.BookingID = "nope" },
		"amount is negative": func(x *store.Income) { x.Gross = "-1" },
	} {
		x := base
		change(&x)
		if _, err := s.SaveIncome(IncomeUpload{Income: x}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	saved, err := s.SaveIncome(IncomeUpload{Income: base})
	if err != nil || saved.Number == "" || saved.BookingAmount != "" || saved.Way() != store.PaidCash || saved.TaxDate != "2026-02-03" {
		t.Fatalf("saved %+v %v", saved, err)
	}
	if list, err := s.BookingsForIncome(saved.ID); err != nil || len(list) != 0 {
		t.Fatalf("cash takes a booking: %+v %v", list, err)
	}
	view, err := s.EUR(2026)
	if err != nil || eurAmount(view.EUR.Income, "112") != "100.00" || eurAmount(view.EUR.Income, "140") != "19.00" {
		t.Fatalf("EÜR %+v %v", view.EUR.Income, err)
	}
	list, err := s.Journal("2026-02-01", "2026-02-28")
	if err != nil || len(list) != 1 || list[0].Account != "bar" || list[0].Amount != "119.00" || list[0].Group != "in" {
		t.Fatalf("journal %+v %v", list, err)
	}
	records, err := s.auditRecords("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, table := range records.tables(fileNames{}) {
		if table.Name == "Einnahmen" {
			found = strings.Contains(strings.Join(table.Rows[0], "|"), "|bar|")
		}
	}
	if !found {
		t.Fatal("export for the tax audit does not name the way of the payment")
	}
	if since, err := s.JournalSince(); err != nil || since != 2026 {
		t.Fatal(since, err)
	}
	if _, err = s.CancelIncome(saved.ID, "doppelt"); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.Journal("2026-02-01", "2026-02-28"); len(list) != 0 {
		t.Fatalf("cancelled income in the journal %+v", list)
	}
}

// A bank booking that arrives later belongs to the income recorded by hand
// and brings its day; it is never counted twice.
func TestIncomeRecordedByHandTakesItsBooking(t *testing.T) {
	s, _ := reconciliationService(t)
	x, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Date: "2026-02-03", TaxDate: "2026-01-20", Partner: "Agentur", Gross: "119", TaxRate: "19", PaidWith: store.PaidBank}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportPaymentCSV("DE1", csvHead+"2026-02-05;119;EUR;Agentur;;Provision;\n2026-02-06;118,99;EUR;Andere;;X;\n2026-02-07;-119;EUR;Agentur;;Y;\n"); err != nil {
		t.Fatal(err)
	}
	r, err := s.ReconcilePayments()
	if err != nil {
		t.Fatal(err)
	}
	offered := 0
	var small string
	for _, p := range r.Pending {
		if p.Booking.Data.Amount == 11899 {
			small = p.Booking.ID
		}
		for _, i := range p.Incomes {
			if i.ID != x.ID || len(i.Reasons) != 2 || p.Booking.Data.Amount != 11900 {
				t.Fatalf("suggestion %+v for %+v", i, p.Booking)
			}
			offered++
		}
	}
	if offered != 1 {
		t.Fatalf("offered %d", offered)
	}
	if _, err = s.AssignBookingToIncome(small, x.ID); err == nil {
		t.Fatal("booking overspent")
	}
	list, err := s.BookingsForIncome(x.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("bookings %+v %v", list, err)
	}
	linked, err := s.AssignBookingToIncome(list[0].ID, x.ID)
	if err != nil || linked.Date != "2026-02-05" || linked.TaxDate != "2026-01-20" || linked.BookingAmount != "119.00" || linked.Net != x.Net {
		t.Fatalf("linked %+v %v", linked, err)
	}
	if _, err = s.AssignBookingToIncome(list[0].ID, x.ID); err == nil {
		t.Fatal("linked twice")
	}
	journal, err := s.Journal("2026-02-01", "2026-02-28")
	if err != nil || len(journal) != 3 {
		t.Fatalf("journal %+v %v", journal, err)
	}
	if report, err := s.store.VerifyAudit(nil); err != nil || !report.OK {
		t.Fatalf("change log %+v %v", report.Problems, err)
	}
}

func TestLinkingAnIncomeFollowsTheTaxBasisAndTheClosedPeriod(t *testing.T) {
	s, _ := reconciliationService(t)
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "ist", VATPeriod: "monthly"}); err != nil {
		t.Fatal(err)
	}
	save := func(gross string) store.Income {
		x, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Date: "2026-02-03", TaxDate: "2026-01-20", Partner: "Agentur", Gross: gross, TaxRate: "19", PaidWith: store.PaidBank}})
		if err != nil || x.TaxDate != "2026-02-03" {
			t.Fatalf("%+v %v", x, err)
		}
		return x
	}
	open, late, same := save("10"), save("20"), save("30")
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-03-02;10;EUR;A;;a;\n2026-03-02;20;EUR;B;;b;\n2026-02-03;30;EUR;C;;c;\n"); err != nil {
		t.Fatal(err)
	}
	link := func(x store.Income) (store.Income, error) {
		list, err := s.BookingsForIncome(x.ID)
		if err != nil || len(list) != 1 {
			t.Fatalf("%+v %v", list, err)
		}
		return s.AssignBookingToIncome(list[0].ID, x.ID)
	}
	if x, err := link(open); err != nil || x.Date != "2026-03-02" || x.TaxDate != "2026-03-02" {
		t.Fatalf("ist %+v %v", x, err)
	}
	if _, err := s.store.LockPeriod("", "2026-02-28"); err != nil {
		t.Fatal(err)
	}
	if _, err := link(late); err == nil || !strings.Contains(err.Error(), "02.03.2026") {
		t.Fatalf("moved out of a closed period: %v", err)
	}
	if x, err := link(same); err != nil || x.BookingID == "" {
		t.Fatalf("same day %+v %v", x, err)
	}
}

func TestIncomeCashLimit(t *testing.T) {
	s, _ := reconciliationService(t)
	x := store.Income{Date: "2026-02-03", Gross: "9999,99", PaidWith: store.PaidCash}
	if n, err := s.IncomeCashLimit(x); n != nil || err != nil {
		t.Fatal(n, err)
	}
	x.Gross = "10000"
	n, err := s.IncomeCashLimit(x)
	if err != nil || n == nil || !n.Received || !strings.HasPrefix(n.Message, "Zu dieser Einnahme hast du 10.000,00 €") {
		t.Fatalf("%+v %v", n, err)
	}
	x.PaidWith = store.PaidBank
	if n, err = s.IncomeCashLimit(x); n != nil || err != nil {
		t.Fatal(n, err)
	}
}

// Only money on the bank account is booked against it.
func TestIncomeWaysInDatev(t *testing.T) {
	in := datevInput{From: "2026-01-01", To: "2026-03-31", Created: datevCases("SKR03").Created, Settings: datevSettings("SKR03"), TaxBasis: "soll"}
	for id, way := range map[string]string{"b": store.PaidBank, "c": store.PaidCash, "p": store.PaidPrivate, "o": store.PaidOffset} {
		x := incomeRecord(id, store.IncomeOther, "2026-01-11", "119.00", "19")
		x.BookingID, x.PaidWith = "", way
		in.Incomes = append(in.Incomes, x)
	}
	payments := func() map[string]string {
		out := map[string]string{}
		for _, x := range buildDatevExport(in).Bookings {
			if x.DocKind == "payment" {
				out[x.DocID] = x.Account
			}
		}
		return out
	}
	if got := payments(); len(got) != 1 || got["b"] == "" {
		t.Fatalf("payments %v", got)
	}
	codes := map[string]int{}
	for _, i := range buildDatevExport(in).Preview.Issues {
		codes[i.Code] = len(i.Entries)
	}
	if codes["payment_cash"] != 1 || codes["payment_offset"] != 1 || codes["income_not_bank"] != 1 {
		t.Fatalf("issues %v", codes)
	}
	in.Settings.Accounts.CashReceived, in.Settings.Accounts.Offset = "1590", "1591"
	if got := payments(); len(got) != 3 || got["c"] != "1590" || got["o"] != "1591" {
		t.Fatalf("payments %v", got)
	}
}

// What is not paid yet has not moved money and stays out of the journal; a
// bank booking that paid two invoices stands once.
func TestJournalHoldsMovementsOnly(t *testing.T) {
	in := financeInput{From: "2026-02-01", To: "2026-02-28", Treatments: map[string]store.BookingTreatment{},
		Issued:   []issuedTax{{ID: "a", Number: "RE-1", Partner: "Kunde", IssueDate: "2026-02-02", Currency: "EUR"}, {ID: "b", Number: "RE-2", Partner: "Kunde", IssueDate: "2026-02-03", Currency: "EUR"}},
		Received: []model.ReceivedInvoice{{ID: "r", ImportedAt: "2026-02-04T10:00:00Z", Filename: "scan.pdf"}},
		Expenses: []store.Expense{{ID: "e", Date: "2026-02-06", Gross: "9.00", Supplier: "Laden"}, {ID: "p", Date: "2026-02-06", PaidDate: "2026-02-07", Gross: "5.00", Supplier: "Kiosk"}},
	}
	for _, b := range []store.PaymentBalance{{ID: "a", Direction: "outgoing", Remaining: "30.00"}, {ID: "b", Direction: "outgoing", Remaining: "0.00"}, {ID: "r", Direction: "incoming", Remaining: "30.00"}} {
		b.Currency = "EUR"
		in.Overview.Invoices = append(in.Overview.Invoices, b)
	}
	in.Overview.Payments = []store.Payment{
		{ID: "1", InvoiceID: "a", Direction: "outgoing", BookingID: "k", Amount: "60.00", Currency: "EUR", Date: "2026-02-10"},
		{ID: "2", InvoiceID: "b", Direction: "outgoing", BookingID: "k", Amount: "40.00", Currency: "EUR", Date: "2026-02-10"},
		{ID: "3", InvoiceID: "a", Direction: "outgoing", Amount: "10.00", Currency: "EUR", Date: "2026-02-11", Reason: "bar"},
	}
	got := map[string]JournalEntry{}
	list := buildJournal(in, nil)
	for _, e := range list {
		got[e.Key] = e
	}
	split := got["payment:1"]
	if len(list) != 3 || split.Amount != "100.00" || len(split.Parts) != 2 || split.Number != "RE-1, RE-2" || split.Partner != "Kunde" || split.Text != "auf 2 Rechnungen aufgeteilt" || split.Parts[1].RefID != "b" || split.Parts[1].Amount != "40.00" {
		t.Fatalf("split %+v of %+v", split, list)
	}
	if cash := got["payment:3"]; cash.Amount != "10.00" || len(cash.Parts) != 1 || cash.Text != "bar" {
		t.Fatalf("cash %+v", cash)
	}
	if paid := got["expense:p"]; paid.Amount != "-5.00" || paid.Date != "2026-02-07" {
		t.Fatalf("paid %+v", paid)
	}
}

// The PDF of a received document can fill its expense from its text.
func TestReceivedPDF(t *testing.T) {
	s := receivedService(t)
	pdf := receivedTestPDF(false)
	item, err := s.ImportReceivedInvoice("beleg.pdf", base64.StdEncoding.EncodeToString(pdf))
	if err != nil {
		t.Fatal(err)
	}
	data, err := s.ReceivedPDF(item.Invoice.ID)
	if err != nil || data != base64.StdEncoding.EncodeToString(pdf) {
		t.Fatal(len(data), err)
	}
	if data, err = s.ReceivedPDF("missing"); data != "" || err == nil {
		t.Fatal(data, err)
	}
}

// A booking does not pull an income into a period closed after it was recorded.
func TestABookingMovesNoIncomeIntoAClosedPeriod(t *testing.T) {
	s, _ := reconciliationService(t)
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-02-27;119;EUR;Agentur;;Provision;\n"); err != nil {
		t.Fatal(err)
	}
	open, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Date: "2026-03-02", Partner: "Agentur", Gross: "119", TaxRate: "19", PaidWith: store.PaidBank}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.store.LockPeriod("", "2026-02-28"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	list, err := s.BookingsForIncome(open.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	if _, err = s.AssignBookingToIncome(list[0].ID, open.ID); err == nil || !strings.Contains(err.Error(), "festgeschrieben") {
		t.Fatalf("moved into a closed period: %v", err)
	}
}

func TestAnIncomeFromTheEUNeedsAUsableVATID(t *testing.T) {
	s, _ := reconciliationService(t)
	for id, ok := range map[string]bool{"IE1234567A": true, "ie 1234.567-A": true, "12345678": false, "IE/123456": false, "DE123456789": false, "IE": false, "IE123456": false, "IE12345678": false} {
		x, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Date: "2026-03-02", Partner: "Dublin Ltd", Country: "IE", VATID: id, Gross: "50", TaxRate: store.RateEU, PaidWith: store.PaidBank}})
		if (err == nil) != ok || ok && x.VATID != "IE1234567A" {
			t.Errorf("%s: %q %v", id, x.VATID, err)
		}
	}
}

func TestHomeOfficeDaysReachTheEURAndTheDatevChecklist(t *testing.T) {
	s, _ := reconciliationService(t)
	view, err := s.EUR(2026)
	if err != nil || view.HomeOfficeDays != 0 || eurAmount(view.EUR.Expenses, "163") != "" {
		t.Fatalf("without days: %+v %v", view.EUR.Expenses, err)
	}
	if err := s.SaveHomeOfficeDays(2025, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHomeOfficeDays(2026, 90); err != nil {
		t.Fatal(err)
	}
	view, err = s.EUR(2026)
	if err != nil || view.HomeOfficeDays != 90 || eurAmount(view.EUR.Expenses, "163") != "540.00" {
		t.Fatalf("2026: %d %+v %v", view.HomeOfficeDays, view.EUR.Expenses, err)
	}
	if view2, _ := s.EUR(2025); view2.HomeOfficeDays != 100 || eurAmount(view2.EUR.Expenses, "163") != "600.00" {
		t.Fatalf("each year keeps its days: %+v", view2.EUR.Expenses)
	}
	// 250 days are kept as typed but count for 210.
	if err := s.SaveHomeOfficeDays(2026, 250); err != nil {
		t.Fatal(err)
	}
	if view, _ = s.EUR(2026); view.HomeOfficeDays != 250 || eurAmount(view.EUR.Expenses, "163") != "1260.00" {
		t.Fatalf("limit: %d %+v", view.HomeOfficeDays, view.EUR.Expenses)
	}
	for _, days := range []int{-1, 367} {
		if err := s.SaveHomeOfficeDays(2026, days); err == nil {
			t.Errorf("%d days accepted", days)
		}
	}
	// Zero takes the flat rate away again.
	if err := s.SaveHomeOfficeDays(2026, 0); err != nil {
		t.Fatal(err)
	}
	if view, _ = s.EUR(2026); view.HomeOfficeDays != 0 || eurAmount(view.EUR.Expenses, "163") != "" {
		t.Fatalf("removed: %+v", view.EUR.Expenses)
	}
}

// The flat rate is no payment, so the DATEV export names it for the stack that
// holds 31 December instead of booking it.
func TestHomeOfficeFlatRateIsNamedInTheDatevChecklist(t *testing.T) {
	in := datevCases("SKR03")
	in.HomeOfficeDays = map[string]int{"2026": 90, "2025": 20}
	p := buildDatevExport(in).Preview
	if issue := datevIssue(p, "home_office_flat"); issue != nil {
		t.Fatalf("a stack to March does not hold 31 December: %+v", issue)
	}
	in.To = "2026-12-31"
	issue := datevIssue(buildDatevExport(in).Preview, "home_office_flat")
	if issue == nil || issue.Severity != severityReview || !strings.Contains(issue.Message, "540,00") && !strings.Contains(issue.Message, "540.00") || !strings.Contains(issue.Message, "4287") {
		t.Fatalf("2026: %+v", issue)
	}
	in.From, in.To = "2025-01-01", "2025-12-31"
	if issue = datevIssue(buildDatevExport(in).Preview, "home_office_flat"); issue == nil || !strings.Contains(issue.Message, "4287") {
		t.Fatalf("2025 uses the new accounts: %+v", issue)
	}
	in.HomeOfficeDays = map[string]int{"2024": 10}
	in.From, in.To = "2024-01-01", "2024-12-31"
	if issue = datevIssue(buildDatevExport(in).Preview, "home_office_flat"); issue == nil || !strings.Contains(issue.Message, "4288") {
		t.Fatalf("2024 uses the old accounts: %+v", issue)
	}
}
