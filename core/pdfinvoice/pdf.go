// Package pdfinvoice creates PDF/A-3b documents from immutable invoice XML.
package pdfinvoice

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"os"
	"papierleicht.de/core/invoicexml"
	"papierleicht.de/core/model"
	"papierleicht.de/core/profile"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	pdf "github.com/boxesandglue/baseline-pdf"
	"github.com/boxesandglue/boxesandglue/backend/document"
	"github.com/boxesandglue/boxesandglue/frontend"
	"github.com/boxesandglue/htmlbag"
	"github.com/shopspring/decimal"
	"papierleicht.de/core/einvoice"
)

// creatorName is the PDF metadata entry naming the software that made a document.
const creatorName = "papierleicht"

// Serialize rendering: the font/layout dependencies have shared caches.
var renderMu sync.Mutex

//go:embed invoice.html
var invoiceHTML string

//go:embed invoice.css
var invoiceCSS string

// pdfCSS keeps the PDF layout that htmlbag 0.0.48 produced; the browser
// preview never reads it. htmlbag now defaults to CSS half-leading, which
// moves every line down, and now draws a paragraph's border and padding
// inside a table cell, which the grand total never showed in the PDF.
//
// htmlbag also hyphenates by the German patterns of <html lang="de">, which
// the browser preview never does. Document numbers, names, addresses, IBANs,
// e-mail addresses and tax numbers must keep their exact characters, so they
// break only where they already contain a hyphen or a space; descriptions and
// notes keep the hyphenation. Item attributes, such as serial numbers, keep
// their characters as well.
const pdfCSS = `
body { -bag-leading-model: trailing; }
@page { @bottom-center { vertical-align: top; } }
.letterhead, .invoice-meta, .recipient, .totals, .notes, .payment-qr, .pagefooter, .attributes { hyphenate-character: ""; hyphenate-limit-chars: auto 3 3; }
`

// isAdvance reports an Anzahlungsrechnung: type 386 or, in XRechnung, which has
// no such type, the note the engine writes instead.
func isAdvance(inv *einvoice.Invoice) bool {
	if inv.InvoiceTypeCode == 386 {
		return true
	}
	for _, n := range inv.Notes {
		if n.Text == "Anzahlungsrechnung" {
			return true
		}
	}
	return false
}

// isRemainder reports a Restrechnung by the note the service writes into it.
func isRemainder(inv *einvoice.Invoice) bool {
	for _, n := range inv.Notes {
		if strings.HasPrefix(n.Text, "Restrechnung.") {
			return true
		}
	}
	return false
}

var invoiceTemplate = template.Must(template.New("pdf-invoice").Funcs(template.FuncMap{
	"iban": displayIBAN,
	"price": func(v decimal.Decimal) string {
		return germanNumber(v, max(int32(2), -v.Exponent()))
	},
	"money":  germanMoney,
	"number": func(v decimal.Decimal) string { return strings.ReplaceAll(v.String(), ".", ",") },
	"date": func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.Format("02.01.2006")
	},
	"unit": func(s string) string {
		if v, ok := map[string]string{"C62": "Stück", "HUR": "Stunden", "DAY": "Tage", "KGM": "kg", "MTR": "Meter", "LS": "Pauschale", "WEE": "Wochen", "MON": "Monate", "LTR": "Liter", "MTK": "m²", "MTQ": "m³", "KMT": "km", "TNE": "t"}[s]; ok {
			return v
		}
		return s
	},
}).Parse(openingSource + invoiceHTML))

func Render(xml []byte) ([]byte, error) {
	return RenderWithSnapshot(xml, nil, nil)
}

// RenderWithSnapshot supplements BASIC's readable presentation with the contact
// and bank detail fields its XML schema does not support. Issued snapshots, never current
// settings, are passed here. Financial data always comes from the validated XML.
func RenderWithSnapshot(xml []byte, issuer *model.Company, buyer *model.Customer, paymentQR ...Options) ([]byte, error) {
	var options Options
	if len(paymentQR) > 0 {
		options = paymentQR[0]
	}
	return renderWithPlan(xml, issuer, buyer, nil, options, nil)
}

