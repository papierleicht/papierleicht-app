package pdfinvoice

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"math"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	pdf "github.com/boxesandglue/baseline-pdf"
	"github.com/boxesandglue/boxesandglue/backend/bag"
	"github.com/boxesandglue/boxesandglue/backend/document"
	"github.com/boxesandglue/boxesandglue/backend/node"
	"github.com/boxesandglue/boxesandglue/frontend"
	"github.com/boxesandglue/htmlbag"
	"papierleicht.de/core/model"
)

// Document is a letter or form set in the look of the invoices: the same
// head with the logo, the same fonts and colours, the same footer and page
// count. Its content is a list of blocks, plain data that flows over as many
// pages as it needs. No text is read as markup.
//
// EXPERIMENTAL: the types and RenderDocument may still change in any core
// version.
type Document struct {
	// Title names the document in its head and in the PDF metadata.
	Title string
	// Number and Date are printed beside the title when given.
	Number string
	Date   time.Time
	// Recipient fills the address field in the window of the envelope, as
	// on an invoice; nil leaves it out.
	Recipient *Recipient
	// Draft prints "Entwurf" across every page.
	Draft  bool
	Blocks []Block
}

// Recipient is the addressee of a Document.
type Recipient struct {
	Name string
	// Contact is a person to the attention of whom the letter goes.
	Contact string
	Address model.Address
}

// Block is a part of a Document: Heading, Paragraph, Fields, Table, Notice,
// Checkbox, Signatures, Together, Space or PageBreak.
type Block interface{ documentBlock() }

// Text is a run of spans; a line break ("\n") starts a new line.
type Text []Span

// Span is a piece of text, set in bold when Bold is true.
type Span struct {
	Text string
	Bold bool
}

// Plain is a Text without emphasis.
func Plain(s string) Text { return Text{{Text: s}} }

// Bold is a Span set in bold.
func Bold(s string) Span { return Span{Text: s, Bold: true} }

// Heading starts a section. It never ends a page: it moves to the next
// page with what follows it.
type Heading struct{ Text string }

// Paragraph is a block of running text.
type Paragraph struct{ Text Text }

// Fields lists labels and their values in two columns, for example the
// details of an object.
type Fields []Field

// Field is a row of Fields.
type Field struct{ Label, Value string }

// Table is a table with a header row, which is repeated on every page the
// table continues on. Every row has at most one cell per column; Total is
// an optional last row set apart and in bold.
type Table struct {
	Columns []Column
	Rows    [][]string
	Total   []string
}

// Column describes a column of a Table.
type Column struct {
	Title string
	// Numeric aligns the column to the right.
	Numeric bool
	// Width is the share of the table's width, relative to the other
	// columns; 0 counts as 1.
	Width int
}

// Notice is a framed block for a passage that must stand out, such as a
// clause. It is not split across pages unless it is longer than a page.
type Notice struct {
	Title string
	Text  Text
}

// Checkbox is an empty box to tick by hand, followed by its text.
type Checkbox struct{ Text Text }

// Signatures are one or two signature fields side by side. Each has a line
// for place and date and a line for the signature, with Label (and Name,
// when given) below it. They are not split across pages.
type Signatures []Signature

// Signature is a field of Signatures.
type Signature struct{ Label, Name string }

// Together keeps its blocks on one page while they fit on a page, for
// example a clause with the box to tick and the signature that belong to it:
// when they do not fit at the end of a page, they start on the next. Longer
// groups flow over pages like their blocks alone. It holds no page break and
// no other Together.
type Together []Block

// Space is vertical space in millimetres, at most a page.
type Space struct{ Millimetres float64 }

// PageBreak continues the document on a new page.
type PageBreak struct{}

func (Heading) documentBlock()    {}
func (Paragraph) documentBlock()  {}
func (Fields) documentBlock()     {}
func (Table) documentBlock()      {}
func (Notice) documentBlock()     {}
func (Checkbox) documentBlock()   {}
func (Signatures) documentBlock() {}
func (Together) documentBlock()   {}
func (Space) documentBlock()      {}
func (PageBreak) documentBlock()  {}

