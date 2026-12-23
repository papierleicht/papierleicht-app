package service

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// The tax reserve is what the business still has to set aside for the
// Einkommensteuer and, for a trade, the Gewerbesteuer, year by year. A year
// stays in the reserve until the user marks its tax as paid: the assessment
// for last year usually arrives long after January 1, and often together
// with prepayments for the running year.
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
	// The same for the Gewerbesteuer of a trade whose Hebesatz is known;
	// otherwise TradeTax is false and the amounts are zero.
	TradeTax        bool   `json:"tradeTax"`
	TradeTaxAmount  string `json:"tradeTaxAmount"`
	TradeTaxPaid    string `json:"tradeTaxPaid"`
	TradeTaxReserve string `json:"tradeTaxReserve"`
	TradeTaxSettled bool   `json:"tradeTaxSettled"`
}

// incomeTaxEstimate is the Einkommensteuer the reserve aims at for a profit,
// with a label that says how it was found and a note on what went into it.
// trade is the Gewerbesteuer on the same profit, which lowers the estimate
// by tariff (§ 35 EStG).
type incomeTaxEstimate func(year int, profit decimal.Decimal, trade taxforms.TradeTaxEstimate) (tax decimal.Decimal, label, note string)

// taxReserves is the reserve of all years that are still open.
type taxReserves struct {
	// Assumed is true while the user has not said how to set aside: the
	// estimate then runs on the tariff without any personal details.
	Assumed bool
	// TradeRateMissing: a trade earns more than the Freibetrag of the
	// Gewerbesteuer, but the Hebesatz is not known.
	TradeRateMissing bool
	// IncomeTax and TradeTax add up the open years. TradeTax is not
	// available without a trade or without its Hebesatz.
	IncomeTax, TradeTax FinanceFigure
	Years               []TaxYearReserve
	// byYear and tradeByYear hold the figures of each year for the tax page.
	byYear, tradeByYear map[int]FinanceFigure
	// grow says by how much the reserves of the running year rise when the
	// profit rises by net.
	grow      func(net decimal.Decimal) (incomeTax, tradeTax decimal.Decimal)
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
		return func(_ int, profit decimal.Decimal, _ taxforms.TradeTaxEstimate) (decimal.Decimal, string, string) {
			return decimal.Max(profit, decimal.Zero).Mul(pct).Div(decimal.NewFromInt(100)).Round(2), pct.String() + " % vom Gewinn", "Gewinn " + euros(profit)
		}, "Dein selbst gewählter Satz auf den Gewinn jedes Jahres, dessen Einkommensteuer noch nicht bezahlt ist, abzüglich der Zahlungen für dieses Jahr (als „Private Steuer“ eingeordnet). Das ist keine Steuerberechnung."
	}
	other, _ := decimal.NewFromString(settings.OtherIncome)
	deductions, _ := decimal.NewFromString(settings.TaxDeductions)
	church, _ := decimal.NewFromString(settings.ChurchTax)
	return func(year int, profit decimal.Decimal, trade taxforms.TradeTaxEstimate) (decimal.Decimal, string, string) {
		e := taxforms.EstimateIncomeTax(taxforms.IncomeTaxInput{Year: year, Profit: profit, OtherIncome: other, Deductions: deductions, Joint: settings.JointAssessment, ChurchRate: church, Trade: trade})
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
		if e.TradeCredit.IsPositive() {
			note += ". Die Gewerbesteuer ist mit " + euros(e.TradeCredit) + " auf die Einkommensteuer angerechnet"
		}
		return e.Total().Round(2), label, note
	}, "Eine Schätzung nach dem Einkommensteuertarif: was der Gewinn jedes Jahres, dessen Steuer noch nicht bezahlt ist, an Einkommensteuer, Solidaritätszuschlag und Kirchensteuer zusätzlich auslöst, abzüglich der Zahlungen für dieses Jahr (als „Private Steuer“ eingeordnet). Sie rechnet mit deinen Angaben zu Veranlagung, weiteren Einkünften und Abzügen und kennt weder Kinderfreibeträge noch außergewöhnliche Belastungen oder Lohnersatzleistungen. Maßgeblich ist dein Steuerbescheid."
}

