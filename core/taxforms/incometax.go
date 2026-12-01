package taxforms

import (
	"github.com/shopspring/decimal"
)

// An estimate of the Einkommensteuer for the reserve. It follows the tariff
// of § 32a EStG and the surcharges on it, and knows of the person only what
// the user states. It is no assessment: Kinderfreibeträge, außergewöhnliche
// Belastungen, the Progressionsvorbehalt and much else stay out.

// tariff is § 32a Abs. 1 EStG for one Veranlagungszeitraum, with the
// Freigrenze of § 3 Abs. 3 Satz 1 Nr. 2 SolZG of that year.
type tariff struct {
	year int
	// The zones end at these incomes; up to basic no tax is due.
	basic, zone2, zone3, zone4 int64
	// (a2·y + 1400)·y, (a3·z + 2397)·z + c3, 0.42·x − c4, 0.45·x − c5.
	a2, a3, c3, c4, c5 decimal.Decimal
	soliFree           decimal.Decimal
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// The tariffs as enacted: 2024 by the Gesetz zur steuerlichen Freistellung
// des Existenzminimums 2024 (BGBl. 2024 I Nr. 386), 2025 and 2026 by the
// Steuerfortentwicklungsgesetz (BGBl. 2024 I Nr. 449). A later year uses the
// last tariff until a new one is enacted, which errs on the cautious side.
var tariffs = []tariff{
	{2024, 11784, 17005, 66760, 277825, dec("954.80"), dec("181.19"), dec("991.21"), dec("10636.31"), dec("18971.06"), dec("18130")},
	{2025, 12096, 17443, 68480, 277825, dec("932.30"), dec("176.64"), dec("1015.13"), dec("10911.92"), dec("19246.67"), dec("19950")},
	{2026, 12348, 17799, 69878, 277825, dec("914.51"), dec("173.10"), dec("1034.87"), dec("11135.63"), dec("19470.38"), dec("20350")},
}

// TariffYear is the year whose tariff applies to year: the year itself where
// its tariff is known, otherwise the nearest known one.
func TariffYear(year int) int { return tariffOf(year).year }

func tariffOf(year int) tariff {
	t := tariffs[0]
	for _, x := range tariffs {
		if x.year <= year {
			t = x
		}
	}
	return t
}

var (
	tenThousand = decimal.NewFromInt(10000)
	two         = decimal.NewFromInt(2)
)

// IncomeTax is the tarifliche Einkommensteuer on a zu versteuerndes
// Einkommen (§ 32a Abs. 1 EStG). With joint it is twice the tax on half of
// it, the Splitting-Verfahren of § 32a Abs. 5 EStG.
func IncomeTax(year int, taxable decimal.Decimal, joint bool) decimal.Decimal {
	x := taxable.Floor()
	if joint {
		return incomeTax(tariffOf(year), x.Div(two).Floor()).Mul(two)
	}
	return incomeTax(tariffOf(year), x)
}

func incomeTax(t tariff, x decimal.Decimal) decimal.Decimal {
	var tax decimal.Decimal
	switch whole := x.IntPart(); {
	case whole <= t.basic:
		return decimal.Zero
	case whole <= t.zone2:
		y := x.Sub(decimal.NewFromInt(t.basic)).Div(tenThousand)
		tax = t.a2.Mul(y).Add(decimal.NewFromInt(1400)).Mul(y)
	case whole <= t.zone3:
		z := x.Sub(decimal.NewFromInt(t.zone2)).Div(tenThousand)
		tax = t.a3.Mul(z).Add(decimal.NewFromInt(2397)).Mul(z).Add(t.c3)
	case whole <= t.zone4:
		tax = x.Mul(dec("0.42")).Sub(t.c4)
	default:
		tax = x.Mul(dec("0.45")).Sub(t.c5)
	}
	return tax.Floor()
}

// SolidaritySurcharge is the Solidaritätszuschlag on an Einkommensteuer:
// nothing up to the Freigrenze (doubled with splitting), then at most 11.9 %
// of what exceeds it, and 5.5 % of the tax at the most (§§ 3 and 4 SolZG).
// Fractions of a cent are dropped.
func SolidaritySurcharge(year int, incomeTax decimal.Decimal, joint bool) decimal.Decimal {
	free := tariffOf(year).soliFree
	if joint {
		free = free.Mul(two)
	}
	if incomeTax.LessThanOrEqual(free) {
		return decimal.Zero
	}
	return decimal.Min(incomeTax.Mul(dec("0.055")), incomeTax.Sub(free).Mul(dec("0.119"))).Truncate(2)
}

// IncomeTaxInput is what the estimate knows. All amounts are for one year.
type IncomeTaxInput struct {
	Year int
	// Profit of the business; a loss is negative.
	Profit decimal.Decimal
	// OtherIncome is what else is taxed, after its own deductions: wages less
	// Werbungskosten, rent, pensions; with Joint the partner's income too.
	OtherIncome decimal.Decimal
	// Deductions are Sonderausgaben such as the contributions to health,
	// care and pension insurance, as the user states them.
	Deductions decimal.Decimal
	// Joint is the Zusammenveranlagung with the Splitting-Verfahren.
	Joint bool
	// ChurchRate is the Kirchensteuer in percent of the Einkommensteuer: 8
	// in Bayern and Baden-Württemberg, 9 elsewhere, zero without.
	ChurchRate decimal.Decimal
	// Trade is the Gewerbesteuer on the profit of a trade; it lowers the
	// Einkommensteuer (§ 35 EStG). Zero for a freelance business.
	Trade TradeTaxEstimate
}

// IncomeTaxEstimate is what the profit adds to the taxes on income.
type IncomeTaxEstimate struct {
	// Taxable is the zu versteuerndes Einkommen with the profit.
	Taxable decimal.Decimal
	// IncomeTax, Solidarity and Church are the shares caused by the profit:
	// the tax with it less the tax without it.
	IncomeTax, Solidarity, Church decimal.Decimal
	// TradeCredit is the Gewerbesteuer taken off the Einkommensteuer
	// (§ 35 EStG); IncomeTax and Solidarity are already lower by it.
	TradeCredit decimal.Decimal
}

// Total is what to set aside.
func (e IncomeTaxEstimate) Total() decimal.Decimal {
	return e.IncomeTax.Add(e.Solidarity).Add(e.Church)
}

// EstimateIncomeTax says what the profit of a business adds to the
// Einkommensteuer and its surcharges: the tax on everything less the tax on
// the other income alone, which the person owes anyway and has usually paid
// already, as wage tax for instance. A loss adds nothing.
//
// The Gewerbesteuer of a trade lowers the Einkommensteuer by four times the
// Steuermessbetrag, at most by the Gewerbesteuer itself and by the share of
// the tax that falls on the profit (§ 35 Abs. 1 EStG). The Solidaritätszuschlag
// follows the lowered tax, the Kirchensteuer does not (§ 51a Abs. 2 Satz 3 EStG).
func EstimateIncomeTax(in IncomeTaxInput) IncomeTaxEstimate {
	taxable := func(income decimal.Decimal) decimal.Decimal {
		return decimal.Max(income.Sub(in.Deductions), decimal.Zero).Floor()
	}
	with, without := taxable(in.OtherIncome.Add(in.Profit)), taxable(in.OtherIncome)
	e := IncomeTaxEstimate{Taxable: with}
	if !with.GreaterThan(without) {
		return e
	}
	taxWith, taxWithout := IncomeTax(in.Year, with, in.Joint), IncomeTax(in.Year, without, in.Joint)
	onProfit := taxWith.Sub(taxWithout)
	if in.Trade.Measure.IsPositive() && in.Profit.IsPositive() {
		// Ermäßigungshöchstbetrag: the trade's share of all positive income.
		limit := taxWith.Mul(in.Profit).Div(in.Profit.Add(decimal.Max(in.OtherIncome, decimal.Zero)))
		e.TradeCredit = decimal.Min(in.Trade.Measure.Mul(decimal.NewFromInt(4)), in.Trade.Tax, limit, onProfit).Truncate(2)
	}
	e.IncomeTax = onProfit.Sub(e.TradeCredit)
	e.Solidarity = decimal.Max(SolidaritySurcharge(in.Year, taxWith.Sub(e.TradeCredit), in.Joint).Sub(SolidaritySurcharge(in.Year, taxWithout, in.Joint)), decimal.Zero)
	e.Church = onProfit.Mul(in.ChurchRate).Div(decimal.NewFromInt(100)).Truncate(2)
	return e
}
