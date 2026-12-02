package service

import (
	"testing"

	"papierleicht.de/core/store"
)

// yearInput is a business with 10,000 € received in each of 2025 and 2026 as a
// small business, so the profit of the EÜR is the money received.
func yearInput(today string) financeInput {
	in := baseInput()
	in.Today, in.SmallBusiness = today, true
	in.From, in.To = today[:4]+"-01-01", today
	in.Settings.ReservePercent = "30"
	in.Incomes = []store.Income{
		{ID: "i25", Kind: store.IncomeOther, Date: "2025-06-30", Partner: "Kunde", Gross: "10000.00", Net: "10000.00", Tax: "0.00", TaxRate: "none"},
		{ID: "i26", Kind: store.IncomeOther, Date: "2026-06-30", Partner: "Kunde", Gross: "10000.00", Net: "10000.00", Tax: "0.00", TaxRate: "none"},
	}
	return in
}

func described(id, date string, cents int64, purpose string) PaymentBooking {
	b := booking(id, date, cents)
	b.Data.CounterpartyName, b.Data.Description = "Finanzamt", purpose
	return b
}

// The reserve for last year stays after January 1, and a payment counts for
// the year it is for.
func TestReserveSurvivesTheTurnOfTheYear(t *testing.T) {
	in := yearInput("2026-12-31")
	if got := buildFinanceReport(in).IncomeTaxReserve.Amount; got != "6000.00" {
		t.Fatalf("end of 2026: %s", got)
	}
	// One day later the year is new and has no profit yet: nothing was paid,
	// so nothing may leave the reserve.
	in = yearInput("2027-01-01")
	r := buildFinanceReport(in)
	if r.IncomeTaxReserve.Amount != "6000.00" || len(r.TaxYears) != 3 {
		t.Fatalf("start of 2027: %s %+v", r.IncomeTaxReserve.Amount, r.TaxYears)
	}
	// Whatever period is shown, the reserve is valued today.
	in.From, in.To = "2027-01-01", "2027-01-31"
	if got := buildFinanceReport(in).IncomeTaxReserve.Amount; got != "6000.00" {
		t.Fatalf("January 2027: %s", got)
	}

	// In March 2027 the assessment for 2025 is paid and the first prepayment
	// for 2027 is due, while 2027 has earned 2,000 € so far.
	in = yearInput("2027-03-20")
	in.Incomes = append(in.Incomes, store.Income{ID: "i27", Kind: store.IncomeOther, Date: "2027-02-10", Partner: "Kunde", Gross: "2000.00", Net: "2000.00", Tax: "0.00", TaxRate: "none"})
	in.Bookings = []PaymentBooking{
		described("back", "2027-03-01", -250_000, "St.-Nr. 12/345/67890 ESt 2025 Abschlusszahlung"),
		described("ahead", "2027-03-10", -40_000, "Einkommensteuer-Vorauszahlung 1. Vj. 2027"),
	}
	in.Treatments = map[string]store.BookingTreatment{"back": {BookingID: "back", Kind: "tax"}, "ahead": {BookingID: "ahead", Kind: "tax"}}
	r = buildFinanceReport(in)
	// 2025: 3,000 − 2,500; 2026: 3,000; 2027: 600 − 400.
	want := map[int]string{2025: "500.00", 2026: "3000.00", 2027: "200.00"}
	for _, y := range r.TaxYears {
		if y.IncomeTaxReserve != want[y.Year] || y.Running != (y.Year == 2027) {
			t.Errorf("%d: %+v, want %s", y.Year, y, want[y.Year])
		}
	}
	if r.IncomeTaxReserve.Amount != "3700.00" {
		t.Fatalf("reserve %s %+v", r.IncomeTaxReserve.Amount, r.IncomeTaxReserve.Entries)
	}
	sum := d("0")
	for _, e := range r.IncomeTaxReserve.Entries {
		sum = sum.Add(d(e.Amount))
	}
	if !sum.Equal(d("3700")) {
		t.Fatalf("entries add up to %s: %+v", sum, r.IncomeTaxReserve.Entries)
	}

	// The user says the payment was for 2026 after all, and that 2025 is paid.
	in.Treatments["back"] = store.BookingTreatment{BookingID: "back", Kind: "tax", TaxYear: 2026}
	in.Settings.IncomeTaxSettled = []int{2025}
	r = buildFinanceReport(in)
	if r.IncomeTaxReserve.Amount != "700.00" || !r.TaxYears[0].IncomeTaxSettled || r.TaxYears[0].IncomeTaxReserve != "0.00" {
		t.Fatalf("after the user's decisions: %s %+v", r.IncomeTaxReserve.Amount, r.TaxYears)
	}
	// A mark on the running year has no effect: its tax cannot be assessed yet.
	in.Settings.IncomeTaxSettled = []int{2025, 2027}
	if got := buildFinanceReport(in).IncomeTaxReserve.Amount; got != "700.00" {
		t.Fatalf("running year marked: %s", got)
	}

	// Three years on, 2025 counts as settled without a mark.
	in = yearInput("2028-02-01")
	r = buildFinanceReport(in)
	if r.IncomeTaxReserve.Amount != "3000.00" || r.TaxYears[0].Year != 2026 {
		t.Fatalf("2028: %s %+v", r.IncomeTaxReserve.Amount, r.TaxYears)
	}
}

