package service

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// The tax reserve is what the business still has to set aside for the
// Einkommensteuer, year by year. A year stays in the reserve until the user
// marks its tax as paid: the assessment for last year usually arrives long
// after January 1, and often together with prepayments for the running year.
// Payments count for the year they are for, not for the year they left the
// account, so a late payment for last year does not lower this year's reserve.

// reserveYearsBack is how many earlier years stay in the reserve until they
// are marked as paid. Returns are due in the year after and assessed up to a
// year later; what lies further back counts as settled.
const reserveYearsBack = 2

// TaxYearReserve is the reserve of one calendar year.
type TaxYearReserve struct {
	Year int `json:"year"`
	// Running marks the year that is not over; it cannot be settled yet.
	Running bool `json:"running"`
	// Profit is the profit of the prepared Anlage EÜR, in the running year
	// with the depreciation up to the running month.
	Profit string `json:"profit"`
	// IncomeTax is the amount the reserve aims at, IncomeTaxPaid what was
	// paid for the year and IncomeTaxReserve what is still set aside.
	IncomeTax        string `json:"incomeTax"`
	IncomeTaxPaid    string `json:"incomeTaxPaid"`
	IncomeTaxReserve string `json:"incomeTaxReserve"`
	// IncomeTaxSettled: the user marked the tax of the year as paid.
	IncomeTaxSettled bool `json:"incomeTaxSettled"`
}

// incomeTaxEstimate is the Einkommensteuer the reserve aims at for a profit,
// with a label that says how it was found and a note on what went into it.
type incomeTaxEstimate func(year int, profit decimal.Decimal) (tax decimal.Decimal, label, note string)

// taxReserves is the reserve of all years that are still open.
type taxReserves struct {
	// Assumed is true while the user has not said how to set aside: the
	// estimate then runs on the tariff without any personal details.
	Assumed   bool
	IncomeTax FinanceFigure
	Years     []TaxYearReserve
	// byYear holds the figure of each year for the tax page.
	byYear map[int]FinanceFigure
	// grow says by how much the reserve of the running year rises when the
	// profit rises by net; nil without a configured reserve.
	grow      func(net decimal.Decimal) decimal.Decimal
	growLabel string
}

func (r taxReserves) year(year int) (TaxYearReserve, bool) {
	for _, y := range r.Years {
		if y.Year == year {
			return y, true
		}
	}
	return TaxYearReserve{}, false
}

// estimator returns how the Einkommensteuer is set aside: the user's flat
// share of the profit, or an estimate by the tariff with the user's details.
func estimator(settings store.FinanceSettings) (estimate incomeTaxEstimate, explanation string) {
	if settings.ReserveBy() == store.ReserveByPercent {
		pct, _ := decimal.NewFromString(settings.ReservePercent)
		return func(_ int, profit decimal.Decimal) (decimal.Decimal, string, string) {
			return decimal.Max(profit, decimal.Zero).Mul(pct).Div(decimal.NewFromInt(100)).Round(2), pct.String() + " % vom Gewinn", "Gewinn " + euros(profit)
		}, "Dein selbst gewählter Satz auf den Gewinn jedes Jahres, dessen Einkommensteuer noch nicht bezahlt ist, abzüglich der Zahlungen für dieses Jahr (als „Private Steuer“ eingeordnet). Das ist keine Steuerberechnung."
	}
	other, _ := decimal.NewFromString(settings.OtherIncome)
	deductions, _ := decimal.NewFromString(settings.TaxDeductions)
	church, _ := decimal.NewFromString(settings.ChurchTax)
	return func(year int, profit decimal.Decimal) (decimal.Decimal, string, string) {
		e := taxforms.EstimateIncomeTax(taxforms.IncomeTaxInput{Year: year, Profit: profit, OtherIncome: other, Deductions: deductions, Joint: settings.JointAssessment, ChurchRate: church})
		label := "Schätzung nach Tarif"
		if used := taxforms.TariffYear(year); used != year {
			label = fmt.Sprintf("Schätzung nach Tarif %d", used)
		}
		note := "Gewinn " + euros(profit)
		if !other.IsZero() {
			note += ", weitere Einkünfte " + euros(other)
		}
		if !deductions.IsZero() {
			note += ", Abzüge " + euros(deductions)
		}
		note += ": zu versteuern " + euros(e.Taxable)
		if settings.JointAssessment {
			note += " mit Splitting"
		}
		if e.Total().IsPositive() {
			note += ". Einkommensteuer " + euros(e.IncomeTax)
			if e.Solidarity.IsPositive() {
				note += ", Solidaritätszuschlag " + euros(e.Solidarity)
			}
			if e.Church.IsPositive() {
				note += ", Kirchensteuer " + euros(e.Church)
			}
		}
		return e.Total().Round(2), label, note
	}, "Eine Schätzung nach dem Einkommensteuertarif (§ 32a EStG): was der Gewinn jedes Jahres, dessen Steuer noch nicht bezahlt ist, an Einkommensteuer, Solidaritätszuschlag und Kirchensteuer zusätzlich auslöst, abzüglich der Zahlungen für dieses Jahr (als „Private Steuer“ eingeordnet). Sie rechnet mit deinen Angaben zu Veranlagung, weiteren Einkünften und Abzügen und kennt weder Kinderfreibeträge noch außergewöhnliche Belastungen oder Lohnersatzleistungen. Maßgeblich ist dein Steuerbescheid."
}

