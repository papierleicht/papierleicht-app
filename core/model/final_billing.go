package model

// A final invoice (Schlussrechnung, § 14 Abs. 5 Satz 2 UStG) or a remainder
// invoice (Restrechnung, Abschnitt 14.8 Abs. 11 UStAE) settles a supply that
// advance invoices paid in part. FinalBilling names those advances and, once the
// invoice is issued, keeps what it took over from each.
const (
	// FinalModeFinal states the whole supply and deducts the advances.
	FinalModeFinal = "final"
	// FinalModeRemainder states only what is left.
	FinalModeRemainder = "remainder"
)

// What a credit note on a remainder invoice does, see InvoiceDraft.RemainderEffect.
// A cut of the price is no cancellation (§ 17 Abs. 1 UStG): the supply was made
// and billed, so the advances stay with the remainder invoice.
const (
	// RemainderCancel takes the remainder invoice back: its advances are free again.
	RemainderCancel = "cancel"
	// RemainderReduce lowers the price: the advances stay taken over.
	RemainderReduce = "reduce"
)

// FinalBilling is set on a draft by the user and completed by the service when
// the invoice is issued. Only InvoiceID of each advance and the mode come from
// the user; every other value is calculated from the documents and payments at
// that moment and is the record of what the issued invoice took over.
type FinalBilling struct {
	Mode string `json:"mode"`
	// Construction asks for the construction invoice types (877 instead of 380),
	// only when the user chooses it.
	Construction bool           `json:"construction,omitempty"`
	Advances     []FinalAdvance `json:"advances"`
	// Note is the text a remainder invoice carries in BT-22 about the whole
	// supply and what the advances paid. The service writes it from the documents.
	Note string `json:"note,omitempty"`
}

// FinalAdvance is one advance invoice a final or remainder invoice takes over.
type FinalAdvance struct {
	InvoiceID string `json:"invoiceId"`
	Number    string `json:"number,omitempty"`
	IssueDate string `json:"issueDate,omitempty"`
	// Payments are the payments on the advance that count, up to the day of issue.
	Payments []FinalPayment `json:"payments,omitempty"`
	// Groups split what was paid over the tax groups.
	Groups []FinalGroup `json:"groups,omitempty"`
	// Amount is the money received, the sum of Groups. Absorbed is the part of
	// the advance still unpaid at the time, which the invoice takes over.
	Amount   string `json:"amount,omitempty"`
	Absorbed string `json:"absorbed,omitempty"`
}

// FinalPayment is a payment on an advance invoice.
type FinalPayment struct {
	PaymentID string `json:"paymentId"`
	Date      string `json:"date"`
	Amount    string `json:"amount"`
}

// FinalGroup is the net amount and the tax of one tax group.
type FinalGroup struct {
	Category string `json:"category"`
	Rate     string `json:"rate"`
	Basis    string `json:"basis"`
	Tax      string `json:"tax"`
}

// Chosen keeps what the user decided: the mode and which advances. Everything
// else is dropped, so a value sent from the outside never counts.
func (f *FinalBilling) Chosen() *FinalBilling {
	if f == nil {
		return nil
	}
	out := &FinalBilling{Mode: f.Mode, Construction: f.Construction, Advances: []FinalAdvance{}}
	seen := map[string]bool{}
	for _, a := range f.Advances {
		if a.InvoiceID != "" && !seen[a.InvoiceID] {
			seen[a.InvoiceID] = true
			out.Advances = append(out.Advances, FinalAdvance{InvoiceID: a.InvoiceID})
		}
	}
	return out
}
