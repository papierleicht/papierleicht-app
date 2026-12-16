package model

// Quote is an offer (Angebot) to a customer. Document reuses the invoice draft
// for parties, positions, tax treatment, adjustments and notes, so quotes share
// the invoice calculation. A quote is never an invoice and has no e-invoice XML.
//
// Status is draft, sent, accepted, rejected or converted. "expired" is derived
// from ValidUntil for sent quotes and never stored, and so is "partial" for an
// accepted quote with advance invoices (QuotePartial).
//
// InvoiceID is the invoice that bills the whole quote or what is left of it
// after the advances. Advance invoices name their quote themselves
// (InvoiceDraft.QuoteID); a quote can have several.
type Quote struct {
	AutomaticNumber bool         `json:"automaticNumber,omitempty"`
	ID              string       `json:"id"`
	Number          string       `json:"number"`
	Status          string       `json:"status"`
	ValidUntil      string       `json:"validUntil"`
	InvoiceID       string       `json:"invoiceId,omitempty"`
	SentAt          string       `json:"sentAt,omitempty"`
	DecidedAt       string       `json:"decidedAt,omitempty"`
	ConvertedAt     string       `json:"convertedAt,omitempty"`
	Document        InvoiceDraft `json:"document"`
	CreatedAt       string       `json:"createdAt"`
	UpdatedAt       string       `json:"updatedAt"`
}

type QuoteSummary struct {
	ID            string `json:"id"`
	Number        string `json:"number"`
	CustomerID    string `json:"customerId"`
	CustomerName  string `json:"customerName"`
	IssueDate     string `json:"issueDate"`
	ValidUntil    string `json:"validUntil"`
	Status        string `json:"status"`
	Gross         string `json:"gross"`
	InvoiceID     string `json:"invoiceId"`
	InvoiceNumber string `json:"invoiceNumber"`
	UpdatedAt     string `json:"updatedAt"`
	// MailedAt is the latest successful e-mail delivery (empty if none).
	MailedAt string `json:"mailedAt,omitempty"`
	// Advances are the advance invoices made from the quote, oldest first.
	Advances []QuoteAdvance `json:"advances,omitempty"`
	// Remaining is what the advances leave of the quote's gross, set while the
	// quote is accepted and not billed in full.
	Remaining string `json:"remaining,omitempty"`
}

// QuoteAdvance is an advance invoice made from a quote, as the quote shows it.
type QuoteAdvance struct {
	ID string `json:"id"`
	// Number is empty while the advance invoice is a draft.
	Number    string `json:"number"`
	IssueDate string `json:"issueDate"`
	Gross     string `json:"gross"`
	// Status is "draft", "issued" (not paid in full yet) or "paid".
	Status string `json:"status"`
}

// QuotePartial is the status of an accepted quote with advance invoices but
// without the invoice over the rest ("Teilweise abgerechnet").
const QuotePartial = "partial"

type QuoteView struct {
	Quote      Quote            `json:"quote"`
	Company    Company          `json:"company"`
	Totals     Totals           `json:"totals"`
	LineTotals []string         `json:"lineTotals"`
	Validation ValidationResult `json:"validation"`
	// InvoiceNumber names the linked invoice for display; empty while it is a draft.
	InvoiceNumber string `json:"invoiceNumber,omitempty"`
	// Advances and Remaining as in QuoteSummary.
	Advances  []QuoteAdvance `json:"advances,omitempty"`
	Remaining string         `json:"remaining,omitempty"`
}

// EffectiveQuoteStatus reports a sent quote past its validity as expired.
// Dates use the ISO format, so string comparison orders them correctly.
func EffectiveQuoteStatus(status, validUntil, today string) string {
	if status == "sent" && validUntil != "" && validUntil < today {
		return "expired"
	}
	return status
}

// BilledQuoteStatus reports an accepted quote with advance invoices as partly
// billed. Like "expired" it is derived and never stored.
func BilledQuoteStatus(status string, advances int) string {
	if status == "accepted" && advances > 0 {
		return QuotePartial
	}
	return status
}
