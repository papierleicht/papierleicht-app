package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// Cash limits for payments on an invoice and the documents linked to it. The
// app only points them out; it never stops a payment from being recorded.
const (
	// cashLimit is the amount both rules start at, in euro.
	//
	// Until 09.07.2027: dealers in goods have due-diligence duties for
	// transactions "bei welchen sie Barzahlungen über mindestens 10 000 Euro
	// ... tätigen oder entgegennehmen" (§ 10 Abs. 6a Nr. 1 Buchst. c,
	// § 4 Abs. 5 Nr. 1 Buchst. c GwG), so the amount itself counts.
	//
	// From 10.07.2027: persons trading in goods or providing services may
	// accept or make cash payments "only up to an amount of EUR 10 000",
	// also across linked operations (Art. 80 Abs. 1 Verordnung (EU)
	// 2024/1624), so only more than the amount counts.
	cashLimit = "10000.00"
	// cashBanFrom is the day Verordnung (EU) 2024/1624, Art. 80 included,
	// applies from: 10 July 2027. Payments up to the day before follow the
	// GwG rule above.
	cashBanFrom = "2027-07-10"
)

// Rules a CashNotice names.
const (
	CashRuleDueDiligence = "due-diligence"
	CashRuleBan          = "ban"
)

// CashNotice points out that the cash on an invoice and its linked documents,
// a receipt or any set of documents reached a legal limit. It is a hint,
// never a block.
type CashNotice struct {
	// Rule is CashRuleDueDiligence (GwG, until 09.07.2027) or CashRuleBan
	// (Art. 80 Verordnung (EU) 2024/1624, from 10.07.2027).
	Rule string `json:"rule"`
	// Received says the limit was reached by cash taken in, not paid out.
	Received bool `json:"received"`
	// Total is all cash of that direction on the documents, in euro.
	Total string `json:"total"`
	// Date and PaymentID name the payment with which the limit was reached;
	// for a receipt, PaymentID is the receipt's ID.
	Date      string `json:"date"`
	PaymentID string `json:"paymentId"`
	// Invoices is the number of documents counted together.
	Invoices int `json:"invoices"`
	// Title and Message are the text shown to the user. General is the part
	// of Message that states the rule, without the documents and amounts.
	Title   string `json:"title"`
	Message string `json:"message"`
	General string `json:"general"`
}

// CashRuleOn is the rule a cash payment on that day falls under:
// CashRuleDueDiligence up to 09.07.2027, CashRuleBan from 10.07.2027.
func CashRuleOn(date string) string {
	if date < cashBanFrom {
		return CashRuleDueDiligence
	}
	return CashRuleBan
}

// CashRuleText is the title and the general wording of a rule, as the
// notices show them. It names the rule and its exceptions in general and
// says that papierleicht does not check whether it applies.
func CashRuleText(rule string) (title, general string) {
	if rule == CashRuleBan {
		return "Barzahlung über 10.000 €", "Seit dem 10.07.2027 dürfen Unternehmen Barzahlungen über 10.000 € nach Art. 80 der Verordnung (EU) 2024/1624 weder entgegennehmen noch leisten, auch nicht verteilt auf verbundene Vorgänge. Es gibt Ausnahmen, etwa für Zahlungen zwischen Privatpersonen oder Einzahlungen in den Räumen einer Bank. Ob das Verbot für dich gilt, prüft papierleicht nicht."
	}
	return "Barzahlungen ab 10.000 €", "Für Händler von Gütern gelten bei Barzahlungen ab 10.000 € Sorgfaltspflichten nach § 10 Abs. 6a des Geldwäschegesetzes, etwa die Identifizierung des Vertragspartners. Es gibt Ausnahmen und Besonderheiten. Ob die Pflichten für dich gelten, prüft papierleicht nicht."
}

