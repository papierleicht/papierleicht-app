package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// JournalPart is one invoice a bank booking was split on.
type JournalPart struct {
	RefID   string `json:"refId"`
	Number  string `json:"number"`
	Partner string `json:"partner"`
	Amount  string `json:"amount"`
}

// JournalEntry is one line of the journal: a movement of money with what it
// was assigned to.
type JournalEntry struct {
	// Key is unique within the journal.
	Key string `json:"key"`
	// Kind is "payment", "expense", "income", "treatment" or "open".
	Kind string `json:"kind"`
	// ID is the payment, invoice, receipt, income or booking; RefID the
	// invoice of a payment and Direction its side ("outgoing" or "incoming").
	ID        string `json:"id"`
	RefID     string `json:"refId"`
	Direction string `json:"direction"`
	BookingID string `json:"bookingId"`
	Date      string `json:"date"`
	Account   string `json:"account"`
	Partner   string `json:"partner"`
	Text      string `json:"text"`
	Number    string `json:"number"`
	// Group is "in" (Betriebseinnahme), "out" (Betriebsausgabe), "other"
	// (no income or expense) or "open" (not assigned yet).
	Group    string `json:"group"`
	Category string `json:"category"`
	// Amount is signed as on the bank statement: money in is positive.
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	// Parts are the invoices a payment settled: several when one bank booking
	// paid more than one invoice. Other kinds have none.
	Parts []JournalPart `json:"parts"`
	// Proof is what proves the entry: "document", "self" (Eigenbeleg),
	// "statement" (the bank statement suffices) or "" while a document is
	// missing.
	Proof string `json:"proof"`
}

// Journal lists everything that moved money in the period, newest first:
// payments, receipts, incomes and bank bookings without any of them. A bank
// booking stands once, also when it paid several invoices. What is not paid
// yet has not moved money and stays with the invoices and receipts.
func (s *InvoiceService) Journal(from, to string) ([]JournalEntry, error) {
	if err := validPeriod(from, to); err != nil {
		return nil, err
	}
	in, err := s.loadFinanceInput(from, to)
	if err != nil {
		return nil, err
	}
	categories, err := s.store.ReceivedCategories()
	if err != nil {
		return nil, err
	}
	return buildJournal(in, categories), nil
}

// JournalTasks lists what still waits for the user, of all years: bank
// bookings not assigned yet and entries without a document.
func (s *InvoiceService) JournalTasks() ([]JournalEntry, error) {
	in, err := s.loadFinanceInput("0001-01-01", "9999-12-31")
	if err != nil {
		return nil, err
	}
	categories, err := s.store.ReceivedCategories()
	if err != nil {
		return nil, err
	}
	out := []JournalEntry{}
	for _, e := range buildJournal(in, categories) {
		if e.Kind == "open" || e.Proof == "" && (e.Kind == "expense" || e.Kind == "income") {
			out = append(out, e)
		}
	}
	return out, nil
}

// JournalSince is the year of the earliest entry, for the choice of years.
func (s *InvoiceService) JournalSince() (int, error) {
	today := time.Now().Format(time.DateOnly)
	in, err := s.loadFinanceInput(today, today)
	if err != nil {
		return 0, err
	}
	first := firstRecord(in, today)
	for _, x := range in.Expenses {
		if x.PaidDate != "" && x.PaidDate < first {
			first = x.PaidDate
		}
	}
	return yearOf(first), nil
}

func expenseProof(x store.Expense) string {
	switch {
	case x.FileSum != "" || x.ReceivedID != "" || x.LegacyID != "":
		return "document"
	case x.SelfProof:
		return "self"
	case statementProves(x):
		return "statement"
	}
	return ""
}

func incomeProof(x store.Income) string {
	switch {
	case x.FileSum != "" || x.LegacyID != "":
		return "document"
	case x.SelfProof:
		return "self"
	}
	return ""
}

// joinName adds a name to a list unless it is empty or already in there.
func joinName(list, name string) string {
	switch {
	case name == "" || strings.Contains(", "+list+", ", ", "+name+", "):
		return list
	case list == "":
		return name
	}
	return list + ", " + name
}

