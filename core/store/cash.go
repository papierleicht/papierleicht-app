package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// InvoiceRef names a document that payments belong to: an issued invoice
// ("outgoing"), a received invoice ("incoming") or a receipt captured by
// hand (RefExpense).
type InvoiceRef struct {
	Direction string `json:"direction"`
	ID        string `json:"id"`
}

// RefExpense is the Direction of an InvoiceRef that names a receipt
// captured by hand (Expense). Its payment is the receipt itself: paid on
// PaidDate with its gross amount, the way PaidWith says.
const RefExpense = "expense"

// CashPayment is a payment PaymentCash counts as cash, or a receipt paid in
// cash, with the way the money went: Received is cash taken in, otherwise
// cash paid out.
type CashPayment struct {
	// Document is the invoice or receipt the payment belongs to.
	Document InvoiceRef `json:"document"`
	// ID is the payment's ID, or the receipt's ID for a receipt.
	ID   string `json:"id"`
	Date string `json:"date"`
	// Amount is the cash in euro, always positive: Received says its way.
	Amount   string `json:"amount"`
	Received bool   `json:"received"`
	// Derived marks a payment that records no method of its own and counts
	// as cash by PaymentCash.
	Derived bool `json:"derived"`
	// Payment is the ledger entry of a payment on an invoice; it is empty
	// for a receipt.
	Payment Payment `json:"payment"`
	// recorded orders payments of the same day.
	recorded string
}

// CashSum adds up the cash payments on a set of documents.
type CashSum struct {
	// Received and Paid are the totals in euro of cash taken in and paid out.
	Received string `json:"received"`
	Paid     string `json:"paid"`
	// Payments are the payments counted, oldest first.
	Payments []CashPayment `json:"payments"`
}

// ExpenseCash is the cash a receipt stands for: its gross amount, paid out
// on PaidDate, when it was paid in cash and is not cancelled. Gross is in
// euro also for a receipt in foreign currency.
func ExpenseCash(x Expense) (CashPayment, bool) {
	gross, err := decimal.NewFromString(x.Gross)
	if x.CancelledAt != "" || x.PaidWith != PaidCash || x.PaidDate == "" || err != nil || !gross.IsPositive() {
		return CashPayment{}, false
	}
	return CashPayment{Document: InvoiceRef{Direction: RefExpense, ID: x.ID}, ID: x.ID, Date: x.PaidDate, Amount: gross.StringFixed(2), recorded: x.CreatedAt}, true
}

// IncomeCash is the cash an income without an invoice stands for.
func IncomeCash(x Income) (CashPayment, bool) {
	gross, err := decimal.NewFromString(x.Gross)
	if x.CancelledAt != "" || x.Way() != PaidCash || x.Date == "" || err != nil || !gross.IsPositive() {
		return CashPayment{}, false
	}
	return CashPayment{ID: x.ID, Date: x.Date, Amount: gross.StringFixed(2), Received: true, recorded: x.CreatedAt}, true
}

// With adds a payment that is not stored, such as the one a form is about
// to save, and keeps the order and the totals.
func (c CashSum) With(p CashPayment) CashSum {
	return cashTotals(append(append([]CashPayment{}, c.Payments...), p))
}

// cashTotals sorts the payments, oldest first, and adds them up by way.
func cashTotals(list []CashPayment) CashSum {
	received, paid := decimal.Zero, decimal.Zero
	for _, p := range list {
		amount, _ := decimal.NewFromString(p.Amount)
		if p.Received {
			received = received.Add(amount.Abs())
		} else {
			paid = paid.Add(amount.Abs())
		}
	}
	sortCash(list)
	return CashSum{Received: received.StringFixed(2), Paid: paid.StringFixed(2), Payments: list}
}

func sortCash(list []CashPayment) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		return a.recorded < b.recorded
	})
}

// CashSum adds up the cash on any set of documents: issued and received
// invoices and receipts captured by hand, in any mix. On invoices it counts
// payments that PaymentCash counts as cash, recorded or derived, that are
// not revoked and are in euro; a receipt counts with ExpenseCash. Extra
// payments that are not stored yet count as well, so a form can show what
// saving one would lead to. Refunds count in the direction the money went,
// not against the payment they refund.
func (s *Store) CashSum(refs []InvoiceRef, extra ...Payment) (CashSum, error) {
	sum := cashTotals([]CashPayment{})
	list := []CashPayment{}
	payments, err := readPayments(s.db)
	if err != nil {
		return sum, err
	}
	wanted, receipts := map[string]bool{}, map[string]bool{}
	for _, r := range refs {
		if r.Direction == RefExpense {
			receipts[r.ID] = true
			continue
		}
		wanted[meansKey(r.Direction, r.ID)] = true
	}
	var selected []Payment
	for _, p := range append(payments, extra...) {
		if wanted[meansKey(p.Direction, p.InvoiceID)] && p.RevokedAt == "" && p.Currency == "EUR" {
			selected = append(selected, p)
		}
	}
	means, err := paymentMeans(s.db, selected)
	if err != nil {
		return sum, err
	}
	credits := map[string]bool{}
	for _, p := range selected {
		cash, derived := PaymentCash(p, means[meansKey(p.Direction, p.InvoiceID)])
		if !cash {
			continue
		}
		amount, err := decimal.NewFromString(p.Amount)
		if err != nil || amount.IsZero() {
			continue
		}
		key := meansKey(p.Direction, p.InvoiceID)
		credit, known := credits[key]
		if !known {
			if credit, err = creditDocument(s.db, p.Direction, p.InvoiceID); err != nil {
				return sum, err
			}
			credits[key] = credit
		}
		// Money comes in on an issued invoice and goes out on a received
		// one; credit notes and negative amounts turn it around.
		in := (p.Direction == "outgoing") != amount.IsNegative() != credit
		list = append(list, CashPayment{Document: InvoiceRef{Direction: p.Direction, ID: p.InvoiceID}, ID: p.ID, Date: p.Date, Amount: amount.Abs().StringFixed(2), Received: in, Derived: derived, Payment: p, recorded: p.CreatedAt})
	}
	if len(receipts) > 0 {
		expenses, err := readExpenses(s.db)
		if err != nil {
			return sum, err
		}
		for _, x := range expenses {
			if c, ok := ExpenseCash(x); ok && receipts[x.ID] {
				list = append(list, c)
			}
		}
	}
	return cashTotals(list), nil
}

