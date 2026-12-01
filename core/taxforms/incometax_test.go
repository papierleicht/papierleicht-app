package taxforms

import (
	"testing"

	"github.com/shopspring/decimal"
)

// The zones of § 32a EStG join without a jump: a transcription error in one
// of the constants would show here.
func TestIncomeTaxTariffIsContinuous(t *testing.T) {
	for _, tf := range tariffs {
		if got := incomeTax(tf, decimal.NewFromInt(tf.basic)); !got.IsZero() {
			t.Errorf("%d: tax at the Grundfreibetrag %s", tf.year, got)
		}
		for _, edge := range []int64{tf.basic, tf.zone2, tf.zone3, tf.zone4} {
			below, above := incomeTax(tf, decimal.NewFromInt(edge)), incomeTax(tf, decimal.NewFromInt(edge+1))
			if step := above.Sub(below); step.IsNegative() || step.GreaterThan(decimal.NewFromInt(1)) {
				t.Errorf("%d: jump of %s € at %d €", tf.year, step, edge)
			}
		}
	}
}

func TestIncomeTaxByTariff(t *testing.T) {
	for _, c := range []struct {
		year    int
		taxable string
		joint   bool
		want    string
	}{
		{2026, "12348", false, "0"},
		{2026, "12349.99", false, "0"},
		// y = 0.2652: (914.51 · 0.2652 + 1400) · 0.2652 = 435.59
		{2026, "15000", false, "435"},
		// z = 2.2201: (173.10 · 2.2201 + 2397) · 2.2201 + 1034.87 = 7209.64
		{2026, "40000", false, "7209"},
		// 0.42 · 100000 − 11135.63
		{2026, "100000", false, "30864"},
		// 0.45 · 300000 − 19470.38
		{2026, "300000", false, "115529"},
		// Splitting: twice the tax on half.
		{2026, "80000", true, "14418"},
		{2026, "24696", true, "0"},
		// z = 2.2557: (176.64 · 2.2557 + 2397) · 2.2557 + 1015.13 = 7320.81
		{2025, "40000", false, "7320"},
		// z = 2.2995: (181.19 · 2.2995 + 2397) · 2.2995 + 991.21 = 7461.17
		{2024, "40000", false, "7461"},
		// Years without a tariff of their own use the nearest one.
		{2027, "40000", false, "7209"},
		{2023, "40000", false, "7461"},
	} {
		if got := IncomeTax(c.year, d(c.taxable), c.joint); !got.Equal(d(c.want)) {
			t.Errorf("%d, %s €, joint %v: %s, want %s", c.year, c.taxable, c.joint, got, c.want)
		}
	}
	if TariffYear(2030) != 2026 || TariffYear(2025) != 2025 || TariffYear(2020) != 2024 {
		t.Error("tariff years")
	}
}

func TestSolidaritySurcharge(t *testing.T) {
	for _, c := range []struct {
		year  int
		tax   string
		joint bool
		want  string
	}{
		{2026, "20350", false, "0"},
		// Milderungszone: 11.9 % of what exceeds the Freigrenze.
		{2026, "21350", false, "119"},
		// From there on 5.5 % of the tax.
		{2026, "60000", false, "3300"},
		{2026, "40700", true, "0"},
		{2026, "41700", true, "119"},
		{2025, "20350", false, "47.6"},
		{2024, "19950", false, "216.58"},
	} {
		if got := SolidaritySurcharge(c.year, d(c.tax), c.joint); !got.Equal(d(c.want)) {
			t.Errorf("%d, %s €, joint %v: %s, want %s", c.year, c.tax, c.joint, got, c.want)
		}
	}
}

