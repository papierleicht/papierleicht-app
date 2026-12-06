package service

import (
	"testing"

	"papierleicht.de/core/datev"
	"papierleicht.de/core/store"
)

func totalsByAccount(t *testing.T, totals DatevTotals) map[string]DatevAccountTotal {
	t.Helper()
	if totals.Debit != totals.Credit {
		t.Fatalf("debit %s and credit %s differ", totals.Debit, totals.Credit)
	}
	out := map[string]DatevAccountTotal{}
	for _, v := range totals.Accounts {
		out[v.Account] = v
	}
	return out
}

func checkTotal(t *testing.T, got map[string]DatevAccountTotal, account, debit, credit, balance, side string) {
	t.Helper()
	v, ok := got[account]
	if !ok {
		t.Fatalf("no line for %s in %v", account, got)
	}
	if v.Debit != debit || v.Credit != credit || v.Balance != balance || v.Side != side {
		t.Fatalf("%s: got S %s H %s Saldo %s %s, want S %s H %s Saldo %s %s", account, v.Debit, v.Credit, v.Balance, v.Side, debit, credit, balance, side)
	}
}

// The totals split the tax off the gross amounts the way DATEV posts automatic
// revenue accounts and BU-Schlüssel 9 and 8, and add up both sides.
func TestDatevTotalsSplitTaxLikeDatev(t *testing.T) {
	for chart, a := range map[string]struct{ rev19, rev7, out19, out7, expense, in19, in7, bank string }{
		"SKR03": {"8400", "8300", "1776", "1771", "4980", "1576", "1571", "1200"},
		"SKR04": {"4400", "4300", "3806", "3801", "6850", "1406", "1401", "1800"},
	} {
		t.Run(chart, func(t *testing.T) {
			b := buildDatevExport(datevCases(chart))
			got := totalsByAccount(t, b.Preview.Totals)
			// RE-1 19 % (1.190) and the credit note GS-1 (119).
			checkTotal(t, got, a.rev19, "100.00", "1000.00", "900.00", "H")
			checkTotal(t, got, a.out19, "19.00", "190.00", "171.00", "H")
			checkTotal(t, got, a.rev7, "0.00", "100.00", "100.00", "H")
			checkTotal(t, got, a.out7, "0.00", "7.00", "7.00", "H")
			// ER 2026.01: 119 with BU 9 and 53,50 with BU 8.
			checkTotal(t, got, a.expense, "150.00", "0.00", "150.00", "S")
			checkTotal(t, got, a.in19, "19.00", "0.00", "19.00", "S")
			checkTotal(t, got, a.in7, "3.50", "0.00", "3.50", "S")
			checkTotal(t, got, a.bank, "1297.00", "172.50", "1124.50", "S")
			// Nine invoices, the credit note and the payment of RE-1.
			checkTotal(t, got, "10000", "10277.00", "1416.00", "8861.00", "S")
			checkTotal(t, got, "70000", "172.50", "172.50", "0.00", "")
			if got[a.rev19].Label != "Erlöse 19 % USt" || got[a.in19].Label != "Vorsteuer 19 %" || got["10000"].Label != "Kunden (Debitoren)" {
				t.Fatalf("labels %+v %+v %+v", got[a.rev19], got[a.in19], got["10000"])
			}
			last := b.Preview.Totals.Accounts[len(b.Preview.Totals.Accounts)-1]
			if last.Kind != "creditor" || got[a.out19].Kind != "tax" || got[a.bank].Kind != "ledger" {
				t.Fatalf("order or kinds: %+v", b.Preview.Totals.Accounts)
			}
			if len(b.Preview.Totals.Notes) != 0 {
				t.Fatalf("notes without Ist-Versteuerung: %v", b.Preview.Totals.Notes)
			}
		})
	}
}

func TestDatevTotalsSumPersonAccountsAndLongerAccounts(t *testing.T) {
	in := datevCases("SKR03")
	in.Settings.Accounts, _ = datev.DefaultAccounts("SKR03", 5)
	in.Settings.AccountLength = 5
	in.Settings.PersonAccounts = "individual"
	in.Persons = []store.DatevPersonAccount{{Kind: "debtor", Key: "customer:c2", Number: "100000"}}
	got := totalsByAccount(t, buildDatevExport(in).Preview.Totals)
	// Müller (c1), Wien (c2) and Paris (c3) in one line.
	if v := got["100000–100002"]; v.Count != 3 || v.Kind != "debtor" || v.Balance != "8861.00" {
		t.Fatalf("debtors %+v", got)
	}
	checkTotal(t, got, "17760", "19.00", "190.00", "171.00", "H")
	checkTotal(t, got, "84000", "100.00", "1000.00", "900.00", "H")
}

func TestDatevTotalsNameTheTaxOnPaymentUnderIst(t *testing.T) {
	in := datevCases("SKR03")
	in.TaxBasis = "ist"
	if notes := buildDatevExport(in).Preview.Totals.Notes; len(notes) != 1 {
		t.Fatalf("notes %v", notes)
	}
	in.SmallBusiness = true
	in.Settings.Accounts.Revenue.Standard19, in.Settings.Accounts.Revenue.Reduced7 = "", ""
	if notes := buildDatevExport(in).Preview.Totals.Notes; len(notes) != 0 {
		t.Fatalf("notes without output tax %v", notes)
	}
}
