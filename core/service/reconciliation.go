package service

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

type PaymentSuggestion struct {
	Invoice store.PaymentBalance `json:"invoice"`
	Reasons []string             `json:"reasons"`
	Certain bool                 `json:"certain"`
}
type BookingReview struct {
	Booking     PaymentBooking      `json:"booking"`
	Remaining   string              `json:"remaining"`
	Suggestions []PaymentSuggestion `json:"suggestions"`
	// Expenses are open receipts this outgoing booking may have paid.
	Expenses []ExpenseSuggestion `json:"expenses"`
	// Incomes are incomes recorded by hand that this booking may have paid.
	Incomes []IncomeSuggestion `json:"incomes"`
	// Recorded are payments entered by hand on invoices that this booking
	// may have carried; LinkBookingToPayment links one.
	Recorded []RecordedSuggestion `json:"recorded"`
	// Twin is a stored booking this CSV booking probably repeats; such a
	// booking is never assigned automatically.
	Twin *PaymentBooking `json:"twin,omitempty"`
}

// ExpenseSuggestion is a recorded, unpaid receipt. Reasons is empty when only
// the direction fits.
type ExpenseSuggestion struct {
	ID             string   `json:"id"`
	Number         string   `json:"number"`
	DocumentNumber string   `json:"documentNumber"`
	Supplier       string   `json:"supplier"`
	Date           string   `json:"date"`
	Gross          string   `json:"gross"`
	Reasons        []string `json:"reasons"`
}

// IncomeSuggestion is an income recorded by hand without its bank booking.
// Reasons is empty when only the direction fits.
type IncomeSuggestion struct {
	ID             string   `json:"id"`
	Number         string   `json:"number"`
	DocumentNumber string   `json:"documentNumber"`
	Partner        string   `json:"partner"`
	Date           string   `json:"date"`
	Gross          string   `json:"gross"`
	Reasons        []string `json:"reasons"`
}
type OtherBooking struct {
	Booking   PaymentBooking         `json:"booking"`
	Treatment store.BookingTreatment `json:"treatment"`
}
type Reconciliation struct {
	Other []OtherBooking `json:"other"`
	// Incomes are the recorded incomes without an invoice, cancelled ones too.
	Incomes   []store.Income        `json:"incomes"`
	Automatic int                   `json:"automatic"`
	Pending   []BookingReview       `json:"pending"`
	Overview  store.PaymentOverview `json:"overview"`
}

func normalized(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}
func referenceMatches(description, number string) bool {
	if strings.TrimSpace(number) == "" {
		return false
	}
	pattern := `(?i)(^|[^\pL\pN])` + regexp.QuoteMeta(strings.TrimSpace(number)) + `($|[^\pL\pN])`
	return regexp.MustCompile(pattern).MatchString(description)
}

// bookingUnallocated is the part of a booking that neither a payment nor a
// recorded income takes.
func bookingUnallocated(b PaymentBooking, payments []store.Payment, incomes []store.Income) (decimal.Decimal, error) {
	scale, err := model.CurrencyScale(b.Data.Currency)
	if err != nil {
		return decimal.Zero, err
	}
	total := decimal.NewFromInt(b.Data.Amount).Shift(-scale)
	left := total
	for _, p := range payments {
		if p.BookingID == b.ID && p.RevokedAt == "" {
			left = left.Sub(store.UsedOfBooking(p, total))
		}
	}
	for _, x := range incomes {
		if x.BookingID == b.ID && x.CancelledAt == "" {
			a, e := decimal.NewFromString(x.Gross)
			if e != nil {
				return left, e
			}
			left = left.Sub(a)
		}
	}
	return left, nil
}

// advanceReason starts the reason of a suggestion whose booking names an advance
// the invoice took over.
const advanceReason = "Anzahlung "