// euros writes an amount the German way, for notes.
func euros(v decimal.Decimal) string { return taxforms.FormatGerman(money(v), true) + " €" }

func taxReserve(in financeInput) taxReserves {
	out := taxReserves{byYear: map[int]FinanceFigure{}, Years: []TaxYearReserve{},
		IncomeTax: FinanceFigure{Label: "Rücklage Einkommensteuer", Area: areaLiquidity, Entries: []FinanceEntry{}, Amount: "0.00"}}
	estimate, explanation := estimator(in.Settings)
	running := yearOf(in.Today)
	out.Assumed, out.IncomeTax.Available = in.Settings.ReserveMode == "" && in.Settings.ReservePercent == "", true
	out.IncomeTax.Explanation = explanation + fmt.Sprintf(" Ein Jahr bleibt in der Rücklage, bis du seine Steuer unter „Steuern“ als bezahlt markierst; Jahre vor %d gelten als erledigt.", running-reserveYearsBack)
	if out.Assumed {
		out.IncomeTax.Explanation += " Solange du nichts angibst, rechnet die Schätzung mit Einzelveranlagung, ohne weitere Einkünfte, Abzüge und Kirchensteuer."
	}
	total := decimal.Zero
	for year := running - reserveYearsBack; year <= running; year++ {
		profit := yearProfit(in, year)
		tax, label, note := estimate(year, profit)
		paid, _ := taxPaidFor(in, "tax", year)
		counted := decimal.Min(decimal.Max(paid, decimal.Zero), tax)
		y := TaxYearReserve{Year: year, Running: year == running, Profit: money(profit), IncomeTax: money(tax), IncomeTaxPaid: money(paid),
			IncomeTaxReserve: money(tax.Sub(counted)), IncomeTaxSettled: slices.Contains(in.Settings.IncomeTaxSettled, year) && year != running}
		f := FinanceFigure{Label: fmt.Sprintf("Rücklage Einkommensteuer %d", year), Area: areaLiquidity, Available: true, Explanation: out.IncomeTax.Explanation,
			Entries: []FinanceEntry{{Kind: "figure", ID: fmt.Sprintf("incomeTax:%d", year), Label: fmt.Sprintf("Einkommensteuer %d: %s", year, label), Amount: money(tax), Note: note}}}
		if counted.IsPositive() {
			e := FinanceEntry{Kind: "figure", ID: fmt.Sprintf("incomeTaxPaid:%d", year), Label: fmt.Sprintf("Für %d schon gezahlt", year), Amount: money(counted.Neg())}
			if paid.GreaterThan(counted) {
				e.Note = "gezahlt " + euros(paid) + ", mehr als die Rücklage"
			}
			f.Entries = append(f.Entries, e)
		}
		if y.IncomeTaxSettled {
			y.IncomeTaxReserve = "0.00"
			f.Entries = []FinanceEntry{{Kind: "figure", ID: fmt.Sprintf("incomeTaxSettled:%d", year), Label: fmt.Sprintf("Einkommensteuer %d ist als bezahlt markiert", year), Amount: "0.00"}}
		}
		f.Amount = y.IncomeTaxReserve
		out.byYear[year] = f
		// A year without a profit, a payment or a mark has nothing to show.
		if y.Running || y.IncomeTaxSettled || !profit.IsZero() || !paid.IsZero() {
			out.Years = append(out.Years, y)
		}
		if !y.IncomeTaxSettled {
			total = total.Add(amountOf(f))
			if amountOf(f).IsPositive() || y.Running {
				out.IncomeTax.Entries = append(out.IncomeTax.Entries, f.Entries...)
			}
		}
		if y.Running {
			out.growLabel = label
			out.grow = func(net decimal.Decimal) decimal.Decimal {
				later, _, _ := estimate(year, profit.Add(net))
				return decimal.Max(later.Sub(decimal.Max(tax, paid)), decimal.Zero)
			}
		}
	}
	out.IncomeTax.Amount = money(total)
	return out
}