// CashCheck is what the cash on a set of documents comes to: the totals per
// direction, each payment with the rule of its day, and the notice of the
// limit reached, if any.
type CashCheck struct {
	Received string            `json:"received"`
	Paid     string            `json:"paid"`
	Payments []CashRulePayment `json:"payments"`
	// Notice is set when the cash of one direction reached a limit.
	Notice *CashNotice `json:"notice"`
}

// CashRulePayment is a cash payment with the rule of its day (CashRuleOn).
type CashRulePayment struct {
	store.CashPayment
	Rule string `json:"rule"`
}

// checkCashLimit applies the rule of the day of the payment that reaches the
// limit, with the text for an invoice and its linked documents.
func checkCashLimit(sum store.CashSum, invoices int) *CashNotice {
	return checkCash(sum, invoices, invoiceScope(invoices))
}

// checkCash applies the rule of the day of the payment that reaches the
// limit. A ban found in either direction comes before a due-diligence hint.
// scope names the documents in the text, such as "zu dieser Rechnung".
func checkCash(sum store.CashSum, documents int, scope string) *CashNotice {
	limit, _ := decimal.NewFromString(cashLimit)
	var found *CashNotice
	for _, received := range []bool{true, false} {
		total, _ := decimal.NewFromString(sum.Paid)
		if received {
			total, _ = decimal.NewFromString(sum.Received)
		}
		running := decimal.Zero
		var diligence, ban *CashNotice
		for _, c := range sum.Payments {
			if c.Received != received {
				continue
			}
			amount, _ := decimal.NewFromString(c.Amount)
			running = running.Add(amount.Abs())
			notice := &CashNotice{Received: received, Total: total.StringFixed(2), Date: c.Date, PaymentID: c.ID, Invoices: documents}
			switch {
			case CashRuleOn(c.Date) == CashRuleDueDiligence && diligence == nil && running.GreaterThanOrEqual(limit):
				notice.Rule, diligence = CashRuleDueDiligence, notice
			case CashRuleOn(c.Date) == CashRuleBan && ban == nil && running.GreaterThan(limit):
				notice.Rule, ban = CashRuleBan, notice
			}
		}
		for _, candidate := range []*CashNotice{ban, diligence} {
			if candidate == nil {
				continue
			}
			if found == nil || candidate.Rule == CashRuleBan && found.Rule != CashRuleBan {
				found = candidate
			}
			break
		}
	}
	if found != nil {
		found.Title, found.Message, found.General = cashNoticeText(*found, scope)
	}
	return found
}

// invoiceScope names an invoice and the documents linked to it.
func invoiceScope(invoices int) string {
	switch {
	case invoices == 2:
		return "zu dieser Rechnung und einem mit ihr verknüpften Beleg"
	case invoices > 2:
		return fmt.Sprintf("zu dieser Rechnung und %d mit ihr verknüpften Belegen", invoices-1)
	}
	return "zu dieser Rechnung"
}

// documentScope names any set of documents: one invoice or receipt by its
// kind, several as documents.
func documentScope(refs []store.InvoiceRef) string {
	switch {
	case len(refs) > 1:
		return "zu diesen Belegen"
	case len(refs) == 1 && refs[0].Direction == store.RefExpense:
		return "zu dieser Ausgabe"
	}
	return "zu dieser Rechnung"
}

func cashNoticeText(n CashNotice, scope string) (title, message, general string) {
	way := "bar geleistet"
	if n.Received {
		way = "bar erhalten"
	}
	total := germanAmount(n.Total, "EUR")
	title, general = CashRuleText(n.Rule)
	if n.Rule == CashRuleBan {
		message = fmt.Sprintf("%s hast du %s %s, mehr als 10.000 € ab der Zahlung vom %s. %s", capitalize(scope), total, way, germanDay(n.Date), general)
	} else {
		message = fmt.Sprintf("%s hast du %s %s, die Schwelle von 10.000 € ist mit der Zahlung vom %s erreicht. %s", capitalize(scope), total, way, germanDay(n.Date), general)
	}
	return title, message, general
}

