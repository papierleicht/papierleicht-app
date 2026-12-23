package service

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// finanzkasse is a debit of the tax office that collects the Einkommensteuer
// prepayment and the Umsatzsteuer of a month at once.
const finanzkasse = "STEUERNR 123/456/78910 EINK.ST 4VJ.26 2.910,00EUR UMS.ST NOV.26 1.284,57EUR"

func splitTreatment(id string) store.BookingTreatment {
	return store.BookingTreatment{BookingID: id, Kind: store.TreatmentSplit, Parts: []store.TreatmentPart{
		{Kind: "tax", Amount: "2910.00", TaxYear: 2026},
		{Kind: "vat", Amount: "1284.57"},
	}}
}

// Each part of a split booking counts where its kind counts: the Umsatzsteuer
// in the EÜR, the Einkommensteuer against the reserve of its year, and none
// of it twice.
func TestSplitBookingCountsEachPartOnItsOwn(t *testing.T) {
	in := yearInput("2026-12-31")
	in.SmallBusiness = false
	in.Bookings = []PaymentBooking{described("fa", "2026-12-15", -419_457, finanzkasse)}
	in.Treatments = map[string]store.BookingTreatment{"fa": splitTreatment("fa")}

	_, vat, _, _, _ := eurRecordsOf(in, 2026)
	if len(vat) != 1 || !vat[0].Amount.Equal(d("-1284.57")) || vat[0].Entry.Note != "Teil von 4.194,57 €" {
		t.Fatalf("EÜR: %+v", vat)
	}
	if sum, entries := taxPaidFor(in, "tax", 2026); !sum.Equal(d("2910")) || len(entries) != 1 {
		t.Fatalf("Einkommensteuer paid: %s %+v", sum, entries)
	}
	if sum, _ := taxPaidFor(in, "tax", 2025); !sum.IsZero() {
		t.Fatalf("2025 got %s", sum)
	}
	if got := paidAs(in, "vat", "", "").Amount; got != "1284.57" {
		t.Fatalf("Umsatzsteuer paid: %s", got)
	}

	in.From, in.To = "2026-12-01", "2026-12-31"
	r := buildFinanceReport(in)
	if r.Expenses.Amount != "1284.57" {
		t.Fatalf("expenses %s %+v", r.Expenses.Amount, r.Expenses.Entries)
	}
	if r.Other.Amount != "-4194.57" || len(r.Other.Entries) != 2 {
		t.Fatalf("other %s %+v", r.Other.Amount, r.Other.Entries)
	}
	for _, e := range r.Other.Entries {
		if !strings.Contains(e.Note, "Teil von 4.194,57 €") {
			t.Errorf("part without its whole: %+v", e)
		}
	}

	// Classified as Umsatzsteuer as a whole, the Einkommensteuer would lower
	// the profit; that is what the split prevents.
	in.Treatments["fa"] = store.BookingTreatment{BookingID: "fa", Kind: "vat"}
	if got := buildFinanceReport(in).Expenses.Amount; got != "4194.57" {
		t.Fatalf("whole booking as vat: %s", got)
	}
}

// A refund keeps its sign in every part.
func TestSplitRefundIsNegativePayment(t *testing.T) {
	in := yearInput("2026-12-31")
	in.Bookings = []PaymentBooking{described("back", "2026-08-01", 50_000, "Erstattung ESt 2025 und USt")}
	in.Treatments = map[string]store.BookingTreatment{"back": {BookingID: "back", Kind: store.TreatmentSplit, Parts: []store.TreatmentPart{
		{Kind: "tax", Amount: "300.00", TaxYear: 2025},
		{Kind: "vat", Amount: "200.00"},
	}}}
	if sum, entries := taxPaidFor(in, "tax", 2025); !sum.Equal(d("-300")) || !strings.Contains(entries[0].Note, "Erstattung") {
		t.Fatalf("refund: %s %+v", sum, entries)
	}
	_, vat, _, _, _ := eurRecordsOf(in, 2026)
	if len(vat) != 1 || !vat[0].Amount.Equal(d("200")) {
		t.Fatalf("vat refund %+v", vat)
	}
}