func suggestionsFor(b PaymentBooking, left decimal.Decimal, invoices []store.PaymentBalance) []PaymentSuggestion {
	out := []PaymentSuggestion{}
	// A remainder invoice took advances over, and with them what was still open on
	// them. A customer who pays such an advance late still names its number; the
	// money belongs to the invoice that took it over.
	absorbed := map[string][]string{}
	for _, inv := range invoices {
		if inv.AbsorbedByID != "" && strings.TrimSpace(inv.Number) != "" {
			absorbed[inv.AbsorbedByID] = append(absorbed[inv.AbsorbedByID], inv.Number)
		}
	}
	text := b.Data.Description + " " + b.Data.CustomerReference
	for _, inv := range invoices {
		if inv.Currency != b.Data.Currency || inv.State == "bezahlt" || inv.State == "verrechnet" || inv.State == store.StateWrittenOff || inv.PlanNeedsReview {
			continue
		}
		signed := left.Mul(store.MoneySign(inv.Direction, inv.Credit))
		if !signed.IsPositive() {
			continue
		}
		reasons := []string{}
		ref, number := referenceMatches(text, inv.Number), inv.Number
		advance := ""
		for _, n := range absorbed[inv.ID] {
			if !ref && referenceMatches(text, n) {
				ref, number, advance = true, n, n
			}
		}
		party := normalized(inv.Partner) != "" && normalized(inv.Partner) == normalized(b.Data.CounterpartyName)
		iban := normalized(inv.IBAN) != "" && normalized(inv.IBAN) == normalized(b.Data.CounterpartyIBAN)
		remaining, err := decimal.NewFromString(inv.Remaining)
		if err != nil {
			continue
		}
		if advance != "" {
			reasons = append(reasons, advanceReason+advance)
		} else if ref {
			reasons = append(reasons, "Rechnungsnummer")
		}
		if signed.Equal(remaining) {
			reasons = append(reasons, "Betrag")
		}
		if party {
			reasons = append(reasons, "Geschäftspartner")
		}
		if iban {
			reasons = append(reasons, "IBAN")
		}
		if len(reasons) == 0 {
			continue
		}
		out = append(out, PaymentSuggestion{Invoice: inv, Reasons: reasons, Certain: ref && len(strings.TrimSpace(number)) >= 4 && (party || iban) && signed.LessThanOrEqual(remaining)})
	}
	return out
}

// expenseSuggestions lists open receipts for an outgoing euro booking, the
// likely ones first.
func expenseSuggestions(b PaymentBooking, left decimal.Decimal, expenses []store.Expense) []ExpenseSuggestion {
	out := []ExpenseSuggestion{}
	// A receipt takes the whole booking, never the rest of one.
	if !left.IsNegative() || b.Data.Currency != "EUR" || !left.Equal(decimal.NewFromInt(b.Data.Amount).Shift(-2)) {
		return out
	}
	for _, x := range expenses {
		if !awaitsBooking(x) {
			continue
		}
		s := ExpenseSuggestion{ID: x.ID, Number: x.Number, DocumentNumber: x.DocumentNumber, Supplier: x.Supplier, Date: x.Date, Gross: x.Gross, Reasons: []string{}}
		if referenceMatches(b.Data.Description+" "+b.Data.CustomerReference, x.DocumentNumber) {
			s.Reasons = append(s.Reasons, "Belegnummer")
		}
		if gross, err := decimal.NewFromString(x.Gross); err == nil && gross.Equal(left.Neg()) {
			s.Reasons = append(s.Reasons, "Betrag")
		}
		partner, supplier := normalized(b.Data.CounterpartyName), normalized(x.Supplier)
		if partner != "" && supplier != "" && (strings.Contains(partner, supplier) || strings.Contains(supplier, partner)) {
			s.Reasons = append(s.Reasons, "Geschäftspartner")
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].Reasons) > len(out[j].Reasons) })
	return out
}

// incomeSuggestions lists incomes recorded by hand that an incoming euro
// booking can have paid, the likely ones first.
func incomeSuggestions(b PaymentBooking, left decimal.Decimal, incomes []store.Income) []IncomeSuggestion {
	out := []IncomeSuggestion{}
	if !left.IsPositive() || b.Data.Currency != "EUR" {
		return out
	}
	for _, x := range incomes {
		gross, err := decimal.NewFromString(x.Gross)
		if !x.AwaitsBooking() || err != nil || gross.GreaterThan(left) {
			continue
		}
		s := IncomeSuggestion{ID: x.ID, Number: x.Number, DocumentNumber: x.DocumentNumber, Partner: x.Partner, Date: x.Date, Gross: x.Gross, Reasons: []string{}}
		if referenceMatches(b.Data.Description+" "+b.Data.CustomerReference, x.DocumentNumber) {
			s.Reasons = append(s.Reasons, "Belegnummer")
		}
		if gross.Equal(left) {
			s.Reasons = append(s.Reasons, "Betrag")
		}
		payer, partner := normalized(b.Data.CounterpartyName), normalized(x.Partner)
		if payer != "" && partner != "" && (strings.Contains(payer, partner) || strings.Contains(partner, payer)) {
			s.Reasons = append(s.Reasons, "Geschäftspartner")
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].Reasons) > len(out[j].Reasons) })
	return out
}