// inspectDocumentPages lets tests read the typeset pages.
var inspectDocumentPages func([]*document.Page)

//go:embed document.html
var documentSource string

// documentCSS adds the blocks to the invoice's stylesheet. Text that comes
// from the caller keeps its line breaks and is hyphenated as German; long
// words such as serial numbers also break at the points wordBreaks gives
// them, without a hyphen.
const documentCSS = `
.no-recipient { height: 10mm; }
.doc-text { white-space: pre-wrap; font-size: 9pt; line-height: 1.55; margin: 0 0 3mm; }
.doc-heading { font-size: 11pt; font-weight: bold; color: #293f3a; margin: 5mm 0 2mm; break-after: avoid; }
.doc-fields { margin: 0 0 4mm; }
.doc-fields td { padding: 1.5mm 3mm 1.5mm 0; border-bottom: 0.2mm solid #d2dbd1; white-space: pre-wrap; }
.doc-fields td.doc-label { color: #586b63; font-size: 8pt; }
.doc-fields tr.doc-more td { border-bottom: none; padding-bottom: 0; }
.doc-fields tr.doc-cont td { padding-top: 0; }
.doc-table { margin: 0 0 4mm; }
.doc-table td { white-space: pre-wrap; }
.doc-table tr.doc-more td { border-bottom: none; padding-bottom: 0; }
.doc-table tr.doc-cont td { padding-top: 0; }
.doc-table tr.doc-total td { font-weight: bold; color: #293f3a; border-top: 0.6mm solid #293f3a; border-bottom: none; }
.doc-notice { border: 0.4mm solid #397e6b; padding: 3mm 4mm 1mm; margin: 1mm 0 4mm; page-break-inside: avoid; }
.doc-notice .doc-text { margin: 0 0 2mm; }
.doc-check { margin: 0 0 2mm; }
.doc-check td { padding: 0; }
.doc-box { width: 3.4mm; height: 3.4mm; border: 0.3mm solid #293f3a; margin: 0.2mm 0 0; }
.doc-check .doc-text { margin: 0; }
.doc-signatures { margin: 6mm 0 4mm; page-break-inside: avoid; }
.doc-signatures td { padding: 0; }
.doc-sign-space { height: 13mm; }
.doc-sign-line { border-top: 0.3mm solid #293f3a; padding-top: 1mm; font-size: 8pt; color: #586b63; margin: 0; }
.doc-sign-name { font-size: 8pt; margin: 0; }
.doc-break { page-break-before: always; }
.doc-keep { page-break-inside: avoid; }
.doc-group { width: 100%; margin: 0; }
.doc-group .doc-check, .doc-group .doc-signatures { width: 100%; }
.doc-group > tbody > tr > td, .doc-group td.doc-group-cell { padding: 0; }
`

var documentTemplate = template.Must(template.Must(invoiceTemplate.Clone()).New("pdf-document").Parse(documentSource))

// A document page shows at most this many characters of one cell or field in
// one table row; longer values continue in further rows, as the positions
// of an invoice do.
const documentCellRunes = 300

type documentView struct {
	Opening opening
	Footer  [3][]string
	Blocks  []blockView
}

type blockView struct {
	Kind     string
	Text     string
	Spans    []Span
	Title    string
	Columns  []columnView
	Rows     []rowView
	Signs    []Signature
	Height   string
	SignPair bool
	// Break starts the block on a new page.
	Break bool
	// Keep holds the block a heading keeps on its page, or the blocks of a
	// Together.
	Keep []blockView
}

type columnView struct {
	Title   string
	Numeric bool
	Width   int
}

type rowView struct {
	Class string
	Cells []string
}

