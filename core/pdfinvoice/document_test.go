package pdfinvoice

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boxesandglue/boxesandglue/backend/bag"
	"github.com/boxesandglue/boxesandglue/backend/document"
	"github.com/boxesandglue/boxesandglue/backend/node"
	"papierleicht.de/core/invoicelogo"
	"papierleicht.de/core/model"
)

func documentCompany(t *testing.T, logo bool) *model.Company {
	t.Helper()
	c := &model.Company{
		Name: "Muster GmbH", ContactName: "Max Mustermann", Email: "kontakt@example.de", Phone: "030 123456",
		VATID: "DE123456789", TaxNumber: "12/345/67890", IBAN: "DE89370400440532013000", BIC: "COBADEFFXXX", BankName: "Musterbank",
		Address: model.Address{Street: "Musterweg 1", Postcode: "10115", City: "Berlin", Country: "DE"},
	}
	if logo {
		img := image.NewNRGBA(image.Rect(0, 0, 1200, 400))
		for y := 40; y < 360; y++ {
			for x := 60; x < 1140; x++ {
				c := color.NRGBA{R: 57, G: 126, B: 107, A: 255}
				if x > 420 && (y/40)%2 == 0 {
					c = color.NRGBA{R: 41, G: 63, B: 58, A: 255}
				}
				img.SetNRGBA(x, y, c)
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		l, err := invoicelogo.Normalize(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		c.Logo = l.Encode()
	}
	return c
}

func documentRecipient() *Recipient {
	return &Recipient{Name: "Beispielkunde AG", Contact: "Erika Musterfrau", Address: model.Address{Street: "Kundenweg 2", Postcode: "20095", City: "Hamburg", Country: "DE"}}
}

// typeset is what RenderDocument put on its pages.
type typeset struct {
	pages []string
	// overfull lists lines wider than their box.
	overfull []string
}

// text is the text of all pages without their footers.
func (s typeset) text() string {
	var b strings.Builder
	for i, page := range s.pages {
		b.WriteString(body(page, i+1))
		b.WriteString("\n")
	}
	return b.String()
}

// renderDocumentPages renders doc and reads the text of every page, the
// watermark included, in the order it was set. E_RECHNUNG_STUDIO_DOCUMENT_TEST_OUTPUT
// keeps the PDF to look at.
func renderDocumentPages(t *testing.T, name string, company *model.Company, doc Document) ([]byte, typeset) {
	t.Helper()
	var got typeset
	inspectDocumentPages = func(pages []*document.Page) {
		// Only the last pass counts.
		got = typeset{}
		for _, page := range pages {
			var b strings.Builder
			for _, obj := range append(append([]document.Object(nil), page.Background...), page.Objects...) {
				if obj.Vlist != nil {
					readNodes(obj.Vlist, &b, &got.overfull)
				}
			}
			got.pages = append(got.pages, strings.ReplaceAll(b.String(), "​", ""))
		}
	}
	defer func() { inspectDocumentPages = nil }()
	data, err := RenderDocument(company, doc)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || len(got.pages) == 0 {
		t.Fatalf("%s: no PDF", name)
	}
	if dir := os.Getenv("E_RECHNUNG_STUDIO_DOCUMENT_TEST_OUTPUT"); dir != "" {
		if err = os.WriteFile(filepath.Join(dir, name+".pdf"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return data, got
}

func readNodes(n node.Node, b *strings.Builder, overfull *[]string) {
	switch v := n.(type) {
	case *node.VList:
		for c := v.List; c != nil; c = c.Next() {
			readNodes(c, b, overfull)
		}
	case *node.HList:
		var line strings.Builder
		for c := v.List; c != nil; c = c.Next() {
			readNodes(c, &line, overfull)
		}
		if len(overfullPieces(v)) > 0 {
			*overfull = append(*overfull, line.String())
		}
		b.WriteString(line.String())
		b.WriteString(" ")
	case *node.Glyph:
		b.WriteString(v.Components)
	case *node.Glue:
		b.WriteString(" ")
	}
}

// inOrder reports whether the parts appear in text one after another.
func inOrder(text string, parts ...string) error {
	rest := text
	for _, p := range parts {
		i := strings.Index(rest, p)
		if i < 0 {
			return fmt.Errorf("%q missing or out of order", p)
		}
		rest = rest[i+len(p):]
	}
	return nil
}

// squeeze drops the spaces the typesetter puts between words and lines and
// the hyphens it adds, so a word broken over two lines reads as one again.
// Texts compared with it contain no hyphen of their own.
func squeeze(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), ""), "-", "")
}

// body is the text of a page without its footer.
func body(page string, number int) string {
	if i := strings.LastIndex(page, fmt.Sprintf("Seite %d", number)); i >= 0 {
		return page[:i]
	}
	return page
}

func everyBlock() []Block {
	return []Block{
		Paragraph{Text: Text{{Text: "Sehr geehrte Damen und Herren,\nwir bestätigen den "}, Bold("Erhalt der Unterlagen"), {Text: " und fassen die Angaben zusammen."}}},
		Heading{Text: "Angaben zum Gegenstand"},
		Fields{{Label: "Bezeichnung", Value: "Kaffeemaschine Modell K-200"}, {Label: "Seriennummer", Value: "SN-2026-0042"}, {Label: "Zustand", Value: "gebraucht, geprüft"}},
		Heading{Text: "Aufstellung"},
		Table{
			Columns: []Column{{Title: "Pos.", Width: 1}, {Title: "Leistung", Width: 5}, {Title: "Menge", Numeric: true, Width: 2}, {Title: "Betrag", Numeric: true, Width: 2}},
			Rows:    [][]string{{"1", "Reinigung", "1", "40,00 €"}, {"2", "Ersatzteil Dichtung", "2", "18,00 €"}},
			Total:   []string{"", "Summe", "", "58,00 €"},
		},
		Notice{Title: "Wichtiger Hinweis", Text: Text{{Text: "Mit der Unterschrift bestätigen beide Seiten den "}, Bold("Zustand bei Übergabe"), {Text: "."}}},
		Checkbox{Text: Plain("Die Bedienungsanleitung wurde übergeben.")},
		Space{Millimetres: 4},
		Signatures{{Label: "Übergeben", Name: "Max Mustermann"}, {Label: "Übernommen", Name: "Erika Musterfrau"}},
		PageBreak{},
		Paragraph{Text: Plain("Anlage auf der zweiten Seite.")},
	}
}

func TestDocumentSetsEveryBlockInOrder(t *testing.T) {
	doc := Document{Title: "Übergabeprotokoll", Number: "UP-2026-001", Date: time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC), Recipient: documentRecipient(), Blocks: everyBlock()}
	_, got := renderDocumentPages(t, "document-every-block", documentCompany(t, false), doc)
	if err := inOrder(got.text(),
		"Muster GmbH", "Musterweg 1", "Beispielkunde AG", "Erika Musterfrau", "Kundenweg 2", "20095 Hamburg",
		"Übergabeprotokoll UP-2026-001", "Datum", "23.11.2026",
		"Sehr geehrte Damen und Herren,", "Erhalt der Unterlagen", "Angaben zum Gegenstand", "Seriennummer", "SN-2026-0042",
		"Aufstellung", "Leistung", "Betrag", "Reinigung", "40,00 €", "Summe", "58,00 €",
		"Wichtiger Hinweis", "Zustand bei Übergabe", "Bedienungsanleitung", "Ort, Datum", "Übergeben", "Max Mustermann", "Ort, Datum", "Übernommen", "Erika Musterfrau",
		"Anlage auf der zweiten Seite.",
	); err != nil {
		t.Fatalf("%v\n%s", err, got.text())
	}
	last := got.pages[len(got.pages)-1]
	if len(got.pages) < 2 || !strings.Contains(last, "Anlage auf der zweiten Seite.") || strings.Contains(last, "Übernommen") || !strings.Contains(last, fmt.Sprintf("Seite %d", len(got.pages))) || !strings.Contains(last, "Musterbank") {
		t.Fatalf("the page break must start a new page with head and footer: %s", last)
	}
	for _, footer := range []string{"Musterbank", "IBAN: DE89 3704 0044 0532 0130 00", "BIC: COBADEFFXXX", "kontakt@example.de", "USt-IdNr.: DE123456789", "Steuernummer: 12/345/67890", "Seite 1"} {
		if !strings.Contains(got.pages[0], footer) {
			t.Errorf("footer misses %q", footer)
		}
	}
	if strings.Contains(got.text(), "ENTWURF") {
		t.Fatal("a document that is no draft carries the watermark")
	}
	doc.Draft = true
	_, draft := renderDocumentPages(t, "document-every-block-draft", documentCompany(t, true), doc)
	if len(draft.pages) != len(got.pages) || strings.Count(draft.text(), "ENTWURF") != len(got.pages) {
		t.Fatalf("a draft must carry the watermark on each of its %d pages", len(got.pages))
	}
}

func TestDocumentWithoutRecipientNumberDateOrLogo(t *testing.T) {
	doc := Document{Title: "Projektübersicht", Blocks: []Block{Paragraph{Text: Plain("Nur ein Absatz.")}}}
	_, got := renderDocumentPages(t, "document-plain", documentCompany(t, false), doc)
	text := got.text()
	if err := inOrder(text, "Muster GmbH", "Musterweg 1", "Projektübersicht", "Nur ein Absatz."); err != nil {
		t.Fatal(err, text)
	}
	if strings.Contains(text, "Datum") || strings.Contains(text, "Beispielkunde") || strings.Count(text, "Muster GmbH · Musterweg 1") != 0 {
		t.Fatalf("empty head fields printed: %s", text)
	}
	if _, err := RenderDocument(nil, doc); err == nil {
		t.Fatal("a document without company data rendered")
	}
}

func TestDocumentWithLogo(t *testing.T) {
	doc := Document{Title: "Bestätigung", Number: "B-7", Recipient: documentRecipient(), Blocks: everyBlock()[:3]}
	with, got := renderDocumentPages(t, "document-logo", documentCompany(t, true), doc)
	if !bytes.Contains(with, []byte("/Subtype /Image")) && !bytes.Contains(with, []byte("/Subtype/Image")) {
		t.Fatal("the logo is missing")
	}
	if err := inOrder(got.text(), "Muster GmbH", "Beispielkunde AG", "Bestätigung B-7"); err != nil {
		t.Fatal(err)
	}
	without, _ := renderDocumentPages(t, "document-no-logo", documentCompany(t, false), doc)
	if bytes.Contains(without, []byte("/Subtype /Image")) || bytes.Contains(without, []byte("/Subtype/Image")) {
		t.Fatal("an image appeared without a logo")
	}
}

func TestDocumentWatermark(t *testing.T) {
	doc := Document{Title: "Vertrag", Draft: true, Blocks: []Block{Paragraph{Text: Plain("Erste Seite.")}, PageBreak{}, Paragraph{Text: Plain("Zweite Seite.")}}}
	_, got := renderDocumentPages(t, "document-draft", documentCompany(t, false), doc)
	if len(got.pages) != 2 {
		t.Fatalf("%d pages", len(got.pages))
	}
	for i, page := range got.pages {
		if !strings.HasPrefix(strings.TrimSpace(page), "ENTWURF") {
			t.Fatalf("page %d: the watermark must lie under the content: %s", i+1, page)
		}
	}
	doc.Draft = false
	_, plain := renderDocumentPages(t, "document-final", documentCompany(t, false), doc)
	if strings.Contains(plain.text(), "ENTWURF") {
		t.Fatal("watermark without Draft")
	}
	for i := range plain.pages {
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(got.pages[i]), "ENTWURF")) != strings.TrimSpace(plain.pages[i]) {
			t.Fatalf("page %d: the watermark changed the content", i+1)
		}
	}
}

