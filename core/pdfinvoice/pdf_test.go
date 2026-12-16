package pdfinvoice

import (
	"github.com/shopspring/decimal"
	"papierleicht.de/core/einvoice"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMarginNoticeBelongsToDescriptionNotTaxColumn(t *testing.T) {
	for _, note := range []string{"Gebrauchtgegenstände/Sonderregelung", "Kunstgegenstände/Sonderregelung", "Sammlungsstücke und Antiquitäten/Sonderregelung"} {
		rows := layoutRows([]einvoice.InvoiceLine{
			{ItemName: "Normal", TaxCategoryCode: "S", TaxRateApplicablePercent: decimal.NewFromInt(19)},
			{ItemName: "Sonderregelung", TaxCategoryCode: "E", Note: note},
			{ItemName: "Nullsteuersatz", TaxCategoryCode: "Z"},
		})
		if rows[0].TaxLabel != "19 %" || rows[1].TaxLabel != "—" || rows[1].Details != note || rows[2].TaxLabel != "0 %" {
			t.Fatalf("incorrect tax presentation: %+v", rows)
		}
	}
	legacy := layoutRows([]einvoice.InvoiceLine{{ItemName: "Altbestand", TaxCategoryCode: "E"}}, true)
	if legacy[0].TaxLabel != "—" || !strings.Contains(legacy[0].Details, "Differenzbesteuerung") {
		t.Fatalf("legacy margin position unlabelled: %+v", legacy)
	}
}

func TestLongRowsPreserveEveryCharacter(t *testing.T) {
	name := strings.Repeat("Lange Bezeichnung äöü ", 30)
	description := strings.Repeat("Details\nmit mehreren Zeilen und Umlauten. ", 400)
	rows := layoutRows([]einvoice.InvoiceLine{{LineID: "1", ItemName: name, Description: description}})
	var gotName, gotDescription strings.Builder
	for i, row := range rows {
		gotName.WriteString(row.Heading)
		gotDescription.WriteString(row.Details)
		if i > 0 && !row.Continuation {
			t.Fatal("continuation repeats monetary values")
		}
		if len([]rune(row.Heading)) > 180 || len([]rune(row.Details)) > 300 {
			t.Fatal("unbounded table row")
		}
	}
	if gotName.String() != name || gotDescription.String() != description {
		t.Fatal("text lost during pagination")
	}
}

func TestBasicLineNoteIsVisibleWithoutLosingText(t *testing.T) {
	note := strings.Repeat("Vollständige Positionsnotiz mit Umlauten.\n", 80)
	rows := layoutRows([]einvoice.InvoiceLine{{LineID: "1", ItemName: "Beratung", Note: note}})
	var text strings.Builder
	for _, row := range rows {
		text.WriteString(row.Details)
	}
	if text.String() != note {
		t.Fatal("BASIC position note missing from PDF rows")
	}
}

func TestNotePaginationPreservesTextAndBoundsNewlines(t *testing.T) {
	note := strings.Repeat("Hinweis\n", 100) + "ENDE"
	inv := &einvoice.Invoice{PaymentReference: note}
	var rows []string
	groups := bottomGroups(inv)
	for g, group := range groups {
		for i, row := range group {
			// The notes are the last group and one note, so each row but the last
			// continues.
			if g == len(groups)-1 && row.More != (i < len(group)-1) {
				t.Fatalf("row %d: More %v, but %d rows", i, row.More, len(group))
			}
			if g == len(groups)-1 {
				rows = append(rows, row.Text)
			}
			if strings.Count(row.Text, "\n") > 12 || len([]rune(row.Text)) > noteRunes {
				t.Fatal("note row can exceed page height")
			}
		}
	}
	// Each row is a line of the note; the line breaks are the ends of the rows.
	if strings.Join(rows, "\n") != note {
		t.Fatal("payment note lost during pagination")
	}
}

func TestAdvanceIsNamedOnTheDocument(t *testing.T) {
	cases := map[string]*einvoice.Invoice{
		"Factur-X":  {InvoiceTypeCode: 386},
		"XRechnung": {InvoiceTypeCode: 380, Notes: []einvoice.Note{{Text: "Anzahlungsrechnung"}}},
	}
	for name, inv := range cases {
		if !isAdvance(inv) {
			t.Errorf("%s: not recognised", name)
		}
	}
	if isAdvance(&einvoice.Invoice{InvoiceTypeCode: 380, Notes: []einvoice.Note{{Text: "Zahlbar sofort"}}}) {
		t.Error("ordinary invoice taken for an advance")
	}
}

func TestRemainderInvoiceIsNamedOnTheDocument(t *testing.T) {
	remainder := &einvoice.Invoice{InvoiceTypeCode: 380, Notes: []einvoice.Note{{Text: "Restrechnung. Gesamtentgelt ohne Umsatzsteuer 10.000,00 EUR"}}}
	if !isRemainder(remainder) || isAdvance(remainder) {
		t.Error("remainder invoice not recognised")
	}
	if got := title(remainder, nil); got != "Restrechnung" {
		t.Errorf("title %q", got)
	}
	if isRemainder(&einvoice.Invoice{InvoiceTypeCode: 380, Notes: []einvoice.Note{{Text: "Die Restrechnung folgt später."}}}) {
		t.Error("a note that only mentions it makes an ordinary invoice a remainder invoice")
	}
}

func TestRemainderInvoiceRefersToItsAdvances(t *testing.T) {
	date := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	refs := []einvoice.ReferencedDocument{{ID: "AR-1", Date: date}, {ID: "AR-2"}}
	party := einvoice.Party{PostalAddress: &einvoice.PostalAddress{}}
	remainder := &einvoice.Invoice{InvoiceTypeCode: 380, Seller: party, Buyer: party, InvoiceReferencedDocument: refs, Notes: []einvoice.Note{{Text: "Restrechnung. Gesamtentgelt ohne Umsatzsteuer 10.000,00 EUR"}}}
	got := openingOf(remainder, documentHead{}, nil, "").References
	if want := []string{"Bezug: Anzahlungsrechnung AR-1 vom 02.03.2026", "Bezug: Anzahlungsrechnung AR-2"}; !slices.Equal(got, want) {
		t.Errorf("remainder references %q, want %q", got, want)
	}
	credit := &einvoice.Invoice{InvoiceTypeCode: 381, Seller: party, Buyer: party, InvoiceReferencedDocument: refs[:1]}
	if got := openingOf(credit, documentHead{}, nil, "").References; len(got) != 1 || got[0] != "Bezug: Rechnung AR-1 vom 02.03.2026" {
		t.Errorf("credit note references %q", got)
	}
}

func TestGermanMoneyGroupsThousands(t *testing.T) {
	for in, want := range map[string]string{"3400": "3.400,00", "1234567.5": "1.234.567,50", "999.99": "999,99", "-1000": "-1.000,00"} {
		if got := germanMoney(decimal.RequireFromString(in)); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestAttributesKeepEveryCharacterInBoundedRows(t *testing.T) {
	var attributes []einvoice.Characteristic
	var want strings.Builder
	for i := range 30 {
		a := einvoice.Characteristic{Description: "Merkmal " + strings.Repeat("ä", i), Value: strings.Repeat("Wert ", i)}
		if i == 7 {
			a.Value = strings.Repeat("SN0123456789", 60)
		}
		attributes = append(attributes, a)
		want.WriteString(a.Description + ": " + a.Value)
	}
	rows := layoutRows([]einvoice.InvoiceLine{{LineID: "1", ItemName: "Gerät", Characteristics: attributes}, {LineID: "2", ItemName: "Ohne"}})
	var got strings.Builder
	for i, row := range rows {
		if row.LineID == "2" {
			if row.Attributes != "" || row.RowClass() != "" || i != len(rows)-1 {
				t.Fatalf("a line without attributes changed: %+v", row)
			}
			continue
		}
		if len([]rune(row.Attributes)) > 600 || strings.Count(row.Attributes, "\n") >= 12 {
			t.Fatalf("unbounded row %d: %q", i, row.Attributes)
		}
		if i > 0 && (!row.Continuation || !row.Follows || !rows[i-1].Joined) {
			t.Fatalf("row %d does not continue the position: %+v", i, row)
		}
		for _, word := range strings.Fields(strings.ReplaceAll(row.Attributes, "​", " ")) {
			if len([]rune(word)) > 24 {
				t.Fatalf("word %q cannot wrap", word)
			}
		}
		got.WriteString(strings.NewReplacer("​", "", "\n", "").Replace(row.Attributes))
	}
	if got.String() != strings.ReplaceAll(want.String(), "\n", "") {
		t.Fatal("attribute text lost during pagination")
	}
}

// The article number closes a line, also one whose attributes fill several rows.
func TestTheArticleNumberStandsOnTheLastRow(t *testing.T) {
	line := einvoice.InvoiceLine{LineID: "1", ItemName: "Gerät", Description: strings.Repeat("Wort ", 200), ArticleNumber: "A-1"}
	rows := layoutRows([]einvoice.InvoiceLine{line, line})
	last := 0
	for i, row := range rows {
		if row.Last {
			last++
			if i+1 < len(rows) && rows[i+1].Continuation {
				t.Fatalf("row %d is not the last of its line", i)
			}
		}
	}
	if last != 2 || len(rows) <= 2 {
		t.Fatalf("%d of %d rows", last, len(rows))
	}
}

// The user sets the paragraphs of a note: a row ends where a line of the note
// ends and nowhere else, and keeps an empty line between two paragraphs.
func TestNoteRowsFollowTheParagraphsOfTheUser(t *testing.T) {
	sentence := "Bitte überweisen Sie den Betrag mit der Rechnungsnummer als Verwendungszweck. "
	paragraph := strings.TrimSpace(strings.Repeat(sentence, 12))
	note := paragraph + "\nZweite Zeile.\n\nNeuer Absatz nach einer Leerzeile."
	rows := noteChunks(note)
	want := []string{paragraph, "Zweite Zeile.", "\nNeuer Absatz nach einer Leerzeile."}
	if strings.Join(rows, "|") != strings.Join(want, "|") {
		t.Fatalf("rows %q", rows)
	}
	for _, row := range rows {
		if strings.HasSuffix(row, "\n") {
			t.Errorf("row ends with a line break, which prints an empty line: %q", row)
		}
	}
	if strings.Join(rows, "\n") != note {
		t.Fatal("note text changed")
	}
	if noteChunks("") != nil || noteChunks("\n") != nil {
		t.Fatal("an empty note makes rows")
	}
	// The empty line becomes space above the row: a line break that opens a
	// paragraph prints none.
	rowsOf := bottomGroups(&einvoice.Invoice{Notes: []einvoice.Note{{Text: note + "\n\n"}}})[1]
	last := rowsOf[len(rowsOf)-1]
	if len(rowsOf) != 3 || last.Text != "Neuer Absatz nach einer Leerzeile." || last.Space != 1 || last.SpaceAbove() != "13.05pt" || rowsOf[1].Space != 0 {
		t.Fatalf("rows %+v", rowsOf)
	}
}

// Only a paragraph longer than a row continues in the next row, after a
// sentence, not within one.
func TestLongParagraphContinuesAfterASentence(t *testing.T) {
	sentence := "Bitte überweisen Sie den Betrag mit der Rechnungsnummer als Verwendungszweck. "
	long := strings.TrimSpace(strings.Repeat(sentence, 40))
	rows := bottomGroups(&einvoice.Invoice{Notes: []einvoice.Note{{Text: long}}})[1]
	var got strings.Builder
	for i, row := range rows {
		got.WriteString(row.Text)
		if i < len(rows)-1 && !strings.HasSuffix(row.Text, "Verwendungszweck. ") {
			t.Errorf("row %d ends within a sentence: %q", i, row.Text[max(0, len(row.Text)-30):])
		}
	}
	if len(rows) < 2 || got.String() != long {
		t.Fatalf("paragraph in %d rows, text kept %v", len(rows), got.String() == long)
	}
	// A sentence longer than a row still ends the row after a word.
	for _, chunk := range textChunks(strings.Repeat("Wort ", 200), 300) {
		if !strings.HasSuffix(chunk, " ") && chunk != "Wort " {
			t.Errorf("chunk ends within a word: %q", chunk[len(chunk)-10:])
		}
	}
}