// RenderDocument sets doc as a PDF/A-3b with the head and footer of
// company's invoices: its name, address, logo, bank accounts, contact and
// tax numbers.
//
// EXPERIMENTAL: see Document.
func RenderDocument(company *model.Company, doc Document) ([]byte, error) {
	if company == nil || strings.TrimSpace(company.Name) == "" {
		return nil, errors.New("Für das Dokument fehlen die Firmendaten.")
	}
	// Check the blocks before anything is set.
	if _, err := documentViewOf(company, doc, wordBreaks{}); err != nil {
		return nil, err
	}
	renderMu.Lock()
	defer renderMu.Unlock()
	logo, err := issuerLogo(company)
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
	// A word that does not fit its column even so, for example a serial
	// number in a narrow table column, may break after every second
	// character in another pass. Everything else keeps its breaks.
	var breaks wordBreaks
	for pass := 1; ; pass++ {
		view, err := documentViewOf(company, doc, breaks)
		if err != nil {
			return nil, err
		}
		view.Opening.documentHead = headOf(company, localImageSource(logoPath), logo)
		data, overfull, err := renderDocumentView(view, company, doc)
		if err != nil || len(overfull) == 0 || pass == 3 {
			return data, err
		}
		n := len(breaks.narrow)
		breaks.narrow = append(breaks.narrow, overfull...)
		if len(breaks.narrow) == n {
			return data, nil
		}
	}
}

// wordBreaks place break points in long words without a hyphenation point,
// such as serial numbers: a run of 24 or more characters without a space
// may break after every 12, as with breakableWords. A run that contains one
// of narrow, the pieces of lines that did not fit, may break after every
// second character.
type wordBreaks struct{ narrow []string }

// text is text from user data as the document sets it.
func (w wordBreaks) text(s string) string {
	s = cleanText(s)
	if len(w.narrow) == 0 {
		return breakableWords(s)
	}
	var b strings.Builder
	start := 0
	runes := []rune(s)
	flush := func(end int) {
		run := string(runes[start:end])
		narrow := false
		for _, piece := range w.narrow {
			narrow = narrow || strings.Contains(run, piece)
		}
		if !narrow {
			b.WriteString(breakableWords(run))
			return
		}
		for i, r := range runes[start:end] {
			if i > 0 && i%2 == 0 {
				b.WriteRune('\u200b')
			}
			b.WriteRune(r)
		}
	}
	for i, r := range runes {
		if unicode.IsSpace(r) {
			flush(i)
			b.WriteRune(r)
			start = i + 1
		}
	}
	flush(len(runes))
	return b.String()
}

// renderDocumentView also returns the pieces of text of the lines wider than
// their box.
func renderDocumentView(view documentView, company *model.Company, doc Document) ([]byte, []string, error) {
	var html bytes.Buffer
	if err := documentTemplate.ExecuteTemplate(&html, "pdf-document", view); err != nil {
		return nil, nil, err
	}
	var out bytes.Buffer
	fe, err := frontend.NewForWriter(&out)
	if err != nil {
		return nil, nil, err
	}
	var missingGlyph rune
	fe.MissingGlyphFunc = func(_ *pdf.Face, r rune) {
		if missingGlyph == 0 {
			missingGlyph = r
		}
	}
	fe.Doc.Format = document.FormatPDFA3b
	fe.Doc.Title = strings.Join(strings.Fields(cleanText(doc.Title)+" "+cleanText(doc.Number)), " ")
	fe.Doc.Author = strings.Join(strings.Fields(cleanText(company.Name)), " ")
	fe.Doc.Creator = creatorName
	if _, err = fe.Doc.LoadSRGBColorprofile(); err != nil {
		return nil, nil, err
	}
	cb, err := htmlbag.New(fe, htmlbag.NewCSSParserWithDefaults())
	if err != nil {
		return nil, nil, err
	}
	if err = addDocumentFonts(fe); err != nil {
		return nil, nil, err
	}
	if err = cb.AddCSS(styled(invoiceCSS+pdfCSS+documentCSS, company)); err != nil {
		return nil, nil, err
	}
	if err = cb.InitPage(); err != nil {
		return nil, nil, err
	}
	if doc.Draft {
		if err = addWatermark(fe, cb, "ENTWURF"); err != nil {
			return nil, nil, err
		}
	}
	text, err := cb.HTMLToText(html.String())
	if err != nil {
		return nil, nil, err
	}
	if err = cb.OutputPagesFromText(text); err != nil {
		return nil, nil, err
	}
	if missingGlyph != 0 {
		return nil, nil, fmt.Errorf("Das Zeichen %q kann in der PDF-Schrift nicht dargestellt werden. Ersetze es und erstelle das Dokument noch einmal.", missingGlyph)
	}
	if inspectDocumentPages != nil {
		inspectDocumentPages(fe.Doc.Pages)
	}
	var overfull []string
	for _, page := range fe.Doc.Pages {
		for _, obj := range page.Objects {
			overfull = append(overfull, overfullPieces(obj.Vlist)...)
		}
	}
	if err = fe.Finish(); err != nil {
		return nil, nil, err
	}
	if err = fe.Doc.PDFWriter.FinishAndClose(); err != nil {
		return nil, nil, err
	}
	return out.Bytes(), overfull, nil
}