func TestDocumentLongTableFlowsWithItsHeader(t *testing.T) {
	var rows [][]string
	for i := 1; i <= 90; i++ {
		rows = append(rows, []string{fmt.Sprint(i), fmt.Sprintf("Arbeitsschritt %03d mit einer Beschreibung", i), "1,5", fmt.Sprintf("%d,00 €", 40+i)})
	}
	doc := Document{Title: "Leistungsnachweis", Recipient: documentRecipient(), Blocks: []Block{
		Paragraph{Text: Plain("Die folgenden Arbeiten wurden erbracht.")},
		Table{Columns: []Column{{Title: "Nr.", Width: 1}, {Title: "Tätigkeit", Width: 6}, {Title: "Stunden", Numeric: true, Width: 2}, {Title: "Betrag", Numeric: true, Width: 2}}, Rows: rows, Total: []string{"", "Summe", "135,0", "7.695,00 €"}},
		Signatures{{Label: "Auftraggeber"}},
	}}
	_, got := renderDocumentPages(t, "document-long-table", documentCompany(t, true), doc)
	if len(got.pages) < 3 {
		t.Fatalf("90 rows must need several pages, got %d", len(got.pages))
	}
	for i, page := range got.pages {
		if !strings.Contains(page, fmt.Sprintf("Seite %d", i+1)) || !strings.Contains(page, "Musterbank") {
			t.Errorf("page %d lacks footer or page number", i+1)
		}
		if i > 0 && !strings.Contains(page, "Tätigkeit") {
			t.Errorf("page %d does not repeat the table header", i+1)
		}
	}
	var order []string
	for i := 1; i <= 90; i++ {
		order = append(order, fmt.Sprintf("Arbeitsschritt %03d", i))
	}
	if err := inOrder(got.text(), append(order, "Summe", "7.695,00 €", "Auftraggeber")...); err != nil {
		t.Fatal(err)
	}
	last := got.pages[len(got.pages)-1]
	if !strings.Contains(last, "Ort, Datum") || !strings.Contains(last, "Auftraggeber") {
		t.Fatal("the signature field was split")
	}
}

