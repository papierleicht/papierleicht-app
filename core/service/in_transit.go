package service

import (
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/store"
)

// transit is money the user recorded as moved through a bank account that
// the balance does not show yet: a receipt paid by bank, a payment entered by
// hand on an invoice or an income without an invoice, each still without its
// bank booking. Out is what has left or is about to leave, In what is about
// to arrive.
type transit struct {
	In, Out []FinanceEntry
}

// transitLookback is how far a bank booking may lie before the day the user
// entered and still count as the booking of that payment.
const transitLookback = 7

// inTransit finds what the balance does not show yet. Only payments on or
// after uncovered count: older ones are in the balance already or belong to
// statements that were never imported, and counting them would take the same
// money off twice. A payment whose booking has arrived but is not assigned
// yet is in the balance as well; an unassigned booking over the same amount
// in the same direction stands for it. Cash, offsets, shop payments and
// foreign currencies never went through the account in euro.
// describe names the invoice of a payment and says whether it is a credit
// note.
func inTransit(in financeInput, uncovered string, describe func(store.Payment) (string, bool)) transit {
	var t transit
	if uncovered == "" {
		return t
	}
	free := unassignedBookings(in)
	// add counts one payment: in says the way, amount is positive.
	add := func(e FinanceEntry, date string, in bool, amount decimal.Decimal) {
		if date < uncovered || !amount.IsPositive() || free.take(date, in, amount) {
			return
		}
		e.Amount = money(amount)
		if in {
			t.In = append(t.In, e)
		} else {
			t.Out = append(t.Out, e)
		}
	}
	for _, x := range in.Expenses {
		if x.PaidWith != store.PaidBank || x.PaidDate == "" || x.BookingID != "" {
			continue
		}
		gross, err := decimal.NewFromString(x.Gross)
		if err != nil {
			continue
		}
		add(FinanceEntry{Kind: "expense", ID: x.ID, Date: x.PaidDate, Label: "Beleg " + x.Supplier, Note: "per Bank, noch ohne Bankumsatz"}, x.PaidDate, false, gross)
	}
	for _, x := range in.Incomes {
		if !x.AwaitsBooking() {
			continue
		}
		gross, err := decimal.NewFromString(x.Gross)
		if err != nil {
			continue
		}
		e := fromTaxEntry(incomeEntry(x))
		e.Note = "per Bank, noch ohne Bankumsatz"
		add(e, x.Date, true, gross)
	}
	for _, p := range in.Overview.Payments {
		method := in.Overview.Methods[p.ID]
		if p.Source != "manual" || p.BookingID != "" || p.RevokedAt != "" || p.Currency != "EUR" || method.Cash || method.Offset {
			continue
		}
		amount, err := decimal.NewFromString(p.Amount)
		if err != nil {
			continue
		}
		label, credit := describe(p)
		// Positive is money that came in.
		amount = amount.Mul(store.MoneySign(p.Direction, credit))
		e := FinanceEntry{Kind: "payment", ID: p.ID, Date: p.Date, Label: label, Note: "von Hand erfasst, noch ohne Bankumsatz"}
		add(e, p.Date, amount.IsPositive(), amount.Abs())
	}
	return t
}

// bookingPool holds the bank bookings nothing is assigned to yet, so that
// each of them stands for one payment at most.
type bookingPool []PaymentBooking

func unassignedBookings(in financeInput) *bookingPool {
	used := map[string]bool{}
	for _, p := range in.Overview.Payments {
		if p.BookingID != "" && p.RevokedAt == "" {
			used[p.BookingID] = true
		}
	}
	for _, x := range in.Expenses {
		if x.BookingID != "" {
			used[x.BookingID] = true
		}
	}
	for _, x := range in.Incomes {
		if x.BookingID != "" {
			used[x.BookingID] = true
		}
	}
	for id, t := range in.Treatments {
		if t.Kind != "" {
			used[id] = true
		}
	}
	pool := bookingPool{}
	for _, b := range in.Bookings {
		if !used[b.ID] && b.Data.Currency == "EUR" && b.Data.Amount != 0 {
			pool = append(pool, b)
		}
	}
	return &pool
}

// take removes a booking that can be the payment of this day, way and
// amount, and reports whether there was one.
func (p *bookingPool) take(date string, in bool, amount decimal.Decimal) bool {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return false
	}
	earliest := day.AddDate(0, 0, -transitLookback).Format(time.DateOnly)
	for i, b := range *p {
		booked := decimal.NewFromInt(b.Data.Amount).Shift(-2)
		if b.Data.BookingDate >= earliest && booked.IsPositive() == in && booked.Abs().Equal(amount) {
			*p = append((*p)[:i], (*p)[i+1:]...)
			return true
		}
	}
	return false
}