// overfullPieces lists, for each line in n that is wider than its box even
// with its spaces shrunk as far as they go, its longest piece between
// spaces and break points, without a hyphen the line break added.
func overfullPieces(n node.Node) []string {
	var pieces []string
	switch v := n.(type) {
	case *node.VList:
		if v == nil {
			return nil
		}
		for c := v.List; c != nil; c = c.Next() {
			pieces = append(pieces, overfullPieces(c)...)
		}
	case *node.HList:
		var natural, shrink bag.ScaledPoint
		var text strings.Builder
		infinite := false
		for c := v.List; c != nil; c = c.Next() {
			pieces = append(pieces, overfullPieces(c)...)
			wd, _, _ := c.Sizes(node.Horizontal)
			natural += wd
			switch g := c.(type) {
			case *node.Glue:
				infinite = infinite || g.ShrinkOrder > 0
				shrink += g.Shrink
				text.WriteString(" ")
			case *node.Glyph:
				text.WriteString(g.Components)
			}
		}
		if !infinite && v.Width > 0 && natural-shrink > v.Width+bag.MustSP("0.5pt") {
			longest := ""
			for _, word := range strings.Fields(strings.ReplaceAll(text.String(), "\u200b", " ")) {
				if word = strings.TrimSuffix(word, "-"); len([]rune(word)) > len([]rune(longest)) {
					longest = word
				}
			}
			if len([]rune(longest)) >= 3 {
				pieces = append(pieces, longest)
			}
		}
	}
	return pieces
}