// Options of an invoice document: the payment QR code and the title.
type Options struct {
	Enabled     bool
	HideDetails bool
	// Example replaces the payment data of the QR code by a note.
	Example bool
	// Title names the document instead of its type code, e.g. "Stornorechnung"
	// or "Rechnungskorrektur" for a credit note (type 381). Empty keeps the name
	// the XML suggests.
	Title string
}

type invoiceTemplateData struct {
	*einvoice.Invoice
	Rows                 []pdfRow
	BottomGroups         [][]pdfBottomRow
	MarginScheme         bool
	PaymentQR            template.HTMLAttr
	HidePaymentQRDetails bool
	Opening              opening
	FooterCountry        template.HTML
}

// A plan-only pass uses the same typesetter and shipout as export, but skips
// final font embedding and PDF serialization. No canvas or PDF parsing is needed.
func renderWithPlan(xml []byte, issuer *model.Company, buyer *model.Customer, plan *pagePlan, paymentQR Options, quote *QuoteDetails) ([]byte, error) {
	renderMu.Lock()
	defer renderMu.Unlock()
	inv, err := presentationInvoice(xml, issuer, buyer)
	if err != nil {
		return nil, err
	}
	format, err := profile.Detect(inv)
	if err != nil {
		return nil, err
	}
	var html bytes.Buffer
	var qrPath string
	if paymentQR.Enabled {
		qrPath, err = paymentQRImage(inv, paymentQR.Example)
		if err != nil {
			return nil, err
		}
		if qrPath != "" {
			defer os.Remove(qrPath)
		}
	}
	logo, err := issuerLogo(issuer)
	if err != nil {
		return nil, err
	}
	logoPath, err := logoImageFile(logo)
	if err != nil {
		return nil, err
	}
	if logoPath != "" {
		defer os.Remove(logoPath)
	}
	marginScheme := isMarginSchemeInvoice(inv)
	head := headOf(issuer, localImageSource(logoPath), logo)
	if err = invoiceTemplate.Execute(&html, invoiceTemplateData{
		Invoice: inv, Rows: layoutRows(inv.InvoiceLines, marginScheme), BottomGroups: bottomGroups(inv, marginScheme),
		MarginScheme: marginScheme, PaymentQR: localImageSource(qrPath), HidePaymentQRDetails: paymentQR.HideDetails,
		Opening: openingOf(inv, head, quote, paymentQR.Title), FooterCountry: footerCountry(head, inv.Seller.PostalAddress.CountryID),
	}); err != nil {
		return nil, err
	}
	source, err := flowDocument(html.String(), nil, plan != nil)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	fe, err := frontend.NewForWriter(&out)
	if err != nil {
		return nil, err
	}
	var missingGlyph rune
	fe.MissingGlyphFunc = func(_ *pdf.Face, r rune) {
		if missingGlyph == 0 {
			missingGlyph = r
		}
	}
	fe.Doc.Format = document.FormatPDFA3b
	name := paymentQR.Title
	if name == "" {
		name = title(inv, nil)
	}
	fe.Doc.Title = name + " " + inv.InvoiceNumber
	fe.Doc.Author = inv.Seller.Name
	fe.Doc.Creator = creatorName
	if _, err = fe.Doc.LoadSRGBColorprofile(); err != nil {
		return nil, err
	}
	if quote != nil {
		// A quote is no invoice: it neither embeds nor announces e-invoice XML.
		fe.Doc.Title = "Angebot " + inv.InvoiceNumber
	} else {
		attachInvoiceXML(fe, inv, format, xml)
	}
	cb, err := htmlbag.New(fe, htmlbag.NewCSSParserWithDefaults())
	if err != nil {
		return nil, err
	}
	if err = addDocumentFonts(fe); err != nil {
		return nil, err
	}
	if err = cb.AddCSS(styled(invoiceCSS+pdfCSS, issuer)); err != nil {
		return nil, err
	}
	if err = cb.InitPage(); err != nil {
		return nil, err
	}
	text, err := cb.HTMLToText(source)
	if err != nil {
		return nil, err
	}
	if err = cb.OutputPagesFromText(text); err != nil {
		return nil, err
	}
	if missingGlyph != 0 {
		return nil, fmt.Errorf("Das Zeichen %q kann in der PDF-Schrift nicht dargestellt werden. Ersetze es und starte den PDF-Export noch einmal.", missingGlyph)
	}
	if plan != nil {
		plan.Pages = len(fe.Doc.Pages)
		plan.Anchors = make(map[string]int)
		plan.Tops = make(map[string]float64)
		for name, anchor := range fe.Doc.PDFWriter.NameDestinations {
			for i, page := range fe.Doc.Pages {
				if page.Objectnumber == anchor.PageObjectnumber {
					plan.Anchors[string(name)] = i + 1
					plan.Tops[string(name)] = page.Height.ToPT() - anchor.Y
					break
				}
			}
		}
		return nil, nil
	}
	if err = fe.Finish(); err != nil {
		return nil, err
	}
	if err = fe.Doc.PDFWriter.FinishAndClose(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// attachInvoiceXML embeds the validated XML and, for Factur-X, its XMP metadata.
func attachInvoiceXML(fe *frontend.Document, inv *einvoice.Invoice, format profile.Format, xml []byte) {
	attachmentName, description := "factur-x.xml", "Elektronische Rechnung ("+format.Conformance+")"
	if format.XRechnung {
		attachmentName, description = "xrechnung.xml", "XRechnung 3.0 · "+strings.ToUpper(format.Syntax)
	}
	fe.Doc.AttachFile(document.Attachment{Name: attachmentName, Description: description, MimeType: "text/xml", Data: xml, CreationDate: inv.InvoiceDate, ModDate: inv.InvoiceDate})
	// XRechnung is an XML format. Its accompanying PDF embeds that XML but
	// must not claim Factur-X conformance in the XMP metadata.
	if !format.XRechnung {
		x := document.XMPExtension{Schema: "Factur-X PDFA Extension Schema", NamespaceURI: "urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#", Prefix: "fx", Values: map[string]string{"DocumentFileName": "factur-x.xml", "DocumentType": "INVOICE", "Version": "1.0", "ConformanceLevel": format.Conformance}}
		for _, n := range []string{"DocumentFileName", "DocumentType", "Version", "ConformanceLevel"} {
			x.Properties = append(x.Properties, document.XMPExtensionProperty{Name: n, ValueType: "Text", Category: "external", Description: n})
		}
		fe.Doc.AddXMPExtension(x)
	}
}

// htmlbag opens image sources as literal filesystem paths, not URLs. URL
// filtering rejects Windows drive letters and URL escaping changes spaces and
// backslashes. Only pass paths to images created by this renderer here; escape
// HTML attribute syntax while preserving the filename for the HTML parser.
func localImageSource(path string) template.HTMLAttr {
	if path == "" {
		return ""
	}
	return template.HTMLAttr(`src="` + template.HTMLEscapeString(path) + `"`)
}

// Bound each table row so descriptions can continue across page boundaries.
// No text is discarded; concatenating the chunks reproduces the input exactly.
//
// Each chunk starts a new line on the page, so a chunk ends where a line may
// end anyway: after a line break, else after a sentence, else after a word.
func textChunks(text string, limit int) []string {
	runes := []rune(text)
	var chunks []string
	for len(runes) > 0 {
		split := min(limit, len(runes))
		newlines := 0
		for i, r := range runes[:split] {
			if r == '\n' {
				newlines++
			}
			if newlines == 12 {
				split = i + 1
				break
			}
		}
		if split < len(runes) && newlines < 12 {
			split = chunkEnd(runes, split)
		}
		chunks = append(chunks, string(runes[:split]))
		runes = runes[split:]
	}
	return chunks
}

// chunkEnd finds where a chunk of at most limit runes ends best, in its
// second half: after its last line break, else after its last sentence, else
// after its last space. Without any of them it ends at the limit.
func chunkEnd(runes []rune, limit int) int {
	sentence, word := 0, 0
	for i := limit; i > limit/2; i-- {
		r := runes[i-1]
		if r == '\n' {
			return i
		}
		if !unicode.IsSpace(r) {
			continue
		}
		if word == 0 {
			word = i
		}
		if sentence == 0 && i >= 2 && strings.ContainsRune(".!?", runes[i-2]) {
			sentence = i
		}
	}
	for _, end := range []int{sentence, word} {
		if end > 0 {
			return end
		}
	}
	return limit
}

type pdfRow struct {
	einvoice.InvoiceLine
	Heading, Details string
	// Attributes are the item attributes (BG-32), one "name: value" per line.
	Attributes   string
	TaxLabel     string
	Continuation bool
	// Last is the last row of a line.
	Last bool
	// Joined rows continue in the next one without a rule between them;
	// Follows marks that next row.
	Joined, Follows bool
}

// RowClass is the class of the row in the table of positions.
func (r pdfRow) RowClass() string {
	var classes []string
	if r.Joined {
		classes = append(classes, "joined")
	}
	if r.Follows {
		classes = append(classes, "follows")
	}
	return strings.Join(classes, " ")
}

func layoutRows(lines []einvoice.InvoiceLine, marginInvoice ...bool) []pdfRow {
	var rows []pdfRow
	pureMargin := len(marginInvoice) > 0 && marginInvoice[0]
	for _, line := range lines {
		headings := textChunks(line.ItemName, 180)
		description := line.Description
		if line.Note != "" {
			if description != "" {
				description += "\n"
			}
			description += line.Note
		}
		marginLine := pureMargin || (line.TaxCategoryCode == "E" && strings.Contains(line.Note, "/Sonderregelung"))
		if marginLine && !strings.Contains(description, "/Sonderregelung") {
			// Older uniform-margin invoices carry their statutory reason only
			// in the document's tax breakdown. Keep the position identifiable.
			description = strings.TrimSpace(description + "\nDifferenzbesteuerung (siehe Steuerhinweis)")
		}
		details := textChunks(description, 300)
		if len(headings) == 0 {
			headings = []string{""}
		}
		taxLabel := numberPercent(line.TaxRateApplicablePercent) + " %"
		if marginLine {
			taxLabel = "—"
		}
		for i, heading := range headings {
			rows = append(rows, pdfRow{InvoiceLine: line, Heading: heading, TaxLabel: taxLabel, Continuation: i > 0})
		}
		for i, detail := range details {
			if i == 0 {
				rows[len(rows)-1].Details = detail
			} else {
				rows = append(rows, pdfRow{InvoiceLine: line, Details: detail, Continuation: true})
			}
		}
		for i, chunk := range attributeChunks(line.Characteristics) {
			if i == 0 {
				rows[len(rows)-1].Attributes = chunk
			} else {
				rows[len(rows)-1].Joined = true
				rows = append(rows, pdfRow{InvoiceLine: line, Attributes: chunk, Continuation: true, Follows: true})
			}
		}
		rows[len(rows)-1].Last = true
	}
	return rows
}

// attributeChunks lists the item attributes of a line, one "name: value" a
// line, in rows a page can hold. A row ends between two attributes unless
// one alone is too long for it.
func attributeChunks(attributes []einvoice.Characteristic) []string {
	const limit, lines = 600, 12
	var chunks []string
	var current []string
	size := 0
	flush := func() {
		if len(current) > 0 {
			chunks = append(chunks, strings.Join(current, "\n"))
			current, size = nil, 0
		}
	}
	for _, a := range attributes {
		text := breakableWords(a.Description + ": " + a.Value)
		n := len([]rune(text))
		if n > limit/2 {
			flush()
			chunks = append(chunks, textChunks(text, limit/2)...)
			continue
		}
		if size+n > limit || len(current) == lines {
			flush()
		}
		current = append(current, text)
		size += n + 1
	}
	flush()
	return chunks
}

// breakableWords lets a long word without spaces, such as a serial number,
// wrap within the column: hyphenation patterns find no place in it. A zero
// width space marks where it may break; it shows no character.
func breakableWords(text string) string {
	const word, part = 24, 12
	var b strings.Builder
	run := 0
	for _, r := range text {
		if unicode.IsSpace(r) {
			run = 0
		} else {
			if run >= word && run%part == 0 {
				b.WriteRune('\u200b')
			}
			run++
		}
		b.WriteRune(r)
	}
	return b.String()
}

func numberPercent(value decimal.Decimal) string {
	return strings.ReplaceAll(value.String(), ".", ",")
}

func isMarginSchemeInvoice(inv *einvoice.Invoice) bool {
	if len(inv.TradeTaxes) == 0 {
		return false
	}
	for _, tax := range inv.TradeTaxes {
		if tax.ExemptionReasonCode != "VATEX-EU-F" && tax.ExemptionReasonCode != "VATEX-EU-I" && tax.ExemptionReasonCode != "VATEX-EU-J" {
			return false
		}
	}
	return true
}

// noteRunes bounds a note row: about 25 lines in the wide column of the
// notes, half a page.
const noteRunes = 2000

// noteChunks lays a note out in rows, one a line of the note: the user ends a
// paragraph with a line break, and the row ends there too, so a page may end
// between two paragraphs but never within one. The line break itself is the
// end of the row; a trailing one would print an empty line. Empty lines open
// the next row as line breaks, which bottomGroups turns into space above it;
// empty lines at the end print nothing and are left out. Only a paragraph
// longer than a row continues in the next one, after a sentence.
func noteChunks(text string) []string {
	var rows []string
	blank := ""
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			blank += "\n"
			continue
		}
		for i, part := range textChunks(line, noteRunes) {
			if i == 0 {
				part, blank = blank+part, ""
			}
			rows = append(rows, part)
		}
	}
	return rows
}