func buildJournal(in financeInput, categories map[string]store.ReceivedCategory) []JournalEntry {
	out := []JournalEntry{}
	issued := map[string]issuedTax{}
	for _, v := range in.Issued {
		issued[v.ID] = v
	}
	received := map[string]model.ReceivedInvoice{}
	for _, v := range in.Received {
		received[v.ID] = v
	}
	accountOf := map[string]string{}
	for _, b := range in.Bookings {
		accountOf[b.ID] = firstNonEmpty(in.AccountNames[b.AccountID], b.AccountID)
	}
	// The payments of one bank booking are one movement of money.
	merged := map[string]int{}
	for _, p := range in.Overview.Payments {
		amount, err := decimal.NewFromString(p.Amount)
		if p.RevokedAt != "" || !inPeriod(p.Date, in.From, in.To) || err != nil {
			continue
		}
		e := JournalEntry{Key: "payment:" + p.ID, Kind: "payment", ID: p.ID, RefID: p.InvoiceID, Direction: p.Direction, BookingID: p.BookingID, Date: p.Date, Account: accountOf[p.BookingID], Currency: p.Currency, Group: "in", Text: p.Reason, Proof: "document"}
		if p.Direction == "outgoing" {
			v := issued[p.InvoiceID]
			e.Number, e.Partner, e.Category = v.Number, v.Partner, "Kundenrechnung"
			if v.Credit {
				amount, e.Category = amount.Neg(), "Gutschrift an Kunden"
			}
		} else {
			v := received[p.InvoiceID]
			e.Group, e.Number, e.Partner, e.Category = "out", v.Inspection.InvoiceNumber, firstNonEmpty(v.Inspection.SellerName, v.Filename), "Eingangsrechnung"
			if c := categories[p.InvoiceID].Category; c != "" {
				e.Category = categoryLabel(c)
			}
			if !in.ReceivedTax[p.InvoiceID].Credit {
				amount = amount.Neg()
			}
		}
		scale, err := model.CurrencyScale(p.Currency)
		if err != nil {
			continue
		}
		e.Amount = amount.StringFixed(scale)
		part := JournalPart{RefID: e.RefID, Number: e.Number, Partner: e.Partner, Amount: e.Amount}
		at, known := merged[p.BookingID+"|"+p.Direction]
		if p.BookingID == "" || !known {
			if p.BookingID != "" {
				merged[p.BookingID+"|"+p.Direction] = len(out)
			}
			e.Parts = []JournalPart{part}
			out = append(out, e)
			continue
		}
		first := &out[at]
		sum, _ := decimal.NewFromString(first.Amount)
		first.Amount = sum.Add(amount).StringFixed(scale)
		first.Parts = append(first.Parts, part)
		first.Text = fmt.Sprintf("auf %d Rechnungen aufgeteilt", len(first.Parts))
		first.Number, first.Partner = joinName(first.Number, e.Number), joinName(first.Partner, e.Partner)
		if first.Category != e.Category {
			first.Category = "Mehrere Kategorien"
		}
	}
	captured := map[string]bool{}
	for _, x := range in.Expenses {
		captured[x.BookingID] = true
	}
	for _, x := range in.Expenses {
		// Recorded but not paid yet, it stays with the receipts.
		gross, err := decimal.NewFromString(x.Gross)
		if x.PaidDate == "" || !inPeriod(x.PaidDate, in.From, in.To) || err != nil {
			continue
		}
		out = append(out, JournalEntry{Key: "expense:" + x.ID, Kind: "expense", ID: x.ID, BookingID: x.BookingID, Date: x.PaidDate, Account: firstNonEmpty(accountOf[x.BookingID], expensePaidNotes[x.PaidWith]), Partner: x.Supplier, Text: x.Note,
			Number: firstNonEmpty(x.DocumentNumber, x.Number), Group: "out", Category: categoryLabel(x.Category), Amount: money(gross.Neg()), Currency: "EUR",
			Proof: expenseProof(x)})
	}
	for _, x := range in.Incomes {
		gross, err := decimal.NewFromString(x.Gross)
		if !inPeriod(x.Date, in.From, in.To) || err != nil {
			continue
		}
		e := JournalEntry{Key: "income:" + x.ID, Kind: "income", ID: x.ID, BookingID: x.BookingID, Date: x.Date, Account: firstNonEmpty(accountOf[x.BookingID], incomePaidNotes[x.Way()]), Partner: x.Partner, Text: x.Note, Number: firstNonEmpty(x.DocumentNumber, x.Number),
			Group: "in", Category: incomeKindLabels[x.Kind], Amount: money(gross), Currency: "EUR", Proof: incomeProof(x)}
		if x.FromSupplier() {
			e.Group = "out"
		}
		out = append(out, e)
	}
	for _, b := range in.Bookings {
		if !inPeriod(b.Data.BookingDate, in.From, in.To) || captured[b.ID] {
			continue
		}
		scale, err := model.CurrencyScale(b.Data.Currency)
		if err != nil {
			continue
		}
		e := JournalEntry{Key: "booking:" + b.ID, ID: b.ID, BookingID: b.ID, Date: b.Data.BookingDate, Account: accountOf[b.ID], Partner: b.Data.CounterpartyName, Text: b.Data.Description, Currency: b.Data.Currency}
		if t := in.Treatments[b.ID]; t.Kind != "" {
			e.Kind, e.Proof = "treatment", "statement"
			if t.Note != "" {
				e.Text = t.Note
			}
			// A split booking stands once per part, so that each part counts
			// in its own group.
			for i, x := range bookingShares(b, t) {
				part := e
				part.Group, part.Category, part.Amount = "other", treatmentLabels[x.Kind], x.Amount.StringFixed(scale)
				if x.Split {
					part.Key = fmt.Sprintf("%s#%d", e.Key, i+1)
					part.Text = strings.TrimSpace(shareNote(x, b) + ". " + e.Text)
				}
				// Only Umsatzsteuer counts in the EÜR; Gewerbesteuer never does.
				if x.Kind == "vat" {
					part.Group = "out"
					if x.Amount.IsPositive() {
						part.Group = "in"
					}
				}
				out = append(out, part)
			}
			continue
		}
		left, err := bookingUnallocated(b, in.Overview.Payments, in.Incomes)
		if err != nil || left.IsZero() {
			continue
		}
		e.Kind, e.Group, e.Category, e.Amount = "open", "open", "Nicht zugeordnet", left.StringFixed(scale)
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}