func documentViewOf(company *model.Company, doc Document, w wordBreaks) (documentView, error) {
	a := company.Address
	name := cleanText(company.Name)
	o := opening{Seller: splitSellerName(name), Title: w.text(doc.Title), Number: w.text(doc.Number), NumberLabel: "Nummer"}
	o.Seller.Title, o.Seller.Subtitle = w.text(o.Seller.Title), w.text(o.Seller.Subtitle)
	o.addDate("Datum", doc.Date)
	place := strings.TrimSpace(cleanText(a.Postcode) + " " + cleanText(a.City))
	o.Sender = nonEmpty(cleanText(a.Street), cleanText(a.Additional), place)
	if country := strings.ToUpper(cleanText(a.Country)); country != "" && country != "DE" && len(o.Sender) > 0 {
		o.Sender[len(o.Sender)-1] += " · " + country
	}
	o.SenderLine = w.text(strings.Join(append([]string{name}, o.Sender...), " · "))
	o.Return = w.text(strings.Join(nonEmpty(name, cleanText(a.Street), place), " · "))
	var v documentView
	v.Footer[0] = nonEmpty(name, cleanText(a.Street), cleanText(a.Additional), place)
	if company.Design.HideSender {
		// Without the head, the footer alone names the sender's country.
		v.Footer[0] = append([]string{name}, o.Sender...)
	}
	for i, account := range company.BankAccounts() {
		if i == 2 {
			break
		}
		v.Footer[1] = append(v.Footer[1], nonEmpty(cleanText(account.Name), "IBAN: "+displayIBAN(model.CompactIdentifier(account.IBAN)))...)
		if account.BIC != "" {
			v.Footer[1] = append(v.Footer[1], "BIC: "+cleanText(account.BIC))
		}
	}
	v.Footer[2] = nonEmpty(cleanText(company.ContactName), cleanText(company.Email), cleanText(company.Phone))
	if company.VATID != "" {
		v.Footer[2] = append(v.Footer[2], "USt-IdNr.: "+cleanText(company.VATID))
	}
	if company.TaxNumber != "" {
		v.Footer[2] = append(v.Footer[2], "Steuernummer: "+cleanText(company.TaxNumber))
	}
	for i := range v.Footer {
		for j := range v.Footer[i] {
			v.Footer[i][j] = w.text(v.Footer[i][j])
		}
	}
	if r := doc.Recipient; r != nil {
		ra := r.Address
		o.ShowRecipient, o.RecipientName = true, w.text(r.Name)
		o.Recipient = nonEmpty(cleanText(r.Contact), cleanText(ra.Street), cleanText(ra.Additional),
			strings.TrimSpace(cleanText(ra.Postcode)+" "+cleanText(ra.City)), strings.ToUpper(cleanText(ra.Country)))
		for i := range o.Recipient {
			o.Recipient[i] = w.text(o.Recipient[i])
		}
	}
	v.Opening = o
	// A page break starts the next block on a new page; one at the end, or
	// one after another, has nothing to start.
	pageBreak := false
	for i, block := range doc.Blocks {
		b, err := blockViewOf(block, w)
		if err != nil {
			return v, fmt.Errorf("Baustein %d des Dokuments: %w", i+1, err)
		}
		if b.Kind == "break" {
			pageBreak = len(v.Blocks) > 0
			continue
		}
		b.Break, pageBreak = pageBreak, false
		// A heading keeps to what follows it by break-after. A block that
		// is not split takes the heading along in one piece with it.
		if n := len(v.Blocks); n > 0 && v.Blocks[n-1].Kind == "heading" && v.Blocks[n-1].Keep == nil && !b.Break && (b.Kind == "notice" || b.Kind == "checkbox" || b.Kind == "signatures" || b.Kind == "keep") {
			v.Blocks[n-1].Keep = append(v.Blocks[n-1].Keep, b)
			continue
		}
		v.Blocks = append(v.Blocks, b)
	}
	return v, nil
}