// creditDocument tells credit notes apart: issued ones by their kind,
// received ones by their type code (BT-3, 381).
func creditDocument(q rowQuerier, direction, id string) (bool, error) {
	var credit int
	var err error
	if direction == "outgoing" {
		err = q.QueryRow(`SELECT COALESCE(json_extract(data,'$.kind'),'')='credit-note' FROM invoices WHERE id=?`, id).Scan(&credit)
	} else {
		err = q.QueryRow(`SELECT COALESCE(json_extract(data,'$.inspection.documentType'),0)=381 FROM received_invoices WHERE id=?`, id).Scan(&credit)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return credit == 1, err
}

// LinkedInvoices is an invoice together with every document linked to it,
// directly or through others. Issued documents are linked by the invoice a
// credit note or correction corrects, by the preceding invoice number they
// name (BG-3) and by the advance invoices a remainder invoice takes over. Received documents are linked by the preceding invoices they
// name, if the same supplier's invoice with that number was received.
// Documents of the other direction are never linked, and a receipt captured
// by hand (RefExpense) is linked to nothing. The result starts with the
// document itself.
func (s *Store) LinkedInvoices(ref InvoiceRef) ([]InvoiceRef, error) {
	var edges [][2]string
	switch ref.Direction {
	case RefExpense:
	case "outgoing":
		rows, err := s.db.Query(`SELECT id,number,data FROM invoices WHERE status<>'draft'`)
		if err != nil {
			return nil, err
		}
		type issued struct {
			id, number, corrects, preceding string
			advances                        []string
		}
		var list []issued
		for rows.Next() {
			var v issued
			var raw []byte
			if err = rows.Scan(&v.id, &v.number, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			var d struct {
				CorrectsInvoiceID      string `json:"correctsInvoiceId"`
				PrecedingInvoiceNumber string `json:"precedingInvoiceNumber"`
				FinalBilling           *struct {
					Advances []struct {
						InvoiceID string `json:"invoiceId"`
					} `json:"advances"`
				} `json:"finalBilling"`
			}
			if err = json.Unmarshal(raw, &d); err != nil {
				rows.Close()
				return nil, err
			}
			v.corrects, v.preceding = d.CorrectsInvoiceID, strings.TrimSpace(d.PrecedingInvoiceNumber)
			if d.FinalBilling != nil {
				for _, a := range d.FinalBilling.Advances {
					if a.InvoiceID != "" {
						v.advances = append(v.advances, a.InvoiceID)
					}
				}
			}
			list = append(list, v)
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
		byNumber := map[string]string{}
		for _, v := range list {
			if v.number != "" {
				byNumber[v.number] = v.id
			}
		}
		for _, v := range list {
			if v.corrects != "" {
				edges = append(edges, [2]string{v.id, v.corrects})
			}
			if other, ok := byNumber[v.preceding]; ok && v.preceding != "" {
				edges = append(edges, [2]string{v.id, other})
			}
			for _, advance := range v.advances {
				edges = append(edges, [2]string{v.id, advance})
			}
		}
	case "incoming":
		rows, err := s.db.Query(`SELECT data FROM received_invoices`)
		if err != nil {
			return nil, err
		}
		var list []model.ReceivedInvoice
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				rows.Close()
				return nil, err
			}
			var v model.ReceivedInvoice
			if err = json.Unmarshal(raw, &v); err != nil {
				rows.Close()
				return nil, err
			}
			if v.Status != "misimport" {
				list = append(list, v)
			}
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
		fold := func(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }
		byNumber := map[string]string{}
		for _, v := range list {
			supplier, number := fold(v.Inspection.SellerName), fold(v.Inspection.InvoiceNumber)
			if supplier != "" && number != "" {
				byNumber[supplier+"\x00"+number] = v.ID
			}
		}
		for _, v := range list {
			for _, preceding := range v.Inspection.PrecedingInvoices {
				if other, ok := byNumber[fold(v.Inspection.SellerName)+"\x00"+fold(preceding.Number)]; ok && other != v.ID {
					edges = append(edges, [2]string{v.ID, other})
				}
			}
		}
	default:
		return nil, errors.New("Ungültige Rechnungsart.")
	}
	neighbours := map[string][]string{}
	for _, e := range edges {
		neighbours[e[0]] = append(neighbours[e[0]], e[1])
		neighbours[e[1]] = append(neighbours[e[1]], e[0])
	}
	out := []InvoiceRef{ref}
	seen := map[string]bool{ref.ID: true}
	for i := 0; i < len(out); i++ {
		for _, next := range neighbours[out[i].ID] {
			if !seen[next] {
				seen[next] = true
				out = append(out, InvoiceRef{Direction: ref.Direction, ID: next})
			}
		}
	}
	return out, nil
}
