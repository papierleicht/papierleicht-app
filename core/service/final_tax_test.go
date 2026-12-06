package service

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

var (
	s19 = finalKey{"S", "19.00"}
	s7  = finalKey{"S", "7.00"}
	ae  = finalKey{"AE", "0.00"}
)

// grp is a group of a net amount and a rate, the tax rounded to the cent.
func grp(net string, rate int64) finalAmount {
	n := dec(net)
	return finalAmount{Basis: n, Tax: n.Mul(decimal.NewFromInt(rate)).Div(decimal.NewFromInt(100)).Round(2)}
}

func advanceOf(id string, groups finalGroups) finalAdvance {
	return finalAdvance{Doc: advanceDoc{ID: id, IssueDate: "2026-01-01", Gross: groups.gross()}, Groups: groups}
}

func paid(id, advance, date, amount string) store.Payment {
	return store.Payment{ID: id, InvoiceID: advance, Direction: "outgoing", Amount: amount, Date: date, CreatedAt: date + "T10:00:00Z"}
}

// ledger sums amounts per month and group, the way the evaluations will.
type ledger map[string]finalGroups

func (l ledger) add(date string, g finalGroups) {
	month := date[:7]
	l[month] = l[month].plus(g)
}

func (l ledger) total() finalGroups {
	sum := finalGroups{}
	for _, g := range l {
		sum = sum.plus(g)
	}
	return sum
}

func (l ledger) at(month string, k finalKey) finalAmount { return l[month][k] }