func TestSetBookingSplit(t *testing.T) {
	s := selfFilingService(t, "monthly")
	if _, err := s.ImportPaymentCSV("Geschäftskonto", csvHead+
		"2026-12-15;-4194,57;EUR;Finanzkasse Musterstadt;;"+finanzkasse+";\n"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.PaymentBookings()
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	id := rows[0].ID
	part := func(kind, amount string, year int) store.TreatmentPart {
		return store.TreatmentPart{Kind: kind, Amount: amount, TaxYear: year}
	}
	for name, parts := range map[string][]store.TreatmentPart{
		"one part":         {part("vat", "4194.57", 0)},
		"short":            {part("tax", "2910", 2026), part("vat", "1284.56", 0)},
		"too much":         {part("tax", "2910", 2026), part("vat", "1600", 0)},
		"no tax year":      {part("tax", "2910", 0), part("vat", "1284.57", 0)},
		"negative part":    {part("tax", "4260", 2026), part("vat", "-65.43", 0)},
		"three decimals":   {part("tax", "2910.001", 2026), part("vat", "1284.569", 0)},
		"split in a split": {part("split", "2910", 0), part("vat", "1284.57", 0)},
		"unknown kind":     {part("rent", "2910", 0), part("vat", "1284.57", 0)},
	} {
		if err = s.SetBookingSplit(id, parts, ""); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err = s.SetBookingSplit(id, []store.TreatmentPart{part("tax", "2.910", 2026), part("vat", "1284.57", 0)}, ""); err == nil || !strings.Contains(err.Error(), "1.287,48 €") {
		t.Fatalf("the error names the sum: %v", err)
	}
	// An Umsatzsteuer part keeps the EÜR year the user chose (a Lastschrift
	// booked after 10 January); 0 leaves it to the 10-Tage-Regel.
	if err = s.SetBookingSplit(id, []store.TreatmentPart{part("tax", "2910", 2026), part("vat", " 1284.57 ", 2026)}, "Sammelabbuchung"); err != nil {
		t.Fatal(err)
	}
	treatments, err := s.store.BookingTreatments()
	if err != nil || len(treatments) != 1 {
		t.Fatal(treatments, err)
	}
	got := treatments[0]
	if got.Kind != store.TreatmentSplit || got.Note != "Sammelabbuchung" || len(got.Parts) != 2 ||
		got.Parts[0] != part("tax", "2910.00", 2026) || got.Parts[1] != part("vat", "1284.57", 2026) {
		t.Fatalf("saved %+v", got)
	}
	// The year of a split booking belongs to its parts.
	if err = s.SetBookingTaxYear(id, 2025); err == nil {
		t.Fatal("a year for the whole split booking")
	}

	list, err := s.Journal("2026-12-01", "2026-12-31")
	if err != nil || len(list) != 2 {
		t.Fatalf("journal %+v %v", list, err)
	}
	sums := map[string]decimal.Decimal{}
	for _, e := range list {
		if e.Kind != "treatment" || e.BookingID != id || !strings.HasPrefix(e.Text, "Teil von 4.194,57 €") {
			t.Errorf("journal row %+v", e)
		}
		sums[e.Group+" "+e.Category] = d(e.Amount)
	}
	if !sums["out Umsatzsteuer (Finanzamt)"].Equal(d("-1284.57")) || !sums["other Private Steuer"].Equal(d("-2910")) {
		t.Fatalf("journal groups %v", sums)
	}

	// Lifting the classification forgets the parts.
	if err = s.SetBookingTreatment(id, "", "Einordnung aufgehoben"); err != nil {
		t.Fatal(err)
	}
	if treatments, _ = s.store.BookingTreatments(); treatments[0].Kind != "" || treatments[0].Parts != nil {
		t.Fatalf("after lifting %+v", treatments[0])
	}
	if err = s.SetBookingSplit("missing", []store.TreatmentPart{part("tax", "1", 2026), part("vat", "1", 0)}, ""); err == nil {
		t.Fatal("split of a booking that does not exist")
	}
}
