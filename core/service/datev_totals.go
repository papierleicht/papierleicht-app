package service

import (
	"sort"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/datev"
	"papierleicht.de/core/taxforms"
)

// DatevAccountTotal is one line of the account totals: what the bookings of
// the file add up to on one account once DATEV has imported them. Person
// accounts are summed into one line for debtors and one for creditors.
type DatevAccountTotal struct {
	// Account is the account number; for person accounts the first and the
	// last number used, as "10000" or "10000–10004".
	Account string `json:"account"`
	Label   string `json:"label"`
	// Kind is "ledger", "tax", "debtor" or "creditor".
	Kind string `json:"kind"`
	// Count is the number of person accounts in a debtor or creditor line.
	Count  int    `json:"count"`
	Debit  string `json:"debit"`
	Credit string `json:"credit"`
	// Balance is the difference as a positive amount, Side "S" for debit,
	// "H" for credit and empty when both sides are equal.
	Balance string `json:"balance"`
	Side    string `json:"side"`
}

type DatevTotals struct {
	Accounts []DatevAccountTotal `json:"accounts"`
	Debit    string              `json:"debit"`
	Credit   string              `json:"credit"`
	Notes    []string            `json:"notes"`
}

var revenueLabels = []struct {
	label   string
	account func(datev.RevenueAccounts) string
}{
	{"Erlöse 19 % USt", func(r datev.RevenueAccounts) string { return r.Standard19 }},
	{"Erlöse 7 % USt", func(r datev.RevenueAccounts) string { return r.Reduced7 }},
	{"Erlöse 0 % (Nullsteuersatz)", func(r datev.RevenueAccounts) string { return r.ZeroRated }},
	{"Steuerfreie Umsätze (§ 4 Nr. 8 ff.)", func(r datev.RevenueAccounts) string { return r.Exempt }},
	{"Ausfuhrlieferungen", func(r datev.RevenueAccounts) string { return r.Export }},
	{"Innergemeinschaftliche Lieferungen", func(r datev.RevenueAccounts) string { return r.IntraCommunity }},
	{"§ 13b, Empfänger im Inland", func(r datev.RevenueAccounts) string { return r.ReverseCharge }},
	{"§ 13b, Empfänger im übrigen EU-Gebiet", func(r datev.RevenueAccounts) string { return r.ReverseChargeEU }},
	{"Nicht steuerbare Umsätze", func(r datev.RevenueAccounts) string { return r.OutOfScope }},
	{"Kleinunternehmer (§ 19)", func(r datev.RevenueAccounts) string { return r.SmallBusiness }},
	{"Differenzbesteuerung (§ 25a)", func(r datev.RevenueAccounts) string { return r.Margin }},
}

// datevAccountLabels names each account of the settings by what the export
// books to it. An account used for several purposes gets all their names.
func datevAccountLabels(in datevInput) map[string]string {
	set := in.Settings
	a := set.Accounts
	labels := map[string][]string{}
	name := func(account, label string) {
		if account = strings.TrimSpace(account); account == "" {
			return
		}
		for _, v := range labels[account] {
			if v == label {
				return
			}
		}
		labels[account] = append(labels[account], label)
	}
	for _, r := range revenueLabels {
		name(r.account(a.Revenue), r.label)
	}
	for _, c := range taxforms.Categories {
		name(datev.CategoryAccount(a, set.Chart, set.AccountLength, c.ID), c.Label)
	}
	name(a.Expense, "Aufwand ohne Kategorie")
	name(a.Bank, "Bank")
	name(a.CashReceived, "Gegenkonto bar erhaltene Zahlungen")
	name(a.CashPaid, "Gegenkonto bar geleistete Zahlungen")
	name(a.Offset, "Gegenkonto verrechnete Zahlungen")
	for _, output := range []bool{true, false} {
		for _, rate := range []int{19, 7} {
			label := "Vorsteuer " + strconv.Itoa(rate) + " %"
			if output {
				label = "Umsatzsteuer " + strconv.Itoa(rate) + " %"
			}
			name(datev.TaxAccount(set.Chart, set.AccountLength, output, rate), label)
		}
	}
	out := map[string]string{}
	for account, v := range labels {
		out[account] = strings.Join(v, ", ")
	}
	return out
}