// awaitsBooking tells whether a receipt can still take a bank booking: it is
// unpaid, or marked as paid by bank without a booking linked yet. The second
// is what a receipt recorded with the defaults looks like before the bank
// statement arrives. A receipt paid in cash, privately or settled by offset
// never went through the bank account.
func awaitsBooking(x store.Expense) bool {
	if x.BookingID != "" {
		return false
	}
	if x.PaidDate == "" {
		return true
	}
	switch x.PaidWith {
	case store.PaidBank:
		return true
	case store.PaidCash, store.PaidPrivate, store.PaidOffset:
		return false
	}
	return false
}

// AssignBookingToExpense marks a recorded receipt as paid by this booking. A
// receipt has no partial payments, so the amounts must match.
func (s *InvoiceService) AssignBookingToExpense(bookingID, expenseID string) (store.Expense, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	var zero store.Expense
	bookings, err := s.PaymentBookings()
	if err != nil {
		return zero, err
	}
	o, err := s.Payments()
	if err != nil {
		return zero, err
	}
	incomes, err := s.store.ActiveIncomes()
	if err != nil {
		return zero, err
	}
	for _, b := range bookings {
		if b.ID != bookingID {
			continue
		}
		left, err := bookingUnallocated(b, o.Payments, incomes)
		if err != nil {
			return zero, err
		}
		expenses, err := s.store.ActiveExpenses()
		if err != nil {
			return zero, err
		}
		for _, x := range expenses {
			if x.ID != expenseID {
				continue
			}
			gross, err := decimal.NewFromString(x.Gross)
			switch {
			case err != nil || !awaitsBooking(x):
				return zero, errors.New("Dieser Beleg ist schon bezahlt.")
			case b.Data.Currency != "EUR" || !gross.Equal(left.Neg()):
				return zero, fmt.Errorf("Der Bankumsatz über %s € passt nicht zum Beleg über %s €. Korrigiere den Beleg oder erfasse den Bankumsatz als eigene Ausgabe.", left.Neg().StringFixed(2), gross.StringFixed(2))
			}
			x.PaidDate, x.PaidWith, x.BookingID = b.Data.BookingDate, store.PaidBank, b.ID
			return s.store.SaveExpense(x, validExpenseCategory, taxforms.AssetCategory)
		}
		return zero, errors.New("Der Beleg wurde nicht gefunden.")
	}
	return zero, errors.New("Der Bankumsatz wurde nicht gefunden.")
}

// BookingsForExpense lists the bank bookings that can pay a receipt: outgoing
// euro bookings over its gross amount that are not assigned, hidden or linked
// to another receipt. It only reads; AssignBookingToExpense links one.
func (s *InvoiceService) BookingsForExpense(expenseID string) ([]PaymentBooking, error) {
	out := []PaymentBooking{}
	expenses, err := s.store.ActiveExpenses()
	if err != nil {
		return out, err
	}
	var gross decimal.Decimal
	found := false
	linked := map[string]bool{}
	for _, x := range expenses {
		if x.BookingID != "" {
			linked[x.BookingID] = true
		}
		if x.ID == expenseID {
			if !awaitsBooking(x) {
				return out, nil
			}
			if gross, err = decimal.NewFromString(x.Gross); err != nil {
				return out, nil
			}
			found = true
		}
	}
	if !found {
		return out, errors.New("Der Beleg wurde nicht gefunden.")
	}
	treatments, err := s.store.BookingTreatments()
	if err != nil {
		return out, err
	}
	hidden := map[string]bool{}
	for _, t := range treatments {
		if t.Kind != "" {
			hidden[t.BookingID] = true
		}
	}
	bookings, err := s.PaymentBookings()
	if err != nil {
		return out, err
	}
	o, err := s.Payments()
	if err != nil {
		return out, err
	}
	incomes, err := s.store.ActiveIncomes()
	if err != nil {
		return out, err
	}
	twins := bookingTwins(bookings, s.bookingAccounts())
	for _, b := range bookings {
		if linked[b.ID] || hidden[b.ID] || twins[b.ID] != "" || b.Data.Currency != "EUR" {
			continue
		}
		left, e := bookingUnallocated(b, o.Payments, incomes)
		if e != nil || !left.Neg().Equal(gross) || !left.Equal(decimal.NewFromInt(b.Data.Amount).Shift(-2)) {
			continue
		}
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Data.BookingDate > out[j].Data.BookingDate })
	return out, nil
}