// euros writes an amount the German way, for notes.
func euros(v decimal.Decimal) string { return taxforms.FormatGerman(money(v), true) + " €" }

// yearShare is one tax of one year in the reserve.
type yearShare struct {
	target, paid, reserve decimal.Decimal
	settled               bool
	figure                FinanceFigure
}

// reserveShare sets what was paid for a year against what the reserve aims
// at. name is the tax in words, id its key and kind the classification of its
// bank bookings.
func reserveShare(in financeInput, name, id, kind string, year int, settled bool, target decimal.Decimal, label, note, explanation string) yearShare {
	paid, _ := taxPaidFor(in, kind, year)
	counted := decimal.Min(decimal.Max(paid, decimal.Zero), target)
	out := yearShare{target: target, paid: paid, reserve: target.Sub(counted), settled: settled}
	out.figure = FinanceFigure{Label: fmt.Sprintf("Rücklage %s %d", name, year), Area: areaLiquidity, Available: true, Explanation: explanation,
		Entries: []FinanceEntry{{Kind: "figure", ID: fmt.Sprintf("%s:%d", id, year), Label: fmt.Sprintf("%s %d: %s", name, year, label), Amount: money(target), Note: note}}}
	if counted.IsPositive() {
		e := FinanceEntry{Kind: "figure", ID: fmt.Sprintf("%sPaid:%d", id, year), Label: fmt.Sprintf("Für %d schon gezahlt", year), Amount: money(counted.Neg())}
		if paid.GreaterThan(counted) {
			e.Note = "gezahlt " + euros(paid) + ", mehr als die Rücklage"
		}
		out.figure.Entries = append(out.figure.Entries, e)
	}
	if settled {
		out.reserve = decimal.Zero
		out.figure.Entries = []FinanceEntry{{Kind: "figure", ID: fmt.Sprintf("%sSettled:%d", id, year), Label: fmt.Sprintf("%s %d ist als bezahlt markiert", name, year), Amount: "0.00"}}
	}
	out.figure.Amount = money(out.reserve)
	return out
}