// Keep the short total block together, then allow lengthy notes to continue
// in bounded rows. Nested tables are deliberately avoided in the PDF layout.
type pdfBottomRow struct {
	Caption, Text, Label string
	Amount               decimal.Decimal
	Grand                bool
	// More marks a note row the next row continues: no gap between them, so a
	// long note reads as one paragraph.
	More bool
	// Space is the number of empty lines above a note row. A line break that
	// opens a paragraph prints no empty line, so the row gets the space.
	Space int
}

// SpaceAbove is the padding of a note row for its empty lines, one line of
// the body text (9pt, line height 1.45) each.
func (r pdfBottomRow) SpaceAbove() string {
	return strconv.FormatFloat(float64(r.Space)*9*1.45, 'f', 2, 64) + "pt"
}

func bottomGroups(inv *einvoice.Invoice, marginInvoice ...bool) [][]pdfBottomRow {
	marginScheme := len(marginInvoice) > 0 && marginInvoice[0]
	var notes []pdfBottomRow
	add := func(caption, text string) {
		chunks := noteChunks(text)
		for i, chunk := range chunks {
			body := strings.TrimLeft(chunk, "\n")
			row := pdfBottomRow{Text: body, More: i < len(chunks)-1, Space: len(chunk) - len(body)}
			if i == 0 {
				row.Caption = caption
			}
			notes = append(notes, row)
		}
	}
	for _, tax := range inv.TradeTaxes {
		add("Steuerlicher Hinweis", tax.ExemptionReason)
	}
	for _, terms := range inv.SpecifiedTradePaymentTerms {
		add("Zahlungsbedingungen", terms.Description)
	}
	for index, payment := range inv.PaymentMeans {
		label := payment.Information
		if payment.TypeCode == 10 {
			label = "Barzahlung"
		} else if payment.TypeCode == 97 {
			label = "Zahlung nach Vereinbarung"
		}
		if label != "" {
			add("Zahlungsart", label)
		}
		if index >= 2 && payment.PayeePartyCreditorFinancialAccountIBAN != "" {
			text := payment.PayeePartyCreditorFinancialAccountName + "\nIBAN: " + displayIBAN(payment.PayeePartyCreditorFinancialAccountIBAN)
			if payment.PayeeSpecifiedCreditorFinancialInstitutionBIC != "" {
				text += "\nBIC: " + payment.PayeeSpecifiedCreditorFinancialInstitutionBIC
			}
			add("Bankverbindung", strings.TrimSpace(text))
		}
	}
	add("Zahlungsreferenz", inv.PaymentReference)
	for _, note := range inv.Notes {
		add("Hinweis", note.Text)
	}
	var totals []pdfBottomRow
	if len(inv.SpecifiedTradeAllowanceCharge) > 0 {
		totals = append(totals, pdfBottomRow{Label: "Positionssumme", Amount: inv.LineTotal})
		if !inv.AllowanceTotal.IsZero() {
			totals = append(totals, pdfBottomRow{Label: "Nachlässe", Amount: inv.AllowanceTotal.Neg()})
		}
		if !inv.ChargeTotal.IsZero() {
			totals = append(totals, pdfBottomRow{Label: "Zuschläge", Amount: inv.ChargeTotal})
		}
	}
	if !marginScheme {
		totals = append(totals, pdfBottomRow{Label: "Netto", Amount: inv.TaxBasisTotal})
		for _, tax := range inv.TradeTaxes {
			totals = append(totals, pdfBottomRow{Label: "Umsatzsteuer " + strings.ReplaceAll(tax.Percent.String(), ".", ",") + " %", Amount: tax.CalculatedAmount})
		}
	}
	totals = append(totals, pdfBottomRow{Label: "Gesamt", Amount: inv.GrandTotal, Grand: true})
	if inv.TotalPrepaid.IsPositive() {
		totals = append(totals, pdfBottomRow{Label: "Bereits bezahlt", Amount: inv.TotalPrepaid.Neg()})
	}
	if !inv.DuePayableAmount.Equal(inv.GrandTotal) {
		totals = append(totals, pdfBottomRow{Label: "Zahlbetrag", Amount: inv.DuePayableAmount})
	}
	groups := [][]pdfBottomRow{totals}
	if len(notes) > 0 {
		groups = append(groups, notes)
	}
	return groups
}

