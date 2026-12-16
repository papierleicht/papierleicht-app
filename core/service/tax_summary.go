package service

import (
	"fmt"
	"strings"
	"time"

	"papierleicht.de/core/taxforms"
)

// TaxSummary is the tax page's view of one year by kind of tax: what went to
// the tax office or the municipality, what is still open or set aside, and
// the next prepayment dates. All of it comes from the user's own records and
// settings; what is set aside for Einkommen- and Gewerbesteuer is an estimate.
type TaxSummary struct {
	// Paid figures add up bank bookings classified as such, by booking date;
	// refunds reduce them.
	VATPaid       FinanceFigure `json:"vatPaid"`
	IncomeTaxPaid FinanceFigure `json:"incomeTaxPaid"`
	TradeTaxPaid  FinanceFigure `json:"tradeTaxPaid"`
	// VATOpen is the Umsatzsteuer still owed as of today, IncomeTaxReserve
	// what is set aside for the Einkommensteuer of the year.
	VATOpen          FinanceFigure `json:"vatOpen"`
	IncomeTaxReserve FinanceFigure `json:"incomeTaxReserve"`
	// TradeTaxReserve is what is set aside for the Gewerbesteuer of the
	// year; not available without a trade or its Hebesatz.
	TradeTaxReserve FinanceFigure `json:"tradeTaxReserve"`
	// Reserve is the year in the reserve; nil for a year so far back that it
	// counts as settled.
	Reserve *TaxYearReserve `json:"reserve,omitempty"`
	// Years lists every year still in the reserve, so earlier ones stay in
	// sight while the running year is shown.
	Years []TaxYearReserve `json:"years"`
	// Profit is the EÜR profit of the year, the starting point of the
	// Gewerbeertrag.
	Profit string `json:"profit"`
	// The next dates on which prepayments are due if the tax office set any
	// (§ 37 Abs. 1 EStG, § 19 Abs. 1 GewStG), moved off weekends.
	IncomeTaxNext string `json:"incomeTaxNext"`
	TradeTaxNext  string `json:"tradeTaxNext"`
}

var (
	incomeTaxDates = [][2]int{{3, 10}, {6, 10}, {9, 10}, {12, 10}}
	tradeTaxDates  = [][2]int{{2, 15}, {5, 15}, {8, 15}, {11, 15}}
)

// nextDate is the first of the yearly dates on or after today.
func nextDate(dates [][2]int, today string) string {
	t, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return ""
	}
	for y := t.Year(); y <= t.Year()+1; y++ {
		for _, d := range dates {
			due := taxforms.NextWeekday(time.Date(y, time.Month(d[0]), d[1], 0, 0, 0, 0, time.UTC)).Format(time.DateOnly)
			if due >= today {
				return due
			}
		}
	}
	return ""
}

// paidAs adds up the bank bookings of the period classified as kind, by the
// date they were booked. A payment counts positive, a refund negative.
func paidAs(in financeInput, kind, label, explanation string) FinanceFigure {
	var entries []FinanceEntry
	for _, b := range in.Bookings {
		if b.Data.Currency != "EUR" || !inPeriod(b.Data.BookingDate, in.From, in.To) {
			continue
		}
		for _, x := range sharesOf(b, in.Treatments[b.ID], kind) {
			amount := x.Amount.Neg()
			e := FinanceEntry{Kind: "booking", ID: b.ID, Date: b.Data.BookingDate, Label: firstNonEmpty(b.Data.CounterpartyName, b.Data.Description, "Bankumsatz"), Amount: money(amount), Note: shareNote(x, b)}
			if amount.IsNegative() {
				e.Note = strings.TrimPrefix(e.Note+", Erstattung", ", ")
			}
			entries = append(entries, e)
		}
	}
	return figure(label, areaLiquidity, explanation, entries)
}

// taxSummary reads year out of in, which must cover the whole year.
func taxSummary(in financeInput, year int, profit string) TaxSummary {
	in.From, in.To = fmt.Sprintf("%d-01-01", year), fmt.Sprintf("%d-12-31", year)
	in.PeriodOnly = true
	report := buildFinanceReport(in)
	reserve := taxReserve(in)
	_, incomeTaxPaid := taxPaidFor(in, "tax", year)
	_, tradeTaxPaid := taxPaidFor(in, "tradetax", year)
	s := TaxSummary{
		VATPaid:          paidAs(in, "vat", "Umsatzsteuer gezahlt", "Bankumsätze, die du als „Umsatzsteuer an oder vom Finanzamt“ eingeordnet hast, nach Buchungsdatum. Erstattungen sind abgezogen."),
		IncomeTaxPaid:    figure("Einkommensteuer gezahlt", areaLiquidity, fmt.Sprintf("Bankumsätze, die du als „Private Steuer“ eingeordnet hast und die für %d sind: Vorauszahlungen und Nachzahlungen, Erstattungen abgezogen. Für welches Jahr eine Zahlung ist, legst du beim Einordnen fest.", year), incomeTaxPaid),
		TradeTaxPaid:     figure("Gewerbesteuer gezahlt", areaLiquidity, fmt.Sprintf("Bankumsätze, die du als „Gewerbesteuer“ eingeordnet hast und die für %d sind. Erstattungen sind abgezogen. Für welches Jahr eine Zahlung ist, legst du beim Einordnen fest.", year), tradeTaxPaid),
		TradeTaxReserve:  FinanceFigure{Label: fmt.Sprintf("Rücklage Gewerbesteuer %d", year), Area: areaLiquidity, Amount: "0.00", Entries: []FinanceEntry{}},
		VATOpen:          report.VATReserve,
		IncomeTaxReserve: reserve.IncomeTax,
		Years:            reserve.Years,
		Profit:           profit,
		IncomeTaxNext:    nextDate(incomeTaxDates, in.Today),
		TradeTaxNext:     nextDate(tradeTaxDates, in.Today),
	}
	if f, ok := reserve.tradeByYear[year]; ok {
		s.TradeTaxReserve = f
	}
	if f, ok := reserve.byYear[year]; ok {
		s.IncomeTaxReserve = f
		if y, ok := reserve.year(year); ok {
			s.Reserve = &y
		}
	} else {
		// Too far back to be in the reserve.
		s.IncomeTaxReserve = FinanceFigure{Label: fmt.Sprintf("Rücklage Einkommensteuer %d", year), Area: areaLiquidity, Amount: "0.00", Entries: []FinanceEntry{}}
	}
	return s
}
