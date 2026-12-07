package service

import (
	"sort"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// The arithmetic behind a final invoice (Schlussrechnung, § 14 Abs. 5 Satz 2 UStG)
// and a remainder invoice (Restrechnung, Abschnitt 14.8 Abs. 11 UStAE). It is
// pure: documents and payments go in, amounts per tax group come out. Nothing
// calls it yet; the evaluations will, so that every one of them counts the same.
//
// Both invoices settle a supply that advance invoices (Anzahlungsrechnungen)
// paid in part. The tax of an advance arises with its payment, the tax of the
// rest with the supply. Whatever an advance paid before the supply must not be
// counted a second time.
//
//	gesamt(g)  the group of the whole supply. A final invoice states it itself, a
//	           remainder invoice states only what is left, so the groups of the
//	           advances are added back.
//	vorher(g)  what the advances paid up to the day of the supply.
//
// Soll:  the advances count with their payments; the invoice counts
//
//	gesamt(g) − vorher(g) in the period of the supply.
//
// Ist:   the advances count with their payments; the invoice counts its own
//
//	rest(g) with the payments on it, in proportion to the amount due.
//
// The sum over all periods is gesamt(g) in both cases. That is the invariant the
// tests hold the arithmetic to.

// finalKey names a tax group: the category and the rate.
type finalKey struct{ Category, Rate string }

func finalKeyOf(t taxRate) finalKey { return finalKey{t.Category, t.Percent.StringFixed(2)} }

// finalAmount is the net amount and the tax of one group.
type finalAmount struct{ Basis, Tax decimal.Decimal }

func (a finalAmount) add(b finalAmount) finalAmount {
	return finalAmount{a.Basis.Add(b.Basis), a.Tax.Add(b.Tax)}
}

func (a finalAmount) sub(b finalAmount) finalAmount {
	return finalAmount{a.Basis.Sub(b.Basis), a.Tax.Sub(b.Tax)}
}

func (a finalAmount) gross() decimal.Decimal { return a.Basis.Add(a.Tax) }

// finalGroups holds the amounts of every tax group of a document.
type finalGroups map[finalKey]finalAmount

func (g finalGroups) keys() []finalKey {
	keys := make([]finalKey, 0, len(g))
	for k := range g {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Category != keys[j].Category {
			return keys[i].Category < keys[j].Category
		}
		return keys[i].Rate < keys[j].Rate
	})
	return keys
}

// plus returns the sum of both; neither changes.
func (g finalGroups) plus(h finalGroups) finalGroups {
	out := finalGroups{}
	for k, v := range g {
		out[k] = v
	}
	for k, v := range h {
		out[k] = out[k].add(v)
	}
	return out
}

// minus returns g without h; groups only in h come out negative.
func (g finalGroups) minus(h finalGroups) finalGroups {
	out := finalGroups{}
	for k, v := range g {
		out[k] = v
	}
	for k, v := range h {
		out[k] = out[k].sub(v)
	}
	return out
}

func (g finalGroups) gross() decimal.Decimal {
	sum := decimal.Zero
	for _, v := range g {
		sum = sum.Add(v.gross())
	}
	return sum
}

// largest is the group with the most net amount, the one that takes up a rounding
// remainder. Ties go to the first key.
func (g finalGroups) largest() (finalKey, bool) {
	var best finalKey
	found := false
	for _, k := range g.keys() {
		if !found || g[k].Basis.GreaterThan(g[best].Basis) {
			best, found = k, true
		}
	}
	return best, found
}

// finalAdvance is an advance invoice with the groups it states.
type finalAdvance struct {
	Doc    advanceDoc
	Groups finalGroups
}

// finalPart is what one payment on an advance covers, split over its groups.
// Amount is the money; the groups add up to it.
type finalPart struct {
	PaymentID, Date string
	Amount          decimal.Decimal
	Groups          finalGroups
}

// parts cuts the payments on the advance into groups, with the same shares the
// advance itself counts its tax by (advancePart.of), so both agree to the cent.
// The cents rounding leaves over go to the largest group, which keeps a part equal
// to the money that came in.
func (a finalAdvance) parts(payments []store.Payment) []finalPart {
	out := []finalPart{}
	for _, p := range advanceParts(a.Doc, payments) {
		part := finalPart{
			PaymentID: p.Payment.ID,
			Date:      p.Date,
			Amount:    a.Doc.Gross.Mul(p.After).Sub(a.Doc.Gross.Mul(p.Before)).Round(2),
			Groups:    finalGroups{},
		}
		sum := decimal.Zero
		for k, g := range a.Groups {
			part.Groups[k] = finalAmount{Basis: p.of(g.Basis), Tax: p.of(g.Tax)}
			sum = sum.Add(part.Groups[k].gross())
		}
		if rest := part.Amount.Sub(sum); !rest.IsZero() {
			if k, ok := part.Groups.largest(); ok {
				v := part.Groups[k]
				v.Basis = v.Basis.Add(rest)
				part.Groups[k] = v
			}
		}
		out = append(out, part)
	}
	return out
}

// finalAbsorbed is what a final or remainder invoice takes over from one advance:
// the payments up to a day and their groups.
type finalAbsorbed struct {
	AdvanceID string
	Parts     []finalPart
	Groups    finalGroups
	Amount    decimal.Decimal
}

// Codes of what the arithmetic cannot settle. They are errors of the sum, not
// questions of law; the app shows them as reasons not to issue.
const (
	finalGroupMissing = "group_missing" // an advance states a group the invoice does not
	finalRestNegative = "rest_negative" // an advance paid more in a group than the supply costs
	finalOverpaid     = "overpaid"      // the advances paid more than the invoice states
)

type finalIssue struct {
	Code string
	Key  finalKey
	// Amount is by how much, where that makes sense.
	Amount decimal.Decimal
}