func taxReserve(in financeInput) taxReserves {
	out := taxReserves{byYear: map[int]FinanceFigure{}, tradeByYear: map[int]FinanceFigure{}, Years: []TaxYearReserve{},
		IncomeTax: FinanceFigure{Label: "Rücklage Einkommensteuer", Area: areaLiquidity, Entries: []FinanceEntry{}, Amount: "0.00"},
		TradeTax:  FinanceFigure{Label: "Rücklage Gewerbesteuer", Area: areaLiquidity, Entries: []FinanceEntry{}, Amount: "0.00"}}
	estimate, explanation := estimator(in.Settings)
	running := yearOf(in.Today)
	kept := fmt.Sprintf(" Ein Jahr bleibt in der Rücklage, bis du seine Steuer unter „Steuern“ als bezahlt markierst; Jahre vor %d gelten als erledigt.", running-reserveYearsBack)
	out.Assumed, out.IncomeTax.Available = in.Settings.ReserveMode == "" && in.Settings.ReservePercent == "", true
	out.IncomeTax.Explanation = explanation + kept
	if out.Assumed {
		out.IncomeTax.Explanation += " Solange du nichts angibst, rechnet die Schätzung mit Einzelveranlagung, ohne weitere Einkünfte, Abzüge und Kirchensteuer."
	}
	// The Gewerbesteuer needs a trade and the Hebesatz of its municipality.
	trade := in.Settings.Activity == "trade"
	rate, _ := decimal.NewFromString(in.Settings.TradeTaxRate)
	out.TradeTax.Available = trade && rate.IsPositive()
	out.TradeTax.Explanation = fmt.Sprintf("Gewerbesteuer auf den Gewinn jedes Jahres, dessen Steuer noch nicht bezahlt ist: der Gewinn laut EÜR, abgerundet auf volle 100 €, abzüglich des Freibetrags von 24.500 €, mal 3,5 %% Steuermesszahl, mal deinem Hebesatz von %s %%, abzüglich der Zahlungen für dieses Jahr (als „Gewerbesteuer“ eingeordnet). Hinzurechnungen, Kürzungen und Verlustvorträge sind nicht enthalten. Maßgeblich ist der Bescheid deiner Gemeinde.", rate.String()) + kept
	tradeOf := func(profit decimal.Decimal) taxforms.TradeTaxEstimate {
		if !out.TradeTax.Available {
			return taxforms.TradeTaxEstimate{}
		}
		return taxforms.EstimateTradeTax(profit, rate)
	}
	incomeTotal, tradeTotal := decimal.Zero, decimal.Zero
	for year := running - reserveYearsBack; year <= running; year++ {
		profit := yearProfit(in, year)
		tradeTax := tradeOf(profit)
		tax, label, note := estimate(year, profit, tradeTax)
		income := reserveShare(in, "Einkommensteuer", "incomeTax", "tax", year, year != running && slices.Contains(in.Settings.IncomeTaxSettled, year), tax, label, note, out.IncomeTax.Explanation)
		y := TaxYearReserve{Year: year, Running: year == running, Profit: money(profit), IncomeTax: money(income.target), IncomeTaxPaid: money(income.paid),
			IncomeTaxReserve: money(income.reserve), IncomeTaxSettled: income.settled, TradeTaxAmount: "0.00", TradeTaxPaid: "0.00", TradeTaxReserve: "0.00"}
		out.byYear[year] = income.figure
		if !income.settled {
			incomeTotal = incomeTotal.Add(income.reserve)
			if income.reserve.IsPositive() || y.Running {
				out.IncomeTax.Entries = append(out.IncomeTax.Entries, income.figure.Entries...)
			}
		}
		var share yearShare
		if out.TradeTax.Available {
			share = reserveShare(in, "Gewerbesteuer", "tradeTax", "tradetax", year, year != running && slices.Contains(in.Settings.TradeTaxSettled, year), tradeTax.Tax,
				rate.String()+" % Hebesatz", "Gewinn "+euros(profit)+": Gewerbeertrag nach Freibetrag "+euros(tradeTax.Base)+", Steuermessbetrag "+euros(tradeTax.Measure), out.TradeTax.Explanation)
			y.TradeTax, y.TradeTaxAmount, y.TradeTaxPaid, y.TradeTaxReserve, y.TradeTaxSettled = true, money(share.target), money(share.paid), money(share.reserve), share.settled
			out.tradeByYear[year] = share.figure
			if !share.settled {
				tradeTotal = tradeTotal.Add(share.reserve)
				if share.reserve.IsPositive() {
					out.TradeTax.Entries = append(out.TradeTax.Entries, share.figure.Entries...)
				}
			}
		} else if trade && profit.GreaterThan(taxforms.TradeTaxAllowance) {
			out.TradeRateMissing = true
		}
		// A year without a profit, a payment or a mark has nothing to show.
		if y.Running || income.settled || share.settled || !profit.IsZero() || !income.paid.IsZero() || !share.paid.IsZero() {
			out.Years = append(out.Years, y)
		}
		if y.Running {
			out.growLabel = label
			out.grow = func(net decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
				laterTrade := tradeOf(profit.Add(net))
				later, _, _ := estimate(year, profit.Add(net), laterTrade)
				return decimal.Max(later.Sub(decimal.Max(tax, income.paid)), decimal.Zero),
					decimal.Max(laterTrade.Tax.Sub(decimal.Max(tradeTax.Tax, share.paid)), decimal.Zero)
			}
		}
	}
	out.IncomeTax.Amount, out.TradeTax.Amount = money(incomeTotal), money(tradeTotal)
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
	profit, _ := decimal.NewFromString(taxforms.BuildEUR(year, in.SmallBusiness, income, vat, tradeTaxRecords(in, year), expenses, assets, homeOfficeFlats(in, year)...).Profit)
	if today, err := time.Parse(time.DateOnly, in.Today); err == nil && today.Year() == year {
		for _, a := range assets {
			profit = profit.Add(a.DepreciationBetween(in.SmallBusiness, first, last)).Sub(a.DepreciationBetween(in.SmallBusiness, first, today))
		}
	}
	return profit
}