func blockViewOf(block Block, w wordBreaks) (blockView, error) {
	switch b := block.(type) {
	case Heading:
		return blockView{Kind: "heading", Text: w.text(b.Text)}, nil
	case Paragraph:
		return blockView{Kind: "paragraph", Spans: documentSpans(b.Text, w)}, nil
	case Fields:
		v := blockView{Kind: "fields"}
		for _, f := range b {
			v.Rows = append(v.Rows, splitRow([]string{f.Label, f.Value}, w)...)
		}
		return v, nil
	case Table:
		if len(b.Columns) == 0 {
			return blockView{}, errors.New("Die Tabelle hat keine Spalten.")
		}
		v := blockView{Kind: "table"}
		for _, c := range b.Columns {
			v.Columns = append(v.Columns, columnView{Title: w.text(c.Title), Numeric: c.Numeric, Width: max(c.Width, 1)})
		}
		cells := func(row []string) ([]string, error) {
			if len(row) > len(b.Columns) {
				return nil, fmt.Errorf("Eine Zeile der Tabelle hat %d Zellen für %d Spalten.", len(row), len(b.Columns))
			}
			return append(append([]string(nil), row...), make([]string, len(b.Columns)-len(row))...), nil
		}
		for _, row := range b.Rows {
			row, err := cells(row)
			if err != nil {
				return blockView{}, err
			}
			v.Rows = append(v.Rows, splitRow(row, w)...)
		}
		if b.Total != nil {
			row, err := cells(b.Total)
			if err != nil {
				return blockView{}, err
			}
			rows := splitRow(row, w)
			for i := range rows {
				rows[i].Class = strings.TrimSpace("doc-total " + rows[i].Class)
			}
			v.Rows = append(v.Rows, rows...)
		}
		return v, nil
	case Notice:
		return blockView{Kind: "notice", Title: w.text(b.Title), Spans: documentSpans(b.Text, w)}, nil
	case Checkbox:
		return blockView{Kind: "checkbox", Spans: documentSpans(b.Text, w)}, nil
	case Signatures:
		if len(b) == 0 || len(b) > 2 {
			return blockView{}, errors.New("Unterschriftsfelder gibt es einzeln oder zu zweit.")
		}
		v := blockView{Kind: "signatures", SignPair: len(b) == 2}
		for _, s := range b {
			v.Signs = append(v.Signs, Signature{Label: w.text(s.Label), Name: w.text(s.Name)})
		}
		return v, nil
	case Space:
		mm := b.Millimetres
		if math.IsNaN(mm) || mm < 0 {
			mm = 0
		}
		return blockView{Kind: "space", Height: fmt.Sprintf("%.1fmm", min(mm, 250))}, nil
	case Together:
		v := blockView{Kind: "keep"}
		for i, inner := range b {
			switch inner.(type) {
			case Together, PageBreak:
				return blockView{}, fmt.Errorf("Baustein %d der Gruppe: %T darf nicht in einer Gruppe stehen.", i+1, inner)
			}
			iv, err := blockViewOf(inner, w)
			if err != nil {
				return blockView{}, fmt.Errorf("Baustein %d der Gruppe: %w", i+1, err)
			}
			v.Keep = append(v.Keep, iv)
		}
		// The group is held as one row of a table, and a row is never split:
		// one that may not fit on a page flows like its blocks alone.
		height := 0.0
		for _, iv := range v.Keep {
			height += estimatedHeight(iv)
		}
		if height > maxTogether {
			v.Kind = "flow"
		}
		return v, nil
	case PageBreak:
		return blockView{Kind: "break"}, nil
	case nil:
		return blockView{}, errors.New("Der Baustein fehlt.")
	}
	return blockView{}, fmt.Errorf("Unbekannter Baustein %T.", block)
}

// maxTogether is the height in millimetres up to which a Together stays on
// one page: well below what a page below its head holds, because
// estimatedHeight only guesses.
const maxTogether = 170.0

// estimatedHeight guesses generously how many millimetres a block takes:
// about 80 characters to a line of running text, 40 to a cell.
func estimatedHeight(b blockView) float64 {
	lines := func(s string, perLine int) float64 {
		n := 0.0
		for _, part := range strings.Split(s, "\n") {
			n += math.Ceil(float64(max(utf8.RuneCountInString(part), 1)) / float64(perLine))
		}
		return n
	}
	spans := func() string {
		var t strings.Builder
		for _, sp := range b.Spans {
			t.WriteString(sp.Text)
		}
		return t.String()
	}
	const line = 5.5
	switch b.Kind {
	case "heading":
		return 12
	case "paragraph", "checkbox":
		return lines(spans(), 80)*line + 4
	case "notice":
		return lines(b.Title, 90)*line + lines(spans(), 76)*line + 10
	case "signatures":
		return 45
	case "fields", "table":
		h := 10.0
		for _, r := range b.Rows {
			m := 1.0
			for _, c := range r.Cells {
				m = max(m, lines(c, 40))
			}
			h += m*line + 3
		}
		return h
	}
	return 20
}