// datevTotals adds up the bookings per account the way DATEV posts them: the
// counter account of a revenue booking on the 19 % or 7 % account is an
// automatic account, and BU-Schlüssel 9 and 8 carry input tax, so the tax
// moves from the gross amount to the tax account.
func datevTotals(in datevInput, b datevBuild) DatevTotals {
	set := in.Settings
	revenue := set.Accounts.Revenue
	persons := map[string]string{}
	if set.PersonAccounts != "individual" {
		persons[set.Accounts.Debtor] = "debtor"
		persons[set.Accounts.Creditor] = "creditor"
	}
	for _, v := range in.Persons {
		persons[v.Number] = v.Kind
	}
	for _, v := range b.NewPersons {
		persons[v.Number] = v.Kind
	}

	type sums struct {
		kind          string
		debit, credit decimal.Decimal
		numbers       map[string]bool
	}
	lines := map[string]*sums{}
	post := func(account, side string, amount decimal.Decimal) {
		key, kind := account, "ledger"
		if k := persons[account]; k != "" {
			key, kind = k, k
		} else if isTaxAccount(set.Chart, set.AccountLength, account) {
			kind = "tax"
		}
		l := lines[key]
		if l == nil {
			l = &sums{kind: kind, numbers: map[string]bool{}}
			lines[key] = l
		}
		l.numbers[account] = true
		if side == "S" {
			l.debit = l.debit.Add(amount)
		} else {
			l.credit = l.credit.Add(amount)
		}
	}
	outputTax, acquisition := false, false
	for _, v := range b.Bookings {
		other := map[string]string{"S": "H", "H": "S"}[v.Side]
		post(v.Account, v.Side, v.Amount)
		acquisition = acquisition || v.TaxKey == "19" || v.TaxKey == "18"
		output, rate := false, 0
		switch {
		case v.TaxKey == "9":
			rate = 19
		case v.TaxKey == "8":
			rate = 7
		case v.TaxKey == "" && v.CounterAccount == revenue.Standard19:
			output, rate = true, 19
		case v.TaxKey == "" && v.CounterAccount == revenue.Reduced7:
			output, rate = true, 7
		}
		taxAccount := datev.TaxAccount(set.Chart, set.AccountLength, output, rate)
		if taxAccount == "" {
			post(v.CounterAccount, other, v.Amount)
			continue
		}
		r := decimal.NewFromInt(int64(rate))
		tax := v.Amount.Mul(r).Div(r.Add(decimal.NewFromInt(100))).Round(2)
		post(v.CounterAccount, other, v.Amount.Sub(tax))
		if !tax.IsZero() {
			post(taxAccount, other, tax)
			outputTax = outputTax || output
		}
	}

	labels := datevAccountLabels(in)
	t := DatevTotals{Accounts: []DatevAccountTotal{}, Notes: []string{}}
	debit, credit := decimal.Zero, decimal.Zero
	for key, l := range lines {
		numbers := make([]string, 0, len(l.numbers))
		for n := range l.numbers {
			numbers = append(numbers, n)
		}
		sort.Slice(numbers, func(i, j int) bool { return accountLess(numbers[i], numbers[j]) })
		line := DatevAccountTotal{Account: numbers[0], Kind: l.kind, Debit: l.debit.StringFixed(2), Credit: l.credit.StringFixed(2)}
		switch l.kind {
		case "debtor", "creditor":
			line.Count = len(numbers)
			line.Label = map[string]string{"debtor": "Kunden (Debitoren)", "creditor": "Lieferanten (Kreditoren)"}[l.kind]
			if len(numbers) > 1 {
				line.Account += "–" + numbers[len(numbers)-1]
			}
		default:
			line.Label = labels[key]
		}
		balance := l.debit.Sub(l.credit)
		line.Balance = balance.Abs().StringFixed(2)
		switch balance.Sign() {
		case 1:
			line.Side = "S"
		case -1:
			line.Side = "H"
		}
		debit, credit = debit.Add(l.debit), credit.Add(l.credit)
		t.Accounts = append(t.Accounts, line)
	}
	// Ledger and tax accounts by number as in a Saldenliste, person accounts last.
	sort.Slice(t.Accounts, func(i, j int) bool {
		a, c := t.Accounts[i], t.Accounts[j]
		if pa, pc := a.Count > 0, c.Count > 0; pa != pc {
			return pc
		}
		return accountLess(a.Account, c.Account)
	})
	t.Debit, t.Credit = debit.StringFixed(2), credit.StringFixed(2)
	if acquisition {
		t.Notes = append(t.Notes, "Einkäufe aus anderen EU-Ländern tragen den Steuerschlüssel 19 oder 18. DATEV bucht dazu Umsatzsteuer und Vorsteuer in gleicher Höhe, die sich aufheben. Diese Steuerkonten fehlen hier.")
	}
	if outputTax && in.TaxBasis == "ist" {
		t.Notes = append(t.Notes, "Bei Ist-Versteuerung kann DATEV die Umsatzsteuer bis zum Zahlungseingang auf einem eigenen Konto führen. Hier steht sie auf dem üblichen Umsatzsteuerkonto.")
	}
	return t
}

// isTaxAccount tells whether account is one of the chart's standard tax accounts.
func isTaxAccount(chart string, length int, account string) bool {
	for _, output := range []bool{true, false} {
		for _, rate := range []int{19, 7} {
			if datev.TaxAccount(chart, length, output, rate) == account {
				return true
			}
		}
	}
	return false
}

// accountLess orders account numbers by value; person accounts are longer.
func accountLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}