// A year named right after the tax in the purpose of a payment, as tax
// offices and municipalities write it: "ESt 2025", "Einkommensteuer-VZ 2026",
// and as the Finanzkassen abbreviate it: "EINK.ST 4VJ.26".
var (
	taxYearNamed = regexp.MustCompile(`(?i)(?:est|steuer|solz|soli|kist|gewst|eink\.?\s?st|gew\.?\s?st|ki\.?\s?st|vz|vorausz\w*|abschlussz\w*|bescheid)\W{0,3}(?:\d\.?\s?(?:vj|quartal|q)\W{0,3})?(20\d\d|\d\d)\b`)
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
		year := m[1]
		if len(year) == 2 {
			year = "20" + year
		}
		if y, ok := plausible(year); ok {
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
		if b.Data.Currency != "EUR" {
			continue
		}
		for _, x := range sharesOf(b, t, kind) {
			// A part of a split booking always names its year.
			if x.TaxYear == 0 {
				x.TaxYear = bookingTaxYear(b, t)
			}
			if x.TaxYear != year {
				continue
			}
			amount := x.Amount.Neg()
			e := FinanceEntry{Kind: "booking", ID: b.ID, Date: b.Data.BookingDate, Label: firstNonEmpty(b.Data.CounterpartyName, b.Data.Description, "Bankumsatz"), Amount: money(amount)}
			notes := []string{}
			if x.Split {
				notes = append(notes, shareNote(x, b))
			}
			switch {
			case amount.IsNegative():
				notes = append(notes, "Erstattung")
			case yearOf(b.Data.BookingDate) != year:
				notes = append(notes, fmt.Sprintf("gezahlt %d", yearOf(b.Data.BookingDate)))
			}
			e.Note = strings.Join(notes, ", ")
			sum, entries = sum.Add(amount), append(entries, e)
		}
	}
	return sum, entries
}

// SetBookingTaxYear says which year a payment classified as Einkommen- or
// Gewerbesteuer is for. Without it the app goes by the purpose of the
// payment and then by the booking date. For Umsatzsteuer it is the year the
// payment counts for in the EÜR; 0 leaves that to the 10-Tage-Regel again.
func (s *InvoiceService) SetBookingTaxYear(bookingID string, year int) error {
	if (year < 2000 || year > 2100) && year != 0 {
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
		if t.Kind == store.TreatmentSplit {
			return errors.New("Bei einem aufgeteilten Umsatz legst du das Steuerjahr je Teil fest.")
		}
		if !store.TaxYearKind(t.Kind) && t.Kind != "vat" {
			break
		}
		if year == 0 && t.Kind != "vat" {
			return errors.New("Wähle ein gültiges Steuerjahr.")
		}
		t.TaxYear = year
		return s.store.SaveBookingTreatment(t)
	}
	return errors.New("Ordne den Bankumsatz zuerst als Steuerzahlung ein.")
}

// SetTaxYearSettled marks the Einkommensteuer ("income") or Gewerbesteuer
// ("trade") of a past year as assessed and paid, or takes the mark back. A
// settled year leaves the reserve.
func (s *InvoiceService) SetTaxYearSettled(tax string, year int, settled bool) error {
	if tax != "income" && tax != "trade" {
		return errors.New("Wähle eine gültige Steuerart.")
	}
	if year < 2000 || year >= time.Now().Year() {
		return errors.New("Als bezahlt markieren lässt sich nur ein abgelaufenes Jahr.")
	}
	settings, err := s.store.FinanceSettings()
	if err != nil {
		return err
	}
	years := &settings.IncomeTaxSettled
	if tax == "trade" {
		years = &settings.TradeTaxSettled
	}
	*years = slices.DeleteFunc(*years, func(y int) bool { return y == year })
	if settled {
		*years = append(*years, year)
		slices.Sort(*years)
	}
	_, err = s.store.SaveFinanceSettings(settings)
	return err
}