// What the open invoices add is measured against the running year only.
func TestPendingTaxFollowsTheRunningYear(t *testing.T) {
	in := yearInput("2027-01-15")
	in.SmallBusiness = false
	in.Issued = []issuedTax{invoice19("a", "RE-1", "2027-01-10")}
	in.Overview = store.PaymentOverview{Invoices: []store.PaymentBalance{{ID: "a", Direction: "outgoing", Number: "RE-1", Currency: "EUR", Remaining: "1190.00"}}}
	r := buildFinanceReport(in)
	// 30 % of the 1,000 € net; the Umsatzsteuer is already open under Soll.
	if r.PendingTax.Amount != "300.00" {
		t.Fatalf("pending %+v", r.PendingTax)
	}
}

func TestBookingTaxYear(t *testing.T) {
	for _, c := range []struct {
		date, purpose string
		chosen, want  int
	}{
		{"2027-03-01", "", 0, 2027},
		{"2027-03-01", "ESt 2025 Abschlusszahlung", 0, 2025},
		{"2027-03-01", "EST-VZ 1.VJ 2027 STNR 12/345/67890", 0, 2027},
		{"2027-03-01", "Einkommensteuer 2026, SolZ 2026", 0, 2026},
		{"2026-12-28", "Gewerbesteuer-Vorauszahlung 2027", 0, 2027},
		// A date in the purpose is no tax year when another year is named too.
		{"2027-03-01", "Bescheid vom 15.02.2027 fuer 2025", 0, 2027},
		// A number that only looks like a year is out of range.
		{"2027-03-01", "Kassenzeichen 2099 4711", 0, 2027},
		{"2027-03-01", "ESt 2025", 2026, 2026},
	} {
		b := described("b", c.date, -100, c.purpose)
		if got := bookingTaxYear(b, store.BookingTreatment{Kind: "tax", TaxYear: c.chosen}); got != c.want {
			t.Errorf("%q booked %s: %d, want %d", c.purpose, c.date, got, c.want)
		}
	}
}

func TestSettleTaxYearAndChooseThePaymentYear(t *testing.T) {
	s := selfFilingService(t, "quarterly")
	if _, err := s.ImportPaymentCSV("Geschäftskonto", "Buchungstag;Betrag;Währung;Name;IBAN;Verwendungszweck;Referenz\n"+
		"2026-03-01;-500;EUR;Finanzamt;;ESt Abschlusszahlung;\n"+
		"2026-03-02;-20;EUR;Ich;;Privat;\n"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.PaymentBookings()
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	by := map[string]string{}
	for _, b := range rows {
		by[b.Data.CounterpartyName] = b.ID
	}
	// Only a tax payment has a tax year.
	if err = s.SetBookingTaxYear(by["Finanzamt"], 2025); err == nil {
		t.Fatal("a year for a booking that is not classified")
	}
	if err = s.SetBookingTreatment(by["Ich"], "private", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTaxYear(by["Ich"], 2025); err == nil {
		t.Fatal("a year for a private payment")
	}
	if err = s.SetBookingTreatment(by["Finanzamt"], "tax", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTaxYear(by["Finanzamt"], 2025); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTaxYear(by["Finanzamt"], 1999); err == nil {
		t.Fatal("accepted the year 1999")
	}
	treatments, err := s.store.BookingTreatments()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range treatments {
		if want := map[string]int{by["Finanzamt"]: 2025, by["Ich"]: 0}[x.BookingID]; x.TaxYear != want {
			t.Fatalf("%+v, want year %d", x, want)
		}
	}
	// Classifying it as something else forgets the year.
	if err = s.SetBookingTreatment(by["Finanzamt"], "private", ""); err != nil {
		t.Fatal(err)
	}
	if treatments, _ = s.store.BookingTreatments(); treatments[0].TaxYear != 0 || treatments[1].TaxYear != 0 {
		t.Fatalf("year kept: %+v", treatments)
	}

	if err = s.SetTaxYearSettled("income", 2025, true); err != nil {
		t.Fatal(err)
	}
	if err = s.SetTaxYearSettled("income", 2024, true); err != nil {
		t.Fatal(err)
	}
	if err = s.SetTaxYearSettled("income", 2025, true); err != nil {
		t.Fatal(err)
	}
	settings, err := s.FinanceSettings()
	if err != nil || len(settings.IncomeTaxSettled) != 2 || settings.IncomeTaxSettled[0] != 2024 || settings.VATPeriod != "quarterly" {
		t.Fatalf("settled %+v %v", settings, err)
	}
	if err = s.SetTaxYearSettled("income", 2025, false); err != nil {
		t.Fatal(err)
	}
	if settings, _ = s.FinanceSettings(); len(settings.IncomeTaxSettled) != 1 || settings.IncomeTaxSettled[0] != 2024 {
		t.Fatalf("after taking the mark back: %+v", settings.IncomeTaxSettled)
	}
	if err = s.SetTaxYearSettled("income", 2100, true); err == nil {
		t.Fatal("a year that is not over can not be settled")
	}
	if err = s.SetTaxYearSettled("lohn", 2025, true); err == nil {
		t.Fatal("accepted an unknown tax")
	}
}
