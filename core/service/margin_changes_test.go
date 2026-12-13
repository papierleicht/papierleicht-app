package service

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// marginModuleService sells used cars under § 25a; a module reports the later
// changes of purchase prices that changes returns.
func marginModuleService(t *testing.T, basis string, changes func() ([]extension.MarginChange, error)) *InvoiceService {
	t.Helper()
	var modules []extension.Extension
	if changes != nil {
		modules = append(modules, extension.Extension{ID: "handel", Name: "Handel", Migrations: []extension.Migration{{Version: 1, Up: func(tx *sql.Tx) error {
			_, err := tx.Exec("CREATE TABLE ext_handel_skonto (id TEXT PRIMARY KEY)")
			return err
		}}}, Hooks: extension.Hooks{
			MarginChanges: func(extension.Querier) ([]extension.MarginChange, error) { return changes() },
		}})
	}
	s, err := NewInvoiceService(t.TempDir(), modules...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	t.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", t.TempDir())
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: basis, VATPeriod: "monthly"}); err != nil {
		t.Fatal(err)
	}
	return s
}

// kz81 sums the margins of the Voranmeldungen of the year and returns the
// entries that change only the margin.
func kz81(t *testing.T, s *InvoiceService) (decimal.Decimal, []string) {
	t.Helper()
	view, err := s.VATYear(2026)
	if err != nil {
		t.Fatal(err)
	}
	sum, notes := decimal.Zero, []string{}
	for _, f := range view.Return.Fields {
		if f.Kz != "81" {
			continue
		}
		for _, e := range f.Entries {
			sum = sum.Add(d(e.Amount))
			if e.Note == "Berichtigung der Marge" {
				notes = append(notes, e.Date+" "+e.Amount)
			}
		}
	}
	return sum, notes
}

// A module reports that the dealer paid less for a car he had already sold:
// the margin rises on the day of the change, the invoice stays as it is.
func TestAModuleRaisesTheMarginAfterTheSale(t *testing.T) {
	var car string
	report := func() ([]extension.MarginChange, error) {
		return []extension.MarginChange{{ID: "s1", InvoiceID: car, LineID: "car", Date: "2026-11-10", PurchaseCut: "200.00", Label: "Skonto beim Ankauf"}}, nil
	}
	s := marginModuleService(t, "soll", report)
	car = sellCar(t, s, "RE-25A-1", "12000", "8000")
	payCar(t, s, car, "12000.00", "2026-10-01")

	// Margin 4,000 at the sale (3,361.34), 4,200 after the Skonto
	// (3,529.41): November takes the 168.07.
	sum, notes := kz81(t, s)
	if sum.StringFixed(2) != "3529.41" || len(notes) != 1 || notes[0] != "2026-11-10 168.07" {
		t.Fatalf("Kz 81: %s, corrections %v", sum.StringFixed(2), notes)
	}
	in, err := s.loadFinanceInput("2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if r := buildFinanceReport(in); !d(r.OutputTax.Amount).Equal(d("31.93")) {
		t.Fatalf("November output tax %s", r.OutputTax.Amount)
	}
	if net, tax := eurLines(t, s); net != "11329.41" || tax != "670.59" {
		t.Fatalf("EÜR: Zeile 15 %s, Zeile 17 %s; want 11329.41, 670.59", net, tax)
	}
}

// Under Ist a change of the purchase price and a Skonto on the sale meet:
// each starts from the margin the earlier one left, and the year taxes the
// margin of what was received for what was paid.
func TestAPurchaseChangeAndASkontoMeetUnderIst(t *testing.T) {
	var car string
	report := func() ([]extension.MarginChange, error) {
		return []extension.MarginChange{{ID: "s1", InvoiceID: car, LineID: "car", Date: "2026-10-01", PurchaseCut: "200.00"}}, nil
	}
	s := marginModuleService(t, "ist", report)
	car = sellCar(t, s, "RE-25A-1", "12000", "8000")
	payCar(t, s, car, "11760.00", "2026-10-02")
	if _, err := s.RecordAdjustment("outgoing", model.PaymentDiscount, car, "240.00", "2026-10-03", "Skonto"); err != nil {
		t.Fatal(err)
	}
	// 11,760 − 7,800 = 3,960: 3,327.73 + 632.27.
	if sum, _ := kz81(t, s); sum.StringFixed(2) != "3327.73" {
		t.Fatalf("Kz 81: %s, want 3327.73", sum.StringFixed(2))
	}
	if net, tax := eurLines(t, s); net != "11127.73" || tax != "632.27" {
		t.Fatalf("EÜR: Zeile 15 %s, Zeile 17 %s; want 11127.73, 632.27", net, tax)
	}
}

// What a module cannot report is named; what it can report still counts,
// and a purchase price never falls below zero.
func TestUnreadableMarginChangesAreNamed(t *testing.T) {
	var car string
	fail := false
	report := func() ([]extension.MarginChange, error) {
		if fail {
			return nil, errors.New("kaputt")
		}
		return []extension.MarginChange{
			{ID: "bad", InvoiceID: car, LineID: "car", Date: "10.11.2026", PurchaseCut: "50"},
			{ID: "all", InvoiceID: car, LineID: "car", Date: "2026-11-10", PurchaseCut: "9000"},
		}, nil
	}
	s := marginModuleService(t, "soll", report)
	car = sellCar(t, s, "RE-25A-1", "12000", "8000")
	issues := func() []string {
		t.Helper()
		view, err := s.VATYear(2026)
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, i := range view.Return.Issues {
			codes = append(codes, i.Code)
		}
		return codes
	}
	// The whole sale price is margin once the car cost nothing: 10,084.03.
	if sum, _ := kz81(t, s); sum.StringFixed(2) != "10084.03" {
		t.Fatalf("Kz 81: %s, want 10084.03", sum.StringFixed(2))
	}
	if got := issues(); !contains(got, "margin_change_unavailable") {
		t.Fatalf("issues %v", got)
	}
	fail = true
	if sum, _ := kz81(t, s); sum.StringFixed(2) != "3361.34" {
		t.Fatalf("failed module: Kz 81 %s, want the invoice's 3361.34", sum.StringFixed(2))
	}
	if got := issues(); !contains(got, "margin_change_unavailable") {
		t.Fatalf("failed module: issues %v", got)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