func TestEstimateIncomeTaxOnProfit(t *testing.T) {
	// Self-employed only: the whole tax on profit less deductions.
	e := EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("48000"), Deductions: d("8000"), ChurchRate: d("9")})
	if !e.Taxable.Equal(d("40000")) || !e.IncomeTax.Equal(d("7209")) || !e.Solidarity.IsZero() || !e.Church.Equal(d("648.81")) || !e.Total().Equal(d("7857.81")) {
		t.Fatalf("self-employed %+v", e)
	}
	// Beside a job the profit sits on top of the wages, which are taxed
	// already: 100,000 € less 60,000 € of wages after their own deductions.
	side := EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("40000"), OtherIncome: d("60000")})
	if want := IncomeTax(2026, d("100000"), false).Sub(IncomeTax(2026, d("60000"), false)); !side.IncomeTax.Equal(want) || !side.IncomeTax.GreaterThan(e.IncomeTax) {
		t.Fatalf("beside a job %+v, want %s", side, want)
	}
	// 30,864 € of tax is above the Freigrenze, the tax on the wages is not.
	if !side.Solidarity.Equal(SolidaritySurcharge(2026, d("30864"), false)) || !side.Solidarity.IsPositive() {
		t.Fatalf("solidarity %+v", side)
	}
	// A loss or a profit below the deductions adds nothing.
	for _, in := range []IncomeTaxInput{
		{Year: 2026, Profit: d("-5000"), OtherIncome: d("60000")},
		{Year: 2026, Profit: d("9000"), Deductions: d("10000")},
		{Year: 2026},
	} {
		if got := EstimateIncomeTax(in); !got.Total().IsZero() {
			t.Errorf("%+v adds %s", in, got.Total())
		}
	}
	// Splitting lowers the tax on the same profit.
	joint := EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("48000"), Deductions: d("8000"), Joint: true})
	if !joint.IncomeTax.Equal(IncomeTax(2026, d("40000"), true)) || !joint.IncomeTax.LessThan(e.IncomeTax) {
		t.Fatalf("joint %+v", joint)
	}
}

func TestEstimateTradeTax(t *testing.T) {
	for _, c := range []struct{ profit, rate, base, measure, tax string }{
		{"24500", "400", "0", "0", "0"},
		{"24599.99", "400", "0", "0", "0"},
		// 100,550 € round down to 100,500 €, less 24,500 €: 76,000 € · 3.5 %.
		{"100550", "400", "76000", "2660", "10640"},
		// 30,000 − 24,500 = 5,500 € · 3.5 % = 192.50 €, rounded down.
		{"30000", "380", "5500", "192", "729.6"},
		{"-5000", "400", "0", "0", "0"},
	} {
		e := EstimateTradeTax(d(c.profit), d(c.rate))
		if !e.Base.Equal(d(c.base)) || !e.Measure.Equal(d(c.measure)) || !e.Tax.Equal(d(c.tax)) {
			t.Errorf("profit %s at %s %%: %+v", c.profit, c.rate, e)
		}
	}
}

// § 35 EStG takes the Gewerbesteuer off the Einkommensteuer, up to four
// times the Steuermessbetrag.
func TestTradeTaxLowersTheIncomeTax(t *testing.T) {
	plain := EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("100550"), ChurchRate: d("9")})
	// At a Hebesatz of 400 % the credit of 4 × 2,660 € covers the whole tax.
	at400 := EstimateTradeTax(d("100550"), d("400"))
	e := EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("100550"), ChurchRate: d("9"), Trade: at400})
	if !e.TradeCredit.Equal(d("10640")) || !e.IncomeTax.Equal(plain.IncomeTax.Sub(d("10640"))) {
		t.Fatalf("at 400 %%: %+v, plain %+v", e, plain)
	}
	// The Kirchensteuer ignores the credit, the Solidaritätszuschlag follows it.
	if !e.Church.Equal(plain.Church) || !e.Solidarity.LessThan(plain.Solidarity) {
		t.Fatalf("surcharges %+v, plain %+v", e, plain)
	}
	// Above 400 % the credit stops at four times the Steuermessbetrag, so a
	// part of the Gewerbesteuer stays a burden.
	at500 := EstimateTradeTax(d("100550"), d("500"))
	if e = EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("100550"), Trade: at500}); !e.TradeCredit.Equal(d("10640")) || !at500.Tax.Equal(d("13300")) {
		t.Fatalf("at 500 %%: %+v %+v", e, at500)
	}
	// Below 400 % it stops at the Gewerbesteuer actually due.
	at300 := EstimateTradeTax(d("100550"), d("300"))
	if e = EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("100550"), Trade: at300}); !e.TradeCredit.Equal(d("7980")) {
		t.Fatalf("at 300 %%: %+v", e)
	}
	// With little Einkommensteuer it stops at the tax that falls on the profit.
	low := EstimateTradeTax(d("30000"), d("400"))
	e = EstimateIncomeTax(IncomeTaxInput{Year: 2026, Profit: d("30000"), Deductions: d("15000"), Trade: low})
	if want := IncomeTax(2026, d("15000"), false); !e.TradeCredit.Equal(want) || !e.IncomeTax.IsZero() {
		t.Fatalf("limited by the tax: %+v, tax %s", e, want)
	}
}
