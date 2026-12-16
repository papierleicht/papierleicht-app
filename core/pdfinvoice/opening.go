package pdfinvoice

import (
	_ "embed"
	"html/template"
	"strings"
	"time"

	"papierleicht.de/core/einvoice"
)

// The part every document starts with, in the design of its issuer: the
// head, the address field, the title and the dates beside it.
//
//go:embed opening.html
var openingSource string

// opening is the content of the template "opening".
type opening struct {
	documentHead
	Seller         sellerHeading
	Sender         []string
	SenderLine     string
	Return         string
	ShowRecipient  bool
	RecipientName  string
	Recipient      []string
	RecipientNotes []string
	Title, Number  string
	// NumberLabel names the number in the modern design's panel.
	NumberLabel string
	Meta        []metaField
	// References stand below the title, for example the corrected invoice.
	References []string
}

// metaField is a date or another detail beside the title.
type metaField struct {
	Label, Value string
	// Number marks the document's number, which is edited on its own.
	Number bool
}

func (o *opening) addDate(label string, t time.Time) {
	if !t.IsZero() {
		o.addField(label, t.Format("02.01.2006"))
	}
}

func (o *opening) addField(label, value string) {
	if value = strings.TrimSpace(value); value != "" {
		o.Meta = append(o.Meta, metaField{Label: label, Value: value})
	}
}

// MetaLeft and MetaRight fill the two columns of the modern design's panel.
func (o opening) MetaLeft() []metaField  { return o.everyOther(0) }
func (o opening) MetaRight() []metaField { return o.everyOther(1) }

func (o opening) everyOther(first int) []metaField {
	fields := o.Meta
	if o.Number != "" {
		fields = append([]metaField{{o.NumberLabel, o.Number, true}}, fields...)
	}
	var out []metaField
	for i := first; i < len(fields); i += 2 {
		out = append(out, fields[i])
	}
	return out
}

// MetaRows fill the plain design's strip, four to a row.
func (o opening) MetaRows() [][]metaField {
	const columns = 4
	var rows [][]metaField
	for i := 0; i < len(o.Meta); i += columns {
		row := make([]metaField, columns)
		copy(row, o.Meta[i:min(i+columns, len(o.Meta))])
		rows = append(rows, row)
	}
	return rows
}

// invoiceOpening is the part shared by invoices, quotes and reminders.
func invoiceOpening(inv *einvoice.Invoice, head documentHead) opening {
	a := inv.Seller.PostalAddress
	place := strings.TrimSpace(a.PostcodeCode + " " + a.City)
	o := opening{documentHead: head, Seller: splitSellerName(inv.Seller.Name), Number: inv.InvoiceNumber}
	o.Sender = nonEmpty(a.Line1, a.Line2, place)
	if a.CountryID != "DE" && a.CountryID != "" && len(o.Sender) > 0 {
		o.Sender[len(o.Sender)-1] += " · " + a.CountryID
	}
	o.SenderLine = strings.Join(append([]string{inv.Seller.Name}, o.Sender...), " · ")
	o.Return = strings.Join(nonEmpty(inv.Seller.Name, a.Line1, place), " · ")
	b := inv.Buyer.PostalAddress
	o.ShowRecipient, o.RecipientName = true, inv.Buyer.Name
	for _, contact := range inv.Buyer.DefinedTradeContact {
		o.Recipient = append(o.Recipient, nonEmpty(contact.PersonName)...)
	}
	o.Recipient = append(o.Recipient, nonEmpty(b.Line1, b.Line2, b.Line3, b.PostcodeCode+" "+b.City, b.CountryID)...)
	return o
}

// title names the kind of the invoice.
func title(inv *einvoice.Invoice, quote *QuoteDetails) string {
	switch {
	case quote != nil:
		return "Angebot"
	case inv.InvoiceTypeCode == 381:
		return "Gutschrift"
	case inv.InvoiceTypeCode == 384:
		return "Rechnungskorrektur"
	case isAdvance(inv):
		return "Anzahlungsrechnung"
	case isRemainder(inv):
		return "Restrechnung"
	}
	return "Rechnung"
}

func openingOf(inv *einvoice.Invoice, head documentHead, quote *QuoteDetails, name string) opening {
	o := invoiceOpening(inv, head)
	o.Title = title(inv, quote)
	if name != "" && quote == nil {
		o.Title = name
	}
	if id := inv.Buyer.VATaxRegistration; id != "" {
		o.RecipientNotes = append(o.RecipientNotes, "USt-IdNr.: "+id)
	}
	for _, contact := range inv.Buyer.DefinedTradeContact {
		o.RecipientNotes = append(o.RecipientNotes, nonEmpty(contact.EMail)...)
	}
	if quote != nil {
		o.NumberLabel = "Angebotsnummer"
		o.addDate("Angebotsdatum", inv.InvoiceDate)
		o.addDate("Gültig bis", quote.ValidUntil)
	} else {
		o.NumberLabel = "Rechnungsnummer"
		o.addDate("Rechnungsdatum", inv.InvoiceDate)
	}
	if isAdvance(inv) {
		o.addDate("Voraussichtliche Leistung", inv.OccurrenceDateTime)
	} else {
		o.addDate("Leistungsdatum", inv.OccurrenceDateTime)
	}
	o.addDate("Leistung von", inv.BillingSpecifiedPeriodStart)
	o.addDate("Leistung bis", inv.BillingSpecifiedPeriodEnd)
	for _, terms := range inv.SpecifiedTradePaymentTerms {
		o.addDate("Fällig am", terms.DueDate)
	}
	if inv.ShipTo != nil && inv.ShipTo.PostalAddress != nil {
		o.addField("Lieferland", inv.ShipTo.PostalAddress.CountryID)
		if inv.ShipTo.PostalAddress.City != "" {
			o.addField("Lieferort", inv.ShipTo.PostalAddress.PostcodeCode+" "+inv.ShipTo.PostalAddress.City)
		}
	}
	// A Restrechnung names the advance invoices it settles (BG-3), anything
	// else the invoice it corrects or follows.
	referenced := "Rechnung "
	if isRemainder(inv) {
		referenced = "Anzahlungsrechnung "
	}
	for _, ref := range inv.InvoiceReferencedDocument {
		text := "Bezug: " + referenced + ref.ID
		if !ref.Date.IsZero() {
			text += " vom " + ref.Date.Format("02.01.2006")
		}
		o.References = append(o.References, text)
	}
	if inv.BuyerReference != "" {
		o.References = append(o.References, "Kundenreferenz: "+inv.BuyerReference)
	}
	return o
}

// footerCountry completes the sender's place in the footer when the head
// does not name the country.
func footerCountry(head documentHead, country string) template.HTML {
	if head.ShowSender || country == "" || country == "DE" {
		return ""
	}
	return template.HTML(" · " + template.HTMLEscapeString(country))
}