// ReconcilePayments only books a unique reference with corroborating party/IBAN
// evidence. A prior revocation or restored hidden booking requires a fresh
// manual confirmation.
func (s *InvoiceService) ReconcilePayments() (Reconciliation, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	r := Reconciliation{Pending: []BookingReview{}, Other: []OtherBooking{}, Incomes: []store.Income{}}
	treatments, err := s.store.BookingTreatments()
	if err != nil {
		return r, err
	}
	excluded := map[string]store.BookingTreatment{}
	for _, t := range treatments {
		excluded[t.BookingID] = t
	}
	// A booking captured as receipt is settled; it appears under the receipts.
	expenses, err := s.store.ActiveExpenses()
	if err != nil {
		return r, err
	}
	asExpense := map[string]bool{}
	for _, x := range expenses {
		if x.BookingID != "" {
			asExpense[x.BookingID] = true
		}
	}
	if r.Incomes, err = s.store.Incomes(); err != nil {
		return r, err
	}
	incomes := r.Incomes
	// A cancelled income, like a revoked payment, asks for a fresh look.
	withIncome := map[string]bool{}
	for _, x := range incomes {
		withIncome[x.BookingID] = true
	}
	bookings, err := s.PaymentBookings()
	if err != nil {
		return r, err
	}
	o, err := s.Payments()
	if err != nil {
		return r, err
	}
	byID := map[string]PaymentBooking{}
	for _, b := range bookings {
		byID[b.ID] = b
	}
	twins := bookingTwins(bookings, s.bookingAccounts())
	for _, b := range bookings {
		if asExpense[b.ID] {
			continue
		}
		treatment, previouslyTreated := excluded[b.ID]
		if previouslyTreated && treatment.Kind != "" {
			r.Other = append(r.Other, OtherBooking{Booking: b, Treatment: treatment})
			continue
		}
		left, e := bookingUnallocated(b, o.Payments, incomes)
		if e != nil || left.IsZero() {
			continue
		}
		revoked, allocated := false, false
		for _, p := range o.Payments {
			if p.BookingID == b.ID {
				if p.RevokedAt != "" {
					revoked = true
				} else {
					allocated = true
				}
			}
		}
		suggestions := suggestionsFor(b, left, o.Invoices)
		strong := []PaymentSuggestion{}
		referenceCount := 0
		for _, suggestion := range suggestions {
			if suggestion.Certain {
				strong = append(strong, suggestion)
			}
			for _, why := range suggestion.Reasons {
				if why == "Rechnungsnummer" || strings.HasPrefix(why, advanceReason) {
					referenceCount++
					break
				}
			}
		}
		var twin *PaymentBooking
		if id := twins[b.ID]; id != "" {
			original := byID[id]
			twin = &original
		}
		recorded := recordedSuggestions(b, left, o)
		// A payment entered by hand on the same invoice may be this very
		// booking: assigning it again would count the money twice.
		enteredByHand := false
		for _, x := range recorded {
			if len(strong) == 1 && x.InvoiceID == strong[0].Invoice.ID && x.Direction == strong[0].Invoice.Direction {
				enteredByHand = true
			}
		}
		if len(strong) == 1 && referenceCount == 1 && !revoked && !allocated && !previouslyTreated && twin == nil && !withIncome[b.ID] && !enteredByHand {
			target := strong[0].Invoice
			_, e = s.RecordPayment(store.Payment{InvoiceID: target.ID, Direction: target.Direction, BookingID: b.ID, Source: b.Source, Reason: "Automatischer Bankabgleich: " + strings.Join(strong[0].Reasons, ", ")})
			if e != nil {
				return r, e
			}
			r.Automatic++
			o, err = s.Payments()
			if err != nil {
				return r, err
			}
			continue
		}
		scale, _ := model.CurrencyScale(b.Data.Currency)
		r.Pending = append(r.Pending, BookingReview{Booking: b, Remaining: left.StringFixed(scale), Suggestions: suggestions, Expenses: expenseSuggestions(b, left, expenses), Incomes: incomeSuggestions(b, left, incomes), Recorded: recorded, Twin: twin})
	}
	r.Overview = o
	return r, nil
}
func (s *InvoiceService) InstallmentPlan(id string) (store.InstallmentPlan, error) {
	return s.store.InstallmentPlan(id)
}
func (s *InvoiceService) PreviewInstallments(id, rate, first string) (store.InstallmentPlan, error) {
	return s.store.PreviewInstallments(id, rate, first)
}
func (s *InvoiceService) SaveInstallmentPlan(p store.InstallmentPlan) error {
	recordUse("ratenplan")
	if p.InvoiceID == "" {
		return errors.New("Wähle eine Kundenrechnung aus.")
	}
	return s.store.SaveInstallmentPlan(p)
}

func (s *InvoiceService) SetBookingTreatment(id, kind, note string) error {
	rows, err := s.PaymentBookings()
	if err != nil {
		return err
	}
	for _, b := range rows {
		if b.ID == id {
			return s.store.SaveBookingTreatment(store.BookingTreatment{BookingID: id, Kind: kind, Note: note})
		}
	}
	return errors.New("Bankumsatz nicht gefunden.")
}