// finalInput is everything the arithmetic needs.
type finalInput struct {
	// Remainder marks a Restrechnung: the groups in Own are what is left, not the
	// whole supply.
	Remainder bool
	// Supplied is the day of the supply, Issued the day the invoice is issued.
	// The tax of the advances counts up to Supplied, the invoice takes over what
	// came in up to Issued.
	Supplied, Issued string
	Own              finalGroups
	Advances         []finalAdvance
	Payments         []store.Payment
	// Snapshot holds, per advance, the groups the issued invoice took over. The
	// invoice never takes over more than that, so a payment entered later cannot
	// raise it, and a payment taken back lowers what it took over until it is
	// entered again.
	Snapshot map[string]finalGroups
	// Adjustments are the Skonto and write-off entries. Only the note of a
	// remainder invoice reads them; the tax follows the payments.
	Adjustments []store.Payment
}

// absorb adds up what the advances paid up to a day.
func (in finalInput) absorb(until string) []finalAbsorbed {
	out := []finalAbsorbed{}
	for _, a := range in.Advances {
		taken := finalAbsorbed{AdvanceID: a.Doc.ID, Groups: finalGroups{}}
		for _, part := range a.parts(in.Payments) {
			if part.Date > until {
				continue
			}
			taken.Parts = append(taken.Parts, part)
			taken.Groups = taken.Groups.plus(part.Groups)
		}
		if limit, ok := in.Snapshot[a.Doc.ID]; ok {
			capped := finalGroups{}
			for k, v := range taken.Groups {
				l := limit[k]
				capped[k] = finalAmount{Basis: minDecimal(v.Basis, l.Basis), Tax: minDecimal(v.Tax, l.Tax)}
			}
			taken.Groups = capped
		}
		taken.Amount = taken.Groups.gross()
		out = append(out, taken)
	}
	return out
}

func minDecimal(a, b decimal.Decimal) decimal.Decimal {
	if b.LessThan(a) {
		return b
	}
	return a
}

func sumAbsorbed(taken []finalAbsorbed) (finalGroups, decimal.Decimal) {
	groups, amount := finalGroups{}, decimal.Zero
	for _, t := range taken {
		groups = groups.plus(t.Groups)
		amount = amount.Add(t.Amount)
	}
	return groups, amount
}

// finalResult is the outcome.
type finalResult struct {
	// Total is gesamt(g).
	Total finalGroups
	// Soll is what counts in the period of the supply under Soll-Versteuerung.
	Soll finalGroups
	// Rest is what the payments on the invoice divide under Ist-Versteuerung, and
	// Due the amount they have to reach.
	Rest finalGroups
	Due  decimal.Decimal
	// Absorbed is what the invoice takes over from each advance, up to the day of
	// issue: the lines of the document.
	Absorbed []finalAbsorbed
	Issues   []finalIssue
}

func (in finalInput) compute() finalResult {
	// An issued invoice took over what its Snapshot holds. A payment on an advance
	// that was taken back and entered again belongs to that, whatever its day.
	until := in.Issued
	if in.Snapshot != nil {
		until = "9999-12-31"
	}
	taken := in.absorb(until)
	takenGroups, takenAmount := sumAbsorbed(taken)
	res := finalResult{Absorbed: taken}
	if in.Remainder {
		res.Total = in.Own.plus(takenGroups)
		res.Rest = in.Own
		res.Due = in.Own.gross()
	} else {
		res.Total = in.Own
		res.Rest = in.Own.minus(takenGroups)
		res.Due = in.Own.gross().Sub(takenAmount)
	}
	before, _ := sumAbsorbed(in.absorb(in.Supplied))
	res.Soll = res.Total.minus(before)
	res.Issues = in.issues(res, takenGroups, takenAmount)
	return res
}

func (in finalInput) issues(res finalResult, taken finalGroups, amount decimal.Decimal) []finalIssue {
	issues := []finalIssue{}
	if in.Remainder {
		return issues
	}
	for _, k := range taken.keys() {
		if _, ok := in.Own[k]; !ok && !taken[k].gross().IsZero() {
			issues = append(issues, finalIssue{Code: finalGroupMissing, Key: k, Amount: taken[k].gross()})
		}
	}
	for _, k := range res.Rest.keys() {
		v := res.Rest[k]
		if _, ok := in.Own[k]; ok && (v.Basis.IsNegative() || v.Tax.IsNegative()) {
			issues = append(issues, finalIssue{Code: finalRestNegative, Key: k, Amount: v.gross().Abs()})
		}
	}
	if amount.GreaterThan(in.Own.gross()) {
		issues = append(issues, finalIssue{Code: finalOverpaid, Amount: amount.Sub(in.Own.gross())})
	}
	return issues
}

// share is the part of Rest that a payment on the invoice covers when the paid
// amount grows from before to after. Taking the difference of the rounded totals
// keeps the parts adding up: once the amount due is paid, the groups add up to
// Rest exactly. An amount past the amount due counts for nothing.
func (r finalResult) share(before, after decimal.Decimal) finalGroups {
	out := finalGroups{}
	if !r.Due.IsPositive() {
		return out
	}
	before = decimal.Max(decimal.Zero, decimal.Min(before, r.Due))
	after = decimal.Max(decimal.Zero, decimal.Min(after, r.Due))
	cut := func(amount, paid decimal.Decimal) decimal.Decimal {
		return amount.Mul(paid).Div(r.Due).Round(2)
	}
	for k, v := range r.Rest {
		out[k] = finalAmount{
			Basis: cut(v.Basis, after).Sub(cut(v.Basis, before)),
			Tax:   cut(v.Tax, after).Sub(cut(v.Tax, before)),
		}
	}
	return out
}