func presentationInvoice(xml []byte, issuer *model.Company, buyer *model.Customer) (*einvoice.Invoice, error) {
	inv, err := invoicexml.Parse(xml)
	if err != nil {
		return nil, err
	}
	format, err := profile.Detect(inv)
	if err != nil {
		return nil, err
	}
	if format.Conformance == "BASIC" {
		if issuer != nil {
			for i := range inv.PaymentMeans {
				payment := &inv.PaymentMeans[i]
				for _, account := range issuer.BankAccounts() {
					if payment.PayeePartyCreditorFinancialAccountIBAN == model.CompactIdentifier(account.IBAN) {
						payment.PayeeSpecifiedCreditorFinancialInstitutionBIC = account.BIC
						payment.PayeePartyCreditorFinancialAccountName = account.Name
					}
				}
			}
		}
		if issuer != nil && (issuer.ContactName != "" || issuer.Email != "" || issuer.Phone != "") {
			inv.Seller.DefinedTradeContact = []einvoice.DefinedTradeContact{{PersonName: issuer.ContactName, EMail: issuer.Email, PhoneNumber: issuer.Phone}}
		}
		if buyer != nil && (buyer.ContactName != "" || buyer.Email != "") {
			inv.Buyer.DefinedTradeContact = []einvoice.DefinedTradeContact{{PersonName: buyer.ContactName, EMail: buyer.Email}}
		}
	}
	if inv.Seller.PostalAddress == nil || inv.Buyer.PostalAddress == nil {
		return nil, fmt.Errorf("Rechnungsadressen fehlen")
	}
	return inv, nil
}

// germanMoney writes an amount as printed on a German invoice: 1.234,50.
func germanMoney(v decimal.Decimal) string { return germanNumber(v, 2) }

func germanNumber(v decimal.Decimal, places int32) string {
	whole, cents, _ := strings.Cut(v.Abs().StringFixed(places), ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	sign := ""
	if v.IsNegative() {
		sign = "-"
	}
	return sign + whole + "," + cents
}