func (l ledger) months() []string {
	out := []string{}
	for m := range l {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

// soll counts the advances with the payments up to the day of the supply and the
// invoice with the rest, in the period of the supply.
func soll(in finalInput, res finalResult) ledger {
	l := ledger{}
	for _, a := range in.Advances {
		for _, part := range a.parts(in.Payments) {
			if part.Date <= in.Supplied {
				l.add(part.Date, part.Groups)
			}
		}
	}
	l.add(in.Supplied, res.Soll)
	return l
}

// ist counts the advances with the payments up to the day of issue and the
// invoice with the payments on it.
func ist(in finalInput, res finalResult, own []store.Payment) ledger {
	l := ledger{}
	for _, a := range in.Advances {
		for _, part := range a.parts(in.Payments) {
			if part.Date <= in.Issued {
				l.add(part.Date, part.Groups)
			}
		}
	}
	sort.SliceStable(own, func(i, j int) bool { return own[i].Date < own[j].Date })
	before := decimal.Zero
	for _, p := range own {
		after := before.Add(dec(p.Amount))
		l.add(p.Date, res.share(before, after))
		before = after
	}
	return l
}

func TestFinalSollCountsTheAdvancesWithTheirPaymentAndTheRestWithTheSupply(t *testing.T) {
	// Leistung 10.000 + 1.900. A1 am 09.03., A2 am 12.05., Leistung 20.06.
	a1 := advanceOf("a1", finalGroups{s19: grp("3000", 19)})
	a2 := advanceOf("a2", finalGroups{s19: grp("2000", 19)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("10000", 19)},
		Advances: []finalAdvance{a1, a2},
		Payments: []store.Payment{paid("p1", "a1", "2026-03-09", "3570"), paid("p2", "a2", "2026-05-12", "2380")},
	}
	res := in.compute()
	l := soll(in, res)
	for month, want := range map[string]finalAmount{
		"2026-03": {dec("3000"), dec("570")},
		"2026-05": {dec("2000"), dec("380")},
		"2026-06": {dec("5000"), dec("950")},
	} {
		if got := l.at(month, s19); !got.Basis.Equal(want.Basis) || !got.Tax.Equal(want.Tax) {
			t.Errorf("%s: got %s / %s, want %s / %s", month, got.Basis, got.Tax, want.Basis, want.Tax)
		}
	}
	if !res.Due.Equal(dec("5950")) {
		t.Errorf("amount due = %s, want 5950", res.Due)
	}
	if len(res.Issues) != 0 {
		t.Errorf("issues = %v", res.Issues)
	}
}

func TestFinalIstCountsTheRestWithThePaymentOnTheInvoice(t *testing.T) {
	a1 := advanceOf("a1", finalGroups{s19: grp("3000", 19)})
	a2 := advanceOf("a2", finalGroups{s19: grp("2000", 19)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("10000", 19)},
		Advances: []finalAdvance{a1, a2},
		Payments: []store.Payment{paid("p1", "a1", "2026-03-09", "3570"), paid("p2", "a2", "2026-05-12", "2380")},
	}
	res := in.compute()
	l := ist(in, res, []store.Payment{paid("f1", "f", "2026-07-14", "5950")})
	if got := l.at("2026-07", s19); !got.Basis.Equal(dec("5000")) || !got.Tax.Equal(dec("950")) {
		t.Errorf("July: got %s / %s, want 5000 / 950", got.Basis, got.Tax)
	}
	if got := l.at("2026-06", s19); !got.Basis.IsZero() {
		t.Errorf("June must stay empty under Ist, got %s", got.Basis)
	}
}

func TestFinalReverseChargeCountsNoTax(t *testing.T) {
	a1 := advanceOf("a1", finalGroups{ae: finalAmount{dec("3000"), decimal.Zero}})
	a2 := advanceOf("a2", finalGroups{ae: finalAmount{dec("2000"), decimal.Zero}})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{ae: finalAmount{dec("10000"), decimal.Zero}},
		Advances: []finalAdvance{a1, a2},
		Payments: []store.Payment{paid("p1", "a1", "2026-03-09", "3000"), paid("p2", "a2", "2026-05-12", "2000")},
	}
	l := soll(in, in.compute())
	if got := l.at("2026-06", ae); !got.Basis.Equal(dec("5000")) || !got.Tax.IsZero() {
		t.Errorf("June: got %s / %s, want 5000 / 0", got.Basis, got.Tax)
	}
}

func TestFinalUnpaidAdvanceGoesIntoTheInvoice(t *testing.T) {
	a1 := advanceOf("a1", finalGroups{s19: grp("3000", 19)})
	a2 := advanceOf("a2", finalGroups{s19: grp("2000", 19)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("10000", 19)},
		Advances: []finalAdvance{a1, a2},
		Payments: []store.Payment{paid("p1", "a1", "2026-03-09", "3570")},
	}
	res := in.compute()
	l := soll(in, res)
	if got := l.at("2026-06", s19); !got.Basis.Equal(dec("7000")) || !got.Tax.Equal(dec("1330")) {
		t.Errorf("June: got %s / %s, want 7000 / 1330", got.Basis, got.Tax)
	}
	if !res.Due.Equal(dec("8330")) {
		t.Errorf("amount due = %s, want 8330", res.Due)
	}
}

func TestFinalAdvancePaidAfterTheSupplyCountsWithTheSupply(t *testing.T) {
	a1 := advanceOf("a1", finalGroups{s19: grp("3000", 19)})
	a2 := advanceOf("a2", finalGroups{s19: grp("2000", 19)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-07-05", Own: finalGroups{s19: grp("10000", 19)},
		Advances: []finalAdvance{a1, a2},
		Payments: []store.Payment{paid("p1", "a1", "2026-03-09", "3570"), paid("p2", "a2", "2026-07-02", "2380")},
	}
	res := in.compute()
	l := soll(in, res)
	if got := l.at("2026-06", s19); !got.Basis.Equal(dec("7000")) || !got.Tax.Equal(dec("1330")) {
		t.Errorf("June: got %s / %s, want 7000 / 1330", got.Basis, got.Tax)
	}
	if got := l.at("2026-07", s19); !got.Basis.IsZero() || !got.Tax.IsZero() {
		t.Errorf("July must stay empty under Soll, got %s / %s", got.Basis, got.Tax)
	}
	if !res.Due.Equal(dec("5950")) {
		t.Errorf("amount due = %s, want 5950", res.Due)
	}
}

func TestFinalMixedRatesCountEachGroupByItself(t *testing.T) {
	// 6.000 zu 19 % und 4.000 zu 7 %, Abschlag 3.000 und 1.000, bezahlt im März.
	adv := advanceOf("a", finalGroups{s19: grp("3000", 19), s7: grp("1000", 7)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("6000", 19), s7: grp("4000", 7)},
		Advances: []finalAdvance{adv},
		Payments: []store.Payment{paid("p", "a", "2026-03-09", "4640")},
	}
	res := in.compute()
	l := soll(in, res)
	if got := l.at("2026-06", s19); !got.Basis.Equal(dec("3000")) || !got.Tax.Equal(dec("570")) {
		t.Errorf("19 %%: got %s / %s, want 3000 / 570", got.Basis, got.Tax)
	}
	if got := l.at("2026-06", s7); !got.Basis.Equal(dec("3000")) || !got.Tax.Equal(dec("210")) {
		t.Errorf("7 %%: got %s / %s, want 3000 / 210", got.Basis, got.Tax)
	}
	if !res.Due.Equal(dec("6780")) {
		t.Errorf("amount due = %s, want 6780", res.Due)
	}
	// Two instalments of 3.390 under Ist: each group by its own share, 780 tax in all.
	li := ist(in, res, []store.Payment{paid("f1", "f", "2026-07-14", "3390"), paid("f2", "f", "2026-08-14", "3390")})
	if got := li.total()[s19].Tax.Add(li.total()[s7].Tax); !got.Equal(dec("1420")) {
		t.Errorf("tax over all periods = %s, want 1420", got)
	}
	if got := li.at("2026-07", s19).Tax.Add(li.at("2026-07", s7).Tax); !got.Equal(dec("390")) {
		t.Errorf("tax of the first instalment = %s, want 390", got)
	}
}

func TestFinalPartialPaymentOnTheAdvanceCountsItsShare(t *testing.T) {
	adv := advanceOf("a", finalGroups{s19: grp("3000", 19)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("10000", 19)},
		Advances: []finalAdvance{adv},
		Payments: []store.Payment{paid("p", "a", "2026-03-09", "1000")},
	}
	res := in.compute()
	l := soll(in, res)
	if got := l.at("2026-03", s19); !got.Basis.Equal(dec("840.34")) || !got.Tax.Equal(dec("159.66")) {
		t.Errorf("March: got %s / %s, want 840.34 / 159.66", got.Basis, got.Tax)
	}
	if got := l.at("2026-06", s19); !got.Basis.Equal(dec("9159.66")) || !got.Tax.Equal(dec("1740.34")) {
		t.Errorf("June: got %s / %s, want 9159.66 / 1740.34", got.Basis, got.Tax)
	}
	if !res.Due.Equal(dec("10900")) {
		t.Errorf("amount due = %s, want 10900", res.Due)
	}
}

func TestRemainderInvoiceAddsTheAdvancesBackForTheTotal(t *testing.T) {
	// Restrechnung über 5.000 + 950: die Abschläge 3.000 und 2.000 stehen nicht darin.
	a1 := advanceOf("a1", finalGroups{s19: grp("3000", 19)})
	a2 := advanceOf("a2", finalGroups{s19: grp("2000", 19)})
	in := finalInput{
		Remainder: true, Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("5000", 19)},
		Advances: []finalAdvance{a1, a2},
		Payments: []store.Payment{paid("p1", "a1", "2026-03-09", "3570"), paid("p2", "a2", "2026-05-12", "2380")},
	}
	res := in.compute()
	if got := res.Total[s19]; !got.Basis.Equal(dec("10000")) || !got.Tax.Equal(dec("1900")) {
		t.Errorf("total = %s / %s, want 10000 / 1900", got.Basis, got.Tax)
	}
	if !res.Due.Equal(dec("5950")) {
		t.Errorf("amount due = %s, want 5950", res.Due)
	}
	l := soll(in, res)
	if got := l.at("2026-06", s19); !got.Basis.Equal(dec("5000")) || !got.Tax.Equal(dec("950")) {
		t.Errorf("June: got %s / %s, want 5000 / 950", got.Basis, got.Tax)
	}
}

func TestFinalCannotSettleWhatDoesNotAdd(t *testing.T) {
	adv := advanceOf("a", finalGroups{s19: grp("3000", 19)})
	pay := []store.Payment{paid("p", "a", "2026-03-09", "3570")}

	missing := finalInput{Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s7: grp("1000", 7)}, Advances: []finalAdvance{adv}, Payments: pay}
	if got := missing.compute().Issues; len(got) == 0 || got[0].Code != finalGroupMissing || got[0].Key != s19 {
		t.Errorf("a group the invoice lacks: %v", got)
	}

	short := finalInput{Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("2000", 19)}, Advances: []finalAdvance{adv}, Payments: pay}
	codes := map[string]bool{}
	for _, issue := range short.compute().Issues {
		codes[issue.Code] = true
	}
	if !codes[finalRestNegative] || !codes[finalOverpaid] {
		t.Errorf("more paid than the supply costs: %v", short.compute().Issues)
	}
}