// A heading never ends a page, and notice and signatures stay in one piece:
// a sweep of fillers puts them at every height of the first page.
func TestDocumentKeepsHeadingsNoticesAndSignaturesTogether(t *testing.T) {
	clause := strings.Repeat("Diese Klausel muss zusammenhängend gelesen werden. ", 6)
	follows := map[string]Block{
		"notice":    Notice{Title: "Haftung", Text: Plain(clause)},
		"paragraph": Paragraph{Text: Plain(clause)},
		"fields":    Fields{{Label: "Gegenstand", Value: "Werkbank"}, {Label: "Zustand", Value: "neuwertig"}},
		"table":     Table{Columns: []Column{{Title: "Gegenstand"}, {Title: "Wert", Numeric: true}}, Rows: [][]string{{"Werkbank", "120,00 €"}, {"Schraubstock", "40,00 €"}}},
		"checkbox":  Checkbox{Text: Plain("Ich habe die Klausel gelesen.")},
		"signature": Signatures{{Label: "Auftraggeber"}},
	}
	for kind, block := range follows {
		for fillers := 8; fillers <= 30; fillers++ {
			var blocks []Block
			for i := range fillers {
				blocks = append(blocks, Paragraph{Text: Plain(fmt.Sprintf("Füllabsatz %02d mit etwas Text, damit die Seite sich füllt und die Blöcke ans Seitenende rücken.", i))})
			}
			blocks = append(blocks,
				Heading{Text: "Besondere Vereinbarung"}, block,
				Notice{Title: "Haftung", Text: Plain(clause)},
				Checkbox{Text: Plain("Ich habe die Klausel gelesen.")},
				Signatures{{Label: "Auftraggeber", Name: "Erika Musterfrau"}, {Label: "Auftragnehmer", Name: "Max Mustermann"}},
			)
			name := fmt.Sprintf("document-keep-%s-%02d", kind, fillers)
			_, got := renderDocumentPages(t, name, documentCompany(t, false), Document{Title: "Vereinbarung", Recipient: documentRecipient(), Blocks: blocks})
			for i, page := range got.pages {
				if i < len(got.pages)-1 && strings.HasSuffix(strings.TrimSpace(body(page, i+1)), "Besondere Vereinbarung") {
					t.Errorf("%s: the heading ends page %d", name, i+1)
				}
				if n := strings.Count(squeeze(page), squeeze("Haftung"+clause)); n != strings.Count(page, "Haftung") {
					t.Errorf("%s: a notice is split on page %d", name, i+1)
				}
				if strings.Contains(page, "Auftragnehmer") && strings.Count(page, "Ort, Datum") < 2 {
					t.Errorf("%s: the signatures are split on page %d", name, i+1)
				}
			}
			if err := inOrder(got.text(), "Füllabsatz 00", "Besondere Vereinbarung", "Haftung", "Klausel gelesen", "Auftraggeber", "Auftragnehmer"); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestDocumentEscapesTextAndBreaksLongWords(t *testing.T) {
	serial := strings.Repeat("SN0123456789ABCDEF", 12)
	letters := strings.Repeat("x", 220)
	markup := `<b>nicht fett</b> & <script>alert("x")</script> {{.Title}} </p></body>`
	doc := Document{
		Title: "Prüfbericht <" + serial + ">", Number: serial, Recipient: &Recipient{Name: serial, Address: model.Address{Street: letters, Postcode: "20095", City: "Hamburg"}},
		Blocks: []Block{
			Heading{Text: serial},
			Paragraph{Text: Text{{Text: markup}, Bold(serial), {Text: "\x00\x1b Steuerzeichen\tTab\r\nZeile " + letters + " https://example.de/" + serial}}},
			Fields{{Label: serial, Value: serial + " " + strings.Repeat("Ein langer Wert mit Leerzeichen. ", 40)}},
			Table{Columns: []Column{{Title: serial}, {Title: "Wert", Numeric: true}}, Rows: [][]string{{serial, serial}, {strings.Repeat("Zelle ", 300)}}},
			Table{Columns: []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}, {Title: "D"}, {Title: "E"}, {Title: "F"}, {Title: "G"}, {Title: "H", Numeric: true}}, Rows: [][]string{{serial, serial, "WWWWWWWWWWWWWWWWWWWW", serial, letters, serial, serial, serial}}},
			Notice{Title: serial, Text: Plain(serial)},
			Checkbox{Text: Plain(serial)},
			Signatures{{Label: serial, Name: serial}},
		},
	}
	company := documentCompany(t, false)
	company.Name = "Muster & Söhne <GmbH> " + serial
	_, got := renderDocumentPages(t, "document-long-words", company, doc)
	if len(got.overfull) > 0 {
		t.Fatalf("%d lines run over the edge: %q", len(got.overfull), got.overfull)
	}
	text := squeeze(got.text())
	for _, want := range []string{squeeze(markup), "Muster&Söhne<GmbH>", serial, letters, "SteuerzeichenTabZeile", "https://example.de/" + serial} {
		if !strings.Contains(text, want) {
			t.Errorf("text lost: %.80q", want)
		}
	}
	if strings.ContainsAny(got.text(), "\x00\x1b") {
		t.Error("control characters reached the page")
	}
	if strings.Count(text, "Zelle") != 300 {
		t.Errorf("a long cell lost text where it continues in the next row: %d", strings.Count(text, "Zelle"))
	}
}

func TestDocumentRejectsBrokenBlocks(t *testing.T) {
	company := documentCompany(t, false)
	for name, block := range map[string]Block{
		"table without columns": Table{Rows: [][]string{{"a"}}},
		"row too long":          Table{Columns: []Column{{Title: "A"}}, Rows: [][]string{{"a", "b"}}},
		"three signatures":      Signatures{{Label: "A"}, {Label: "B"}, {Label: "C"}},
		"no signature":          Signatures{},
		"nil":                   nil,
	} {
		if _, err := RenderDocument(company, Document{Title: "Fehler", Blocks: []Block{block}}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := RenderDocument(company, Document{Title: "Fehler", Blocks: []Block{Paragraph{Text: Plain("Emoji 😀")}}}); err == nil || !strings.Contains(err.Error(), "nicht dargestellt") {
		t.Errorf("a character without glyph: %v", err)
	}
}

func TestDocumentLongParagraphFlowsOverPages(t *testing.T) {
	long := strings.Repeat("Ein sehr langer Absatz aus Nutzerdaten, der über mehrere Seiten fließen muss. ", 400)
	inspect := squeeze("Ein sehr langer Absatz aus Nutzerdaten, der über mehrere Seiten fließen muss.")
	_, got := renderDocumentPages(t, "document-long-paragraph", documentCompany(t, false), Document{Title: "Langer Text", Blocks: []Block{Paragraph{Text: Plain(long)}, Space{Millimetres: 1e9}, Paragraph{Text: Plain("ENDE")}}})
	if len(got.pages) < 4 {
		t.Fatalf("%d pages", len(got.pages))
	}
	if strings.Count(squeeze(got.text()), inspect) != 400 || !strings.Contains(got.pages[len(got.pages)-1], "ENDE") {
		t.Fatal("text lost")
	}
}

func TestDocumentTextKeepsLineBreaksOfEveryKind(t *testing.T) {
	if got := cleanText("a b c\r\nd\re\tf\x00g\xffh"); got != "a\nb\nc\nd\ne fgh" {
		t.Fatalf("%q", got)
	}
}

// In a group the box stood above its text, and the text touched it.
func TestBoxStandsBesideItsTextInAGroup(t *testing.T) {
	company, text := documentCompany(t, false), Plain("Ich stimme ausdrücklich zu.")
	height := func(name string, blocks ...Block) bag.ScaledPoint {
		var total bag.ScaledPoint
		inspectDocumentPages = func(pages []*document.Page) {
			total = 0
			for _, obj := range pages[0].Objects {
				if obj.Vlist != nil {
					total += obj.Vlist.Height + obj.Vlist.Depth
				}
			}
		}
		defer func() { inspectDocumentPages = nil }()
		if _, err := RenderDocument(company, Document{Title: name, Blocks: blocks}); err != nil {
			t.Fatal(err)
		}
		return total
	}
	box, paragraph := height("Vertrag", Together{Checkbox{Text: text}}), height("Vertrag", Together{Paragraph{Text: text}})
	if box-paragraph >= bag.MustSP("4mm") {
		t.Errorf("a group with a box is %s high, with the text alone %s: the box takes a line of its own", box, paragraph)
	}
}

func TestTogetherKeepsAClauseWithItsBoxAndSignature(t *testing.T) {
	clause := strings.Repeat("Ansprüche wegen Mängeln verjähren in einem Jahr ab Übergabe. ", 5)
	for fillers := 8; fillers <= 30; fillers++ {
		var blocks []Block
		for i := range fillers {
			blocks = append(blocks, Paragraph{Text: Plain(fmt.Sprintf("Füllabsatz %02d mit etwas Text, damit die Seite sich füllt und die Gruppe ans Seitenende rückt.", i))})
		}
		blocks = append(blocks,
			Together{
				Notice{Title: "Gesonderte Vereinbarung", Text: Plain(clause)},
				Checkbox{Text: Plain("Ich stimme ausdrücklich zu.")},
				Signatures{{Label: "Käufer", Name: "Erika Musterfrau"}},
			},
			Paragraph{Text: Plain("Danach geht es weiter.")},
		)
		name := fmt.Sprintf("document-together-%02d", fillers)
		_, got := renderDocumentPages(t, name, documentCompany(t, false), Document{Title: "Kaufvertrag", Blocks: blocks})
		for i, page := range got.pages {
			if strings.Contains(page, "Gesonderte Vereinbarung") && (!strings.Contains(page, "ausdrücklich zu") || !strings.Contains(page, "Erika Musterfrau")) {
				t.Errorf("%s: the group is split after page %d", name, i+1)
			}
		}
		if err := inOrder(got.text(), "Füllabsatz 00", "Gesonderte Vereinbarung", "ausdrücklich zu", "Erika Musterfrau", "Danach geht es weiter"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A group longer than a page flows over pages and loses nothing.
	var long Together
	for i := range 60 {
		long = append(long, Paragraph{Text: Plain(fmt.Sprintf("Abweichung %02d: Steinschlag in der Windschutzscheibe.", i))})
	}
	long = append(long, Signatures{{Label: "Käufer"}})
	_, got := renderDocumentPages(t, "document-together-long", documentCompany(t, false), Document{Title: "Kaufvertrag", Blocks: []Block{long}})
	if inOrder(got.text(), "Abweichung 00", "Abweichung 59", "Käufer") != nil {
		t.Fatalf("long group: %d pages", len(got.pages))
	}
	// It flows: the last lines stand on a page after the first ones.
	first, last := -1, -1
	for i, page := range got.pages {
		if strings.Contains(page, "Abweichung 00") {
			first = i
		}
		if strings.Contains(page, "Abweichung 59") && strings.Contains(page, "Käufer") {
			last = i
		}
	}
	if first < 0 || last <= first {
		t.Fatalf("long group not flowing: first on page %d, last with signature on page %d", first+1, last+1)
	}
	for _, bad := range []Block{Together{Together{}}, Together{PageBreak{}}} {
		if _, err := RenderDocument(documentCompany(t, false), Document{Title: "x", Blocks: []Block{bad}}); err == nil {
			t.Errorf("%T accepted in a group", bad.(Together)[0])
		}
	}
}
