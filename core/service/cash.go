package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/extension"
	"papierleicht.de/core/model"
)

// Money outside the bank accounts, such as a cash box, comes from modules
// with a Liquidity hook (see extension.Hooks). The core shows their balances
// next to the bank balance and counts them as money the business has; it
// never reads single movements. Cash payments stay out of the open items and
// out of what is in transit, so without these balances the cash would be
// missing from "Reicht das Geld?" altogether.

// moduleCash is what one module with a Liquidity hook reported.
type moduleCash struct {
	ID, Title string
	Holdings  []extension.CashHolding
	Err       error
}

// moduleCash asks every module with a Liquidity hook for its balances. A
// module that fails, even by panicking, is reported in the result.
func (s *InvoiceService) moduleCash() []moduleCash {
	var out []moduleCash
	for _, e := range s.store.Extensions() {
		if e.Hooks.Liquidity != nil {
			out = append(out, askCash(s.store.DB(), e))
		}
	}
	return out
}

func askCash(q extension.Querier, e extension.Extension) (c moduleCash) {
	c = moduleCash{ID: e.ID, Title: e.Title()}
	defer func() {
		if r := recover(); r != nil {
			c.Holdings, c.Err = nil, fmt.Errorf("%v", r)
		}
	}()
	c.Holdings, c.Err = e.Hooks.Liquidity(q)
	return c
}

// cashEntries turns the modules' balances into entries of the report. What a
// module could not report, or reported unreadably, is left out and named as
// an issue; balances in other currencies are left out like those of bank
// accounts.
func cashEntries(cash []moduleCash, issue func(code, area, message string, e FinanceEntry)) []FinanceEntry {
	const unavailable = "Ein Bargeldbestand fehlt im Überblick, weil er nicht gemeldet werden konnte. Das freie Geld ist um diesen Betrag zu niedrig."
	entries := []FinanceEntry{}
	for _, m := range cash {
		if m.Err != nil {
			issue("cash_unavailable", areaLiquidity, unavailable, FinanceEntry{Kind: "cash", ID: m.ID, Label: m.Title, Note: "Bestand nicht abrufbar"})
			continue
		}
		for i, h := range m.Holdings {
			e := FinanceEntry{Kind: "cash", ID: m.ID + ":" + strconv.Itoa(i+1), Date: h.Date, Label: firstNonEmpty(strings.TrimSpace(h.Label), m.Title), Note: cashNote(h)}
			amount, ok := cashAmount(h.Amount)
			if !ok || !validDay(h.Date) || (h.Counted != "" && !validDay(h.Counted)) {
				e.Amount, e.Note = "", "Bestand nicht lesbar"
				issue("cash_unavailable", areaLiquidity, unavailable, e)
				continue
			}
			e.Amount = money(amount)
			if c := strings.TrimSpace(h.Currency); c != "" && c != "EUR" {
				e.Amount = money(amount) + " " + c
				issue("foreign_currency", areaPayments, "Zahlungen in Fremdwährung sind in keiner Summe enthalten.", e)
				continue
			}
			entries = append(entries, e)
		}
	}
	return entries
}

// cashAmount reads a balance: a decimal point, at most two decimals, not
// negative.
func cashAmount(value string) (decimal.Decimal, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, ",eE+") {
		return decimal.Zero, false
	}
	amount, err := decimal.NewFromString(value)
	if err != nil || amount.IsNegative() || amount.Exponent() < -2 {
		return decimal.Zero, false
	}
	return amount, true
}

func validDay(value string) bool {
	_, err := time.Parse(time.DateOnly, value)
	return err == nil
}

func cashNote(h extension.CashHolding) string {
	var parts []string
	if note := strings.TrimSpace(h.Note); note != "" {
		parts = append(parts, note)
	}
	if h.Counted != "" && validDay(h.Counted) {
		parts = append(parts, "zuletzt gezählt am "+model.FormatDay(h.Counted))
	}
	return strings.Join(parts, ", ")
}