func TestFinalSnapshotKeepsTheIssuedInvoiceFromMovingWithLaterPayments(t *testing.T) {
	adv := advanceOf("a", finalGroups{s19: grp("3000", 19)})
	in := finalInput{
		Supplied: "2026-06-20", Issued: "2026-06-30", Own: finalGroups{s19: grp("10000", 19)},
		Advances: []finalAdvance{adv},
		Payments: []store.Payment{paid("p", "a", "2026-03-09", "3570")},
		Snapshot: map[string]finalGroups{"a": {s19: grp("1000", 19)}},
	}
	if got := in.compute().Absorbed[0].Amount; !got.Equal(dec("1190")) {
		t.Errorf("capped amount = %s, want 1190", got)
	}
	in.Payments[0].RevokedAt = "2026-07-01T10:00:00Z"
	if got := in.compute().Absorbed[0].Amount; !got.IsZero() {
		t.Errorf("after the payment is taken back: %s, want 0", got)
	}
}

// TestFinalSumsAreTheWholeSupply is the invariant of the arithmetic: whatever the
// advances and the payments look like, the amounts over all periods are exactly
// the groups of the supply. Two rates, up to six advances, part payments, and a
// remainder invoice as well as a final one.
func TestFinalSumsAreTheWholeSupply(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	cents := func(lo, hi int) string {
		return decimal.NewFromInt(int64(lo + rng.Intn(hi-lo))).Div(decimal.NewFromInt(100)).String()
	}
	for i := 0; i < 20000; i++ {
		whole := finalGroups{s19: grp(cents(100000, 9000000), 19), s7: grp(cents(100000, 9000000), 7)}
		in := finalInput{Supplied: "2026-06-20", Issued: "2026-08-01"}
		for n := rng.Intn(7); n > 0; n-- {
			id := fmt.Sprintf("a%d", n)
			adv := advanceOf(id, finalGroups{s19: grp(cents(100, 10000), 19), s7: grp(cents(100, 10000), 7)})
			in.Advances = append(in.Advances, adv)
			for j := rng.Intn(4); j > 0; j-- {
				amount := adv.Doc.Gross.Mul(decimal.NewFromInt(int64(1 + rng.Intn(60)))).Div(decimal.NewFromInt(100)).Round(2)
				in.Payments = append(in.Payments, paid(fmt.Sprintf("%s-%d", id, j), id, fmt.Sprintf("2026-%02d-15", 1+rng.Intn(7)), amount.String()))
			}
		}
		in.Remainder = rng.Intn(2) == 0
		if in.Remainder {
			taken, _ := sumAbsorbed(in.absorb(in.Issued))
			in.Own = whole.minus(taken)
		} else {
			in.Own = whole
		}
		res := in.compute()
		check := func(name string, got finalGroups) {
			for _, k := range whole.keys() {
				if !got[k].Basis.Equal(whole[k].Basis) || !got[k].Tax.Equal(whole[k].Tax) {
					t.Fatalf("run %d, %s, remainder=%v, group %v: got %s / %s, want %s / %s", i, name, in.Remainder, k, got[k].Basis, got[k].Tax, whole[k].Basis, whole[k].Tax)
				}
			}
		}
		check("soll", soll(in, res).total())
		if res.Due.IsPositive() {
			first := res.Due.Div(decimal.NewFromInt(3)).Round(2)
			own := []store.Payment{paid("f1", "f", "2026-09-01", first.String()), paid("f2", "f", "2026-10-01", res.Due.Sub(first).String())}
			check("ist", ist(in, res, own).total())
		}
		for _, a := range res.Absorbed {
			if !a.Groups.gross().Equal(a.Amount) {
				t.Fatalf("run %d: groups %s do not add up to the money %s", i, a.Groups.gross(), a.Amount)
			}
		}
	}
}