func capitalize(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// CashLimit checks the cash on an invoice and the documents linked to it.
// It returns nil when no limit is reached.
func (s *InvoiceService) CashLimit(direction, invoiceID string) (*CashNotice, error) {
	return s.cashLimit(store.InvoiceRef{Direction: direction, ID: invoiceID})
}

// CashLimitPreview checks the same as if the payment were saved, before it
// is: the form shows the notice while the user decides. It saves nothing.
func (s *InvoiceService) CashLimitPreview(p store.Payment) (*CashNotice, error) {
	if p.Method != model.PaymentCash || p.Source != "manual" {
		return nil, nil
	}
	if _, err := time.Parse(time.DateOnly, p.Date); err != nil {
		return nil, nil
	}
	amount, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(p.Amount), ",", "."))
	if err != nil || amount.IsZero() {
		return nil, nil
	}
	p.ID, p.CreatedAt, p.RevokedAt, p.Amount = "preview", "9999", "", amount.String()
	return s.cashLimit(store.InvoiceRef{Direction: p.Direction, ID: p.InvoiceID}, p)
}

// ExpenseCashLimit checks a receipt with the values of the form, saved or
// not: paid in cash, its gross amount counts as cash paid out on the day it
// was paid. It saves nothing and never blocks the receipt.
func (s *InvoiceService) ExpenseCashLimit(x store.Expense) (*CashNotice, error) {
	x.Gross = strings.ReplaceAll(strings.TrimSpace(x.Gross), ",", ".")
	x.CancelledAt = ""
	if _, err := time.Parse(time.DateOnly, x.PaidDate); err != nil {
		return nil, nil
	}
	cash, ok := store.ExpenseCash(x)
	if !ok {
		return nil, nil
	}
	ref := store.InvoiceRef{Direction: store.RefExpense, ID: x.ID}
	refs := []store.InvoiceRef{ref}
	if x.ID != "" {
		var err error
		if refs, err = s.store.LinkedInvoices(ref); err != nil {
			return nil, err
		}
	}
	// The stored receipt gives way to the values in the form.
	others := []store.InvoiceRef{}
	for _, r := range refs {
		if r != ref {
			others = append(others, r)
		}
	}
	sum, err := s.store.CashSum(others)
	if err != nil {
		return nil, err
	}
	cash.ID = firstNonEmpty(x.ID, "preview")
	return checkCash(sum.With(cash), len(refs), documentScope(refs)), nil
}

// CashCheck adds up the cash on any set of documents (issued and received
// invoices and receipts, store.InvoiceRef) and applies the rules: the
// totals per direction, each payment with the rule of its day, and the
// notice of a limit reached, worded for these documents. Unlike CashLimit
// it does not follow linked documents, so a program can decide which
// documents belong together.
//
//wails:ignore
func (s *InvoiceService) CashCheck(refs []store.InvoiceRef, extra ...store.Payment) (CashCheck, error) {
	sum, err := s.store.CashSum(refs, extra...)
	if err != nil {
		return CashCheck{}, err
	}
	check := CashCheck{Received: sum.Received, Paid: sum.Paid, Payments: make([]CashRulePayment, 0, len(sum.Payments))}
	for _, c := range sum.Payments {
		check.Payments = append(check.Payments, CashRulePayment{CashPayment: c, Rule: CashRuleOn(c.Date)})
	}
	check.Notice = checkCash(sum, len(refs), documentScope(refs))
	return check, nil
}

func (s *InvoiceService) cashLimit(ref store.InvoiceRef, extra ...store.Payment) (*CashNotice, error) {
	if ref.ID == "" {
		return nil, errors.New("Die Rechnung fehlt.")
	}
	refs, err := s.store.LinkedInvoices(ref)
	if err != nil {
		return nil, err
	}
	sum, err := s.store.CashSum(refs, extra...)
	if err != nil {
		return nil, err
	}
	return checkCashLimit(sum, len(refs)), nil
}
