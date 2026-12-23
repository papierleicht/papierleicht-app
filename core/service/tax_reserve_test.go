package service

import (
	"strings"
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

// The reserve follows the profit of the EÜR, which the days worked at home lower.
func TestReserveCountsTheHomeOfficeFlatRate(t *testing.T) {
	in := yearInput("2026-12-31")
	in.HomeOfficeDays = map[string]int{"2026": 100}
	// 2025: 3,000; 2026: 30 % of 10,000 − 600.
	if got := buildFinanceReport(in).IncomeTaxReserve.Amount; got != "5820.00" {
		t.Fatalf("reserve with 100 days at home: %s", got)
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
		// The Finanzkassen abbreviate the tax and the year.
		{"2026-12-15", "STEUERNR 123/456/78910 EINK.ST 4VJ.26 2.910,00EUR UMS.ST NOV.26 1.284,57EUR", 0, 2026},
		{"2027-03-10", "EINK.ST 1VJ.27", 0, 2027},
		{"2027-05-02", "EINK.ST 25 NACHZAHLUNG", 0, 2025},
		{"2027-05-02", "GEW.ST 4.VJ.26", 0, 2026},
		// A tax number after the tax is no year.
		{"2027-03-01", "ESt 12/345/67890", 0, 2027},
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
	// An Umsatzsteuer payment keeps the EÜR year the user chose; 0 hands it
	// back to the 10-Tage-Regel.
	if err = s.SetBookingTreatment(by["Finanzamt"], "vat", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTaxYear(by["Finanzamt"], 2025); err != nil {
		t.Fatal(err)
	}
	year := func() int {
		list, _ := s.store.BookingTreatments()
		for _, x := range list {
			if x.BookingID == by["Finanzamt"] {
				return x.TaxYear
			}
		}
		return -1
	}
	if year() != 2025 {
		t.Fatalf("VAT year not kept: %d", year())
	}
	if err = s.SetBookingTaxYear(by["Finanzamt"], 0); err != nil || year() != 0 {
		t.Fatalf("VAT year not reset: %d %v", year(), err)
	}
	if err = s.SetBookingTreatment(by["Finanzamt"], "tax", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.SetBookingTaxYear(by["Finanzamt"], 0); err == nil {
		t.Fatal("a tax payment needs a year")
	}
	if err = s.SetBookingTreatment(by["Finanzamt"], "private", ""); err != nil {
		t.Fatal(err)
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

// Without a flat share the reserve is an estimate by the tariff, so the tax
// pot never holds the Umsatzsteuer alone.
func TestReserveEstimatesByTariff(t *testing.T) {
	in := yearInput("2026-12-31")
	in.Settings.ReservePercent = ""
	in.Incomes = []store.Income{{ID: "i26", Kind: store.IncomeOther, Date: "2026-06-30", Partner: "Kunde", Gross: "48000.00", Net: "48000.00", Tax: "0.00", TaxRate: "none"}}
	r := buildFinanceReport(in)
	// 48,000 € taxed alone: (173.10 · 3.0201 + 2397) · 3.0201 + 1034.87 = 9852.90.
	if !r.IncomeTaxReserve.Available || r.IncomeTaxReserve.Amount != "9852.00" {
		t.Fatalf("default estimate %+v", r.IncomeTaxReserve)
	}
	// The user has not confirmed anything yet, and is told so.
	if !hasIssue(r, "reserve_unconfirmed") || !r.IncomeTaxReserve.Incomplete {
		t.Fatalf("issues %+v", r.Issues)
	}

	// With the user's details: 8,000 € of deductions and 9 % Kirchensteuer.
	in.Settings.ReserveMode, in.Settings.TaxDeductions, in.Settings.ChurchTax = store.ReserveByTariff, "8000.00", "9"
	r = buildFinanceReport(in)
	if r.IncomeTaxReserve.Amount != "7857.81" || hasIssue(r, "reserve_unconfirmed") {
		t.Fatalf("with details %s %+v", r.IncomeTaxReserve.Amount, r.Issues)
	}
	e := r.IncomeTaxReserve.Entries[0]
	if e.Label != "Einkommensteuer 2026: Schätzung nach Tarif" || !strings.Contains(e.Note, "zu versteuern 40.000,00 €") || !strings.Contains(e.Note, "Kirchensteuer 648,81 €") {
		t.Fatalf("entry %+v", e)
	}

	// Beside a job the profit is taxed on top of the wages.
	in.Settings.OtherIncome = "60000.00"
	high := buildFinanceReport(in)
	if d(high.IncomeTaxReserve.Amount).LessThanOrEqual(d(r.IncomeTaxReserve.Amount)) {
		t.Fatalf("on top of wages %s, alone %s", high.IncomeTaxReserve.Amount, r.IncomeTaxReserve.Amount)
	}
	// Splitting lowers it again.
	in.Settings.JointAssessment = true
	if joint := buildFinanceReport(in); !d(joint.IncomeTaxReserve.Amount).LessThan(d(high.IncomeTaxReserve.Amount)) {
		t.Fatalf("joint %s, single %s", joint.IncomeTaxReserve.Amount, high.IncomeTaxReserve.Amount)
	}

	// A flat share that was stored before the estimate existed keeps applying.
	in.Settings = store.FinanceSettings{TaxBasis: "soll", ReservePercent: "30"}
	if r = buildFinanceReport(in); r.IncomeTaxReserve.Amount != "14400.00" || hasIssue(r, "reserve_unconfirmed") {
		t.Fatalf("flat share %s", r.IncomeTaxReserve.Amount)
	}
	// And the user can go back to it by choice.
	in.Settings.ReserveMode = store.ReserveByTariff
	if r = buildFinanceReport(in); r.IncomeTaxReserve.Amount != "9852.00" {
		t.Fatalf("tariff chosen over a stored share %s", r.IncomeTaxReserve.Amount)
	}
}

// The tariff is progressive: what open invoices add is taxed at the top.
func TestPendingTaxByTariffIsMarginal(t *testing.T) {
	in := yearInput("2026-12-31")
	in.SmallBusiness = false
	in.Settings = store.FinanceSettings{TaxBasis: "soll", ReserveMode: store.ReserveByTariff}
	in.Incomes = []store.Income{{ID: "i26", Kind: store.IncomeOther, Date: "2026-06-30", Partner: "Kunde", Gross: "48000.00", Net: "48000.00", Tax: "0.00", TaxRate: "none"}}
	in.Issued = []issuedTax{invoice19("a", "RE-1", "2026-12-10")}
	in.Overview = store.PaymentOverview{Invoices: []store.PaymentBalance{{ID: "a", Direction: "outgoing", Number: "RE-1", Currency: "EUR", Remaining: "1190.00"}}}
	r := buildFinanceReport(in)
	// The tax on 49,000 € less the tax on 48,000 €: 10,198 − 9,852, which is
	// more than the average rate of 20.5 % would give.
	if r.PendingTax.Amount != "346.00" {
		t.Fatalf("pending %+v", r.PendingTax)
	}
}

func TestReserveSettingsValidation(t *testing.T) {
	s := selfFilingService(t, "quarterly")
	for _, bad := range []store.FinanceSettings{
		{TaxBasis: "soll", ReserveMode: "guess"},
		{TaxBasis: "soll", ReserveMode: store.ReserveByPercent},
		{TaxBasis: "soll", OtherIncome: "-5"},
		{TaxBasis: "soll", TaxDeductions: "viel"},
		{TaxBasis: "soll", ChurchTax: "10"},
	} {
		if _, err := s.SaveFinanceSettings(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	saved, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "soll", ReserveMode: store.ReserveByTariff, OtherIncome: "60.000,5", TaxDeductions: "0", ChurchTax: "8", JointAssessment: true})
	if err != nil || saved.OtherIncome != "60000.50" || saved.TaxDeductions != "" || saved.ReserveBy() != store.ReserveByTariff {
		t.Fatalf("saved %+v %v", saved, err)
	}
	if (store.FinanceSettings{ReservePercent: "30"}).ReserveBy() != store.ReserveByPercent || (store.FinanceSettings{}).ReserveBy() != store.ReserveByTariff {
		t.Fatal("default mode")
	}
}

// A trade sets aside for the Gewerbesteuer once the Hebesatz is known, and
// the estimate by tariff takes it off the Einkommensteuer (§ 35 EStG).
func TestTradeTaxReserve(t *testing.T) {
	in := yearInput("2026-12-31")
	in.Settings = store.FinanceSettings{TaxBasis: "soll", ReserveMode: store.ReserveByTariff, Activity: "trade"}
	in.Incomes = []store.Income{
		{ID: "i25", Kind: store.IncomeOther, Date: "2025-06-30", Partner: "Kunde", Gross: "30000.00", Net: "30000.00", Tax: "0.00", TaxRate: "none"},
		{ID: "i26", Kind: store.IncomeOther, Date: "2026-06-30", Partner: "Kunde", Gross: "100550.00", Net: "100550.00", Tax: "0.00", TaxRate: "none"},
	}
	// Without the Hebesatz nothing can be set aside; the overview asks for it.
	r := buildFinanceReport(in)
	plain := r.IncomeTaxReserve.Amount
	if r.TradeTaxReserve.Available || r.TradeTaxReserve.Amount != "0.00" || !hasIssue(r, "trade_tax_rate_missing") {
		t.Fatalf("without a rate %+v %+v", r.TradeTaxReserve, r.Issues)
	}

	in.Settings.TradeTaxRate = "400"
	in.Settings.Balances = []store.AccountBalance{{AccountID: "DE1", Amount: "50000.00", Date: "2026-12-31"}}
	r = buildFinanceReport(in)
	// 2025: (30,000 − 24,500) · 3.5 % = 192 € · 400 % = 768 €.
	// 2026: (100,500 − 24,500) · 3.5 % = 2,660 € · 400 % = 10,640 €.
	if !r.TradeTaxReserve.Available || r.TradeTaxReserve.Amount != "11408.00" || hasIssue(r, "trade_tax_rate_missing") {
		t.Fatalf("trade tax %+v", r.TradeTaxReserve)
	}
	if got := r.TaxYears[len(r.TaxYears)-1]; !got.TradeTax || got.TradeTaxAmount != "10640.00" || got.TradeTaxReserve != "10640.00" {
		t.Fatalf("2026 %+v", got)
	}
	// At 400 % the whole Gewerbesteuer comes off the Einkommensteuer. The
	// Solidaritätszuschlag follows the lowered tax: 31,095 € fall to 20,455 €,
	// just above the Freigrenze, so it sinks from 1,278.66 € to 12.50 €.
	if lowered := d(plain).Sub(d(r.IncomeTaxReserve.Amount)); !lowered.Equal(d("12674.16")) {
		t.Fatalf("income tax reserve %s, without the credit %s", r.IncomeTaxReserve.Amount, plain)
	}
	if !strings.Contains(r.IncomeTaxReserve.Entries[len(r.IncomeTaxReserve.Entries)-1].Note, "auf die Einkommensteuer angerechnet") {
		t.Fatalf("entries %+v", r.IncomeTaxReserve.Entries)
	}
	// "Frei verfügbar" takes both reserves off the balance.
	if want := d("50000").Sub(d(r.IncomeTaxReserve.Amount)).Sub(d("11408")); !d(r.Available.Amount).Equal(want) {
		t.Fatalf("available %s, want %s", r.Available.Amount, want)
	}

	// A prepayment for 2026 and the paid assessment for 2025.
	in.Bookings = []PaymentBooking{described("vz", "2026-11-16", -300_000, "Gewerbesteuer-Vorauszahlung 2026"), described("alt", "2026-09-01", -76_800, "GewSt 2025 Abschluss")}
	in.Treatments = map[string]store.BookingTreatment{"vz": {BookingID: "vz", Kind: "tradetax"}, "alt": {BookingID: "alt", Kind: "tradetax"}}
	if r = buildFinanceReport(in); r.TradeTaxReserve.Amount != "7640.00" {
		t.Fatalf("after payments %+v", r.TradeTaxReserve)
	}
	in.Settings.TradeTaxSettled = []int{2025}
	if r = buildFinanceReport(in); r.TradeTaxReserve.Amount != "7640.00" || !r.TaxYears[0].TradeTaxSettled || r.TaxYears[0].IncomeTaxSettled {
		t.Fatalf("settled %+v %+v", r.TradeTaxReserve, r.TaxYears)
	}

	// The tax page shows the year's share and what was paid for it.
	s := taxSummary(in, 2026, "100550.00")
	if s.TradeTaxPaid.Amount != "3000.00" || !s.TradeTaxReserve.Available || s.TradeTaxReserve.Amount != "7640.00" {
		t.Fatalf("summary %+v %+v", s.TradeTaxPaid, s.TradeTaxReserve)
	}

	// With a flat share the Gewerbesteuer is set aside beside it, unchanged.
	in.Settings.ReserveMode, in.Settings.ReservePercent = store.ReserveByPercent, "30"
	if r = buildFinanceReport(in); r.TradeTaxReserve.Amount != "7640.00" || r.IncomeTaxReserve.Amount != "39165.00" {
		t.Fatalf("flat share %s %s", r.TradeTaxReserve.Amount, r.IncomeTaxReserve.Amount)
	}
	// A freelance business owes none, whatever is stored.
	in.Settings.Activity = "freelance"
	if r = buildFinanceReport(in); r.TradeTaxReserve.Available || hasIssue(r, "trade_tax_rate_missing") {
		t.Fatalf("freelance %+v", r.TradeTaxReserve)
	}
}

func TestTradeTaxSettings(t *testing.T) {
	s := selfFilingService(t, "quarterly")
	for _, bad := range []string{"150", "1200", "abc", "400,123"} {
		if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "soll", TradeTaxRate: bad}); err == nil {
			t.Errorf("accepted the rate %q", bad)
		}
	}
	saved, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "soll", Activity: "trade", TradeTaxRate: " 417,5 %"})
	if err != nil || saved.TradeTaxRate != "417.5" {
		t.Fatalf("saved %+v %v", saved, err)
	}
	if err = s.SetTaxYearSettled("trade", 2025, true); err != nil {
		t.Fatal(err)
	}
	if err = s.SetTaxYearSettled("income", 2024, true); err != nil {
		t.Fatal(err)
	}
	settings, _ := s.FinanceSettings()
	if len(settings.TradeTaxSettled) != 1 || settings.TradeTaxSettled[0] != 2025 || len(settings.IncomeTaxSettled) != 1 || settings.TradeTaxRate != "417.5" {
		t.Fatalf("settings %+v", settings)
	}
	if err = s.SetTaxYearSettled("trade", 2025, false); err != nil {
		t.Fatal(err)
	}
	if settings, _ = s.FinanceSettings(); len(settings.TradeTaxSettled) != 0 || len(settings.IncomeTaxSettled) != 1 {
		t.Fatalf("after taking it back %+v", settings)
	}
}