// splitRow sets a row of cells as table rows a page can hold: a cell longer
// than documentCellRunes continues in the same column of the next rows,
// without a rule between them. Every character is kept.
func splitRow(cells []string, w wordBreaks) []rowView {
	chunks := make([][]string, len(cells))
	n := 1
	for i, c := range cells {
		chunks[i] = textChunks(w.text(c), documentCellRunes)
		n = max(n, len(chunks[i]))
	}
	rows := make([]rowView, n)
	for r := range rows {
		rows[r].Cells = make([]string, len(cells))
		for i := range cells {
			if r < len(chunks[i]) {
				rows[r].Cells[i] = chunks[i][r]
			}
		}
		var classes []string
		if r < n-1 {
			classes = append(classes, "doc-more")
		}
		if r > 0 {
			classes = append(classes, "doc-cont")
		}
		rows[r].Class = strings.Join(classes, " ")
	}
	return rows
}

// cleanText keeps what a PDF can show of text from user data: valid UTF-8
// without control characters, tabs as spaces and line breaks of every kind,
// the Unicode line and paragraph separators among them, as "\n".
func cleanText(s string) string {
	s = strings.ToValidUTF8(s, "�")
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n", "\t", " ").Replace(s)
	if !strings.ContainsFunc(s, isDroppedControl) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isDroppedControl(r) {
			return -1
		}
		return r
	}, s)
}

func isDroppedControl(r rune) bool {
	return r != '\n' && (unicode.IsControl(r) || r == utf8.RuneError)
}

func documentSpans(t Text, w wordBreaks) []Span {
	spans := make([]Span, 0, len(t))
	for _, s := range t {
		if s.Text != "" {
			spans = append(spans, Span{Text: w.text(s.Text), Bold: s.Bold})
		}
	}
	return spans
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// addWatermark lays text diagonally across every page, under the content,
// in a light tone of the invoice's colours. A PDF/A-3b allows no
// transparency to rely on, so the tone is opaque and the content is
// painted over it.
func addWatermark(fe *frontend.Document, cb *htmlbag.CSSBuilder, text string) error {
	dims, err := cb.PageSize()
	if err != nil {
		return err
	}
	width := dims.Width
	te, err := cb.HTMLToText(`<p style="font-family: sans; font-weight: bold; font-size: 96pt; line-height: 1; color: ` + CurrentColors().Tint + `; text-align: center; letter-spacing: 6pt; margin: 0">` + template.HTMLEscapeString(text) + `</p>`)
	if err != nil {
		return err
	}
	mark, err := cb.CreateVlist(te, width)
	if err != nil {
		return err
	}
	height := mark.Height + mark.Depth
	angle := math.Atan2(dims.Height.ToPT(), dims.Width.ToPT())
	cos, sin := math.Cos(angle), math.Sin(angle)
	// Rotate about the middle of the page. The rule before the text saves
	// the graphics state and rotates; the rule after it restores the state
	// and undoes the shift of its own position, so whatever follows on the
	// page is placed as without the mark.
	dx, dy := width.ToPT()/2, -height.ToPT()/2
	open := node.NewRule()
	open.Hide = true
	open.Pre = fmt.Sprintf("q 1 0 0 1 %.4f %.4f cm %.6f %.6f %.6f %.6f 0 0 cm 1 0 0 1 %.4f %.4f cm", dx, dy, cos, sin, -sin, cos, -dx, -dy)
	closing := node.NewRule()
	closing.Hide = true
	closing.Pre = "Q"
	closing.Post = fmt.Sprintf("1 0 0 1 0 %.4f cm", -height.ToPT())
	x := (dims.Width - width) / 2
	y := (dims.Height + height) / 2
	fe.Doc.RegisterCallback(document.CallbackPreShipout, func(page *document.Page) {
		body := mark.Copy().(*node.VList)
		open := open.Copy()
		closing := closing.Copy()
		open.SetNext(body)
		body.SetPrev(open)
		body.SetNext(closing)
		closing.SetPrev(body)
		vl := node.Vpack(open)
		page.Background = append(page.Background, document.Object{Vlist: vl, X: x, Y: y})
	})
	return nil
}