// yearProfit is the profit of the prepared Anlage EÜR for year. In the
// running year the depreciation counts up to the running month only, so the
// reserve follows what was earned so far.
func yearProfit(in financeInput, year int) decimal.Decimal {
	first := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	in.From, in.To = first.Format(time.DateOnly), last.Format(time.DateOnly)
	income, vat, expenses, assets, _ := eurRecordsOf(in, year)
	profit, _ := decimal.NewFromString(taxforms.BuildEUR(year, in.SmallBusiness, income, vat, tradeTaxRecords(in, year), expenses, assets).Profit)
	if today, err := time.Parse(time.DateOnly, in.Today); err == nil && today.Year() == year {
		for _, a := range assets {
			profit = profit.Add(a.DepreciationBetween(in.SmallBusiness, first, last)).Sub(a.DepreciationBetween(in.SmallBusiness, first, today))
		}
	}
	return profit
}

// A year named right after the tax in the purpose of a payment, as tax
// offices and municipalities write it: "ESt 2025", "Einkommensteuer-VZ 2026".
var (
	taxYearNamed = regexp.MustCompile(`(?i)(?:est|steuer|solz|soli|kist|gewst|vz|vorausz\w*|abschlussz\w*|bescheid)\W{0,3}(?:\d\.\s?(?:vj|quartal|q)\W{0,3})?(20\d\d)\b`)
	anyYear      = regexp.MustCompile(`\b20\d\d\b`)
)

// bookingTaxYear is the year a tax payment or refund is for: the year the
// user chose, else a year its purpose names, else the year it was booked.
func bookingTaxYear(b PaymentBooking, t store.BookingTreatment) int {
	if t.TaxYear != 0 {
		return t.TaxYear
	}
	booked := yearOf(b.Data.BookingDate)
	plausible := func(s string) (int, bool) {
		y, _ := strconv.Atoi(s)
		return y, y >= booked-6 && y <= booked+1
	}
	if m := taxYearNamed.FindStringSubmatch(b.Data.Description); m != nil {
		if y, ok := plausible(m[1]); ok {
			return y
		}
	}
	found := 0
	for _, s := range anyYear.FindAllString(b.Data.Description, -1) {
		y, ok := plausible(s)
		if !ok || (found != 0 && found != y) {
			return booked
		}
		found = y
	}
	if found != 0 {
		return found
	}
	return booked
}

// taxPaidFor adds up the bank bookings classified as kind ("tax" or
// "tradetax") that are for year. A payment counts positive, a refund negative.
func taxPaidFor(in financeInput, kind string, year int) (decimal.Decimal, []FinanceEntry) {
	sum := decimal.Zero
	var entries []FinanceEntry
	for _, b := range in.Bookings {
		t := in.Treatments[b.ID]
		if t.Kind != kind || b.Data.Currency != "EUR" || bookingTaxYear(b, t) != year {
			continue
		}
		amount := decimal.NewFromInt(b.Data.Amount).Shift(-2).Neg()
		e := FinanceEntry{Kind: "booking", ID: b.ID, Date: b.Data.BookingDate, Label: firstNonEmpty(b.Data.CounterpartyName, b.Data.Description, "Bankumsatz"), Amount: money(amount)}
		switch {
		case amount.IsNegative():
			e.Note = "Erstattung"
		case yearOf(b.Data.BookingDate) != year:
			e.Note = fmt.Sprintf("gezahlt %d", yearOf(b.Data.BookingDate))
		}
		sum, entries = sum.Add(amount), append(entries, e)
	}
	return sum, entries
}

// SetBookingTaxYear says which year a payment classified as Einkommen- or
// Gewerbesteuer is for. Without it the app goes by the purpose of the
// payment and then by the booking date.
func (s *InvoiceService) SetBookingTaxYear(bookingID string, year int) error {
	if year < 2000 || year > 2100 {
		return errors.New("Wähle ein gültiges Steuerjahr.")
	}
	treatments, err := s.store.BookingTreatments()
	if err != nil {
		return err
	}
	for _, t := range treatments {
		if t.BookingID != bookingID {
			continue
		}
		if t.Kind != "tax" && t.Kind != "tradetax" {
			break
		}
		t.TaxYear = year
		return s.store.SaveBookingTreatment(t)
	}
	return errors.New("Ordne den Umsatz zuerst als Steuerzahlung ein.")
}

// SetTaxYearSettled marks the tax of a past year as assessed and paid, or
// takes the mark back. A settled year leaves the reserve.
func (s *InvoiceService) SetTaxYearSettled(tax string, year int, settled bool) error {
	if tax != "income" {
		return errors.New("Wähle eine gültige Steuerart.")
	}
	if year < 2000 || year >= time.Now().Year() {
		return errors.New("Als bezahlt markieren lässt sich nur ein abgelaufenes Jahr.")
	}
	settings, err := s.store.FinanceSettings()
	if err != nil {
		return err
	}
	settings.IncomeTaxSettled = slices.DeleteFunc(settings.IncomeTaxSettled, func(y int) bool { return y == year })
	if settled {
		settings.IncomeTaxSettled = append(settings.IncomeTaxSettled, year)
		slices.Sort(settings.IncomeTaxSettled)
	}
	_, err = s.store.SaveFinanceSettings(settings)
	return err
}
