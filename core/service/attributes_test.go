package service

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/invoicexml"
	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
	"papierleicht.de/core/profile"
)

var testAttributes = []model.LineAttribute{{Name: "Seriennummer", Value: "SN-2026-0042"}, {Name: "Farbe", Value: "Blau & Grün <matt>"}}

// Item attributes reach the XML of every format and kind the app writes, as
// BG-32 where the profile has it and as the line note in BASIC, which has
// not. The fixtures join the comparison with the official validators.
func TestSupportedFormatsWithLineAttributes(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := testCompany()
	c.Phone = "+49 30 1234567"
	c.Endpoint, c.EndpointScheme = c.Email, "EM"
	if _, err = s.SaveCompany(c); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"facturx-en16931", "facturx-basic", "facturx-extended", "xrechnung-cii", "xrechnung-ubl"} {
		for _, kind := range []string{"invoice", "credit-note", "corrected-invoice"} {
			t.Run(id+"/"+kind, func(t *testing.T) {
				f, _ := profile.Get(id)
				d := testDraft()
				d.Profile, d.Syntax, d.Kind = id, f.Syntax, kind
				if kind == "corrected-invoice" {
					d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate = "OLD-42", "2026-09-01"
				}
				d.BuyerReference = "04011000-12345-03"
				d.Customer.Endpoint, d.Customer.EndpointScheme = d.Customer.Email, "EM"
				d.Lines[0].Attributes = testAttributes
				d.Lines = append(d.Lines, model.InvoiceLine{ID: "2", Name: "Ohne Merkmale", Quantity: "1", Unit: "C62", UnitPrice: "10.00", TaxRate: "19", TaxCategory: "S"})
				v, err := s.ValidateInvoice(d)
				if err != nil || v.Validation.State != "valid" {
					t.Fatalf("%v: %+v", err, v.Validation)
				}
				parsed, err := invoicexml.Parse([]byte(v.XML))
				if err != nil {
					t.Fatal(err)
				}
				first, second := parsed.InvoiceLines[0], parsed.InvoiceLines[1]
				if len(second.Characteristics) != 0 {
					t.Fatalf("attributes on the wrong line: %+v", second.Characteristics)
				}
				if f.Conformance == "BASIC" {
					if len(first.Characteristics) != 0 || !strings.Contains(first.Note, "Seriennummer: SN-2026-0042\nFarbe: Blau & Grün <matt>") {
						t.Fatalf("BASIC note %q, attributes %+v", first.Note, first.Characteristics)
					}
				} else if len(first.Characteristics) != 2 || first.Characteristics[0].Description != "Seriennummer" || first.Characteristics[0].Value != "SN-2026-0042" || first.Characteristics[1].Value != "Blau & Grün <matt>" {
					t.Fatalf("attributes %+v", first.Characteristics)
				}
				// The PDF, and the view of a received e-invoice, read them
				// from the XML.
				html, err := pdfinvoice.HTML([]byte(v.XML), nil, nil, pdfinvoice.PaymentQROptions{})
				if err != nil || !strings.Contains(html, "Seriennummer: SN-2026-0042") || !strings.Contains(html, "Farbe: Blau &amp; Grün &lt;matt&gt;") {
					t.Fatalf("attributes missing from the page: %v", err)
				}
				writeFormatFixture(t, id+"-"+kind+"-attributes", []byte(v.XML), v.Validation)
				if kind != "invoice" {
					return
				}
				// The issued PDF joins the comparison with the official validators.
				d.Number = "MERKMALE-" + strings.ToUpper(id)
				issued, err := s.IssueInvoice(d)
				if err != nil {
					t.Fatal(err)
				}
				pdf, err := s.invoicePDF(issued.Draft.ID)
				if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
					t.Fatalf("PDF: %v", err)
				}
				if path := os.Getenv("E_RECHNUNG_STUDIO_FORMAT_TEST_OUTPUT"); path != "" {
					if err = os.WriteFile(filepath.Join(path, id+"-invoice-attributes.pdf"), pdf, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestIncompleteLineAttributeIsExplainedBeforeTheXML(t *testing.T) {
	s := newTestService(t)
	for _, a := range []model.LineAttribute{{Name: "Seriennummer"}, {Value: "SN-1"}, {Name: " ", Value: "SN-1"}} {
		d := testDraft()
		d.Lines[0].Attributes = []model.LineAttribute{{Name: "Farbe", Value: "Blau"}, a}
		v, err := s.ValidateInvoice(d)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, issue := range v.Validation.Issues {
			if issue.Field == "lines.0.attributes" && strings.Contains(issue.Message, "Namen und einen Wert") && strings.HasPrefix(issue.Message, "Position 1:") {
				found = true
			}
		}
		if v.Validation.State == "valid" || !found {
			t.Fatalf("%+v: %+v", a, v.Validation)
		}
	}
	// An attribute left empty on both sides is no attribute.
	d := testDraft()
	d.Lines[0].Attributes = []model.LineAttribute{{Name: " ", Value: ""}}
	v, err := s.ValidateInvoice(d)
	if err != nil || v.Validation.State != "valid" || strings.Contains(v.XML, "ApplicableProductCharacteristic") {
		t.Fatalf("%v %+v", err, v.Validation)
	}
}

// Attributes are printed below the position; an invoice without them keeps
// its rows. E_RECHNUNG_STUDIO_PDF_TEST_OUTPUT keeps sample PDFs to look at.
func TestLineAttributesInThePDF(t *testing.T) {
	s := newTestService(t)
	many := []model.LineAttribute{}
	for _, name := range []string{"Seriennummer", "Charge", "Farbe", "Größe", "Material", "Baujahr", "Zustand", "Lagerort", "Gewicht", "Abmessungen", "Hersteller", "Modell", "Prüfdatum", "Garantie"} {
		many = append(many, model.LineAttribute{Name: name, Value: name + " der Position"})
	}
	long := []model.LineAttribute{
		{Name: "Seriennummer", Value: strings.Repeat("SN0123456789ABCDEF", 8)},
		{Name: "Hinweis zum Zustand", Value: strings.Repeat("Leichte Gebrauchsspuren an der Oberseite, voll funktionsfähig. ", 12)},
	}
	pages := []model.InvoiceLine{}
	for i := range 18 {
		pages = append(pages, model.InvoiceLine{ID: string(rune('a' + i)), Name: "Gerät " + string(rune('A'+i)), Description: "Gebraucht, geprüft", Quantity: "1", Unit: "C62", UnitPrice: "120.00", TaxRate: "19", TaxCategory: "S",
			Attributes: []model.LineAttribute{{Name: "Seriennummer", Value: "SN-2026-" + string(rune('A'+i)) + "-0042"}, {Name: "Charge", Value: "CH-7"}, {Name: "Farbe", Value: "Grau"}}})
	}
	cases := map[string][]model.InvoiceLine{
		"one":        {{ID: "1", Name: "Kaffeemaschine", Quantity: "1", Unit: "C62", UnitPrice: "250.00", TaxRate: "19", TaxCategory: "S", Attributes: []model.LineAttribute{{Name: "Seriennummer", Value: "SN-2026-0042"}}}},
		"many":       {{ID: "1", Name: "Maschine", Description: "Mit Zubehör", Quantity: "1", Unit: "C62", UnitPrice: "900.00", TaxRate: "19", TaxCategory: "S", Attributes: many}},
		"long":       {{ID: "1", Name: "Gerät", Quantity: "1", Unit: "C62", UnitPrice: "90.00", TaxRate: "19", TaxCategory: "S", Attributes: long}},
		"page-break": pages,
	}
	out := os.Getenv("E_RECHNUNG_STUDIO_PDF_TEST_OUTPUT")
	for name, lines := range cases {
		d := testDraft()
		d.Number = "MERKMALE-" + strings.ToUpper(name)
		d.Lines = lines
		v, err := s.ValidateInvoice(d)
		if err != nil || v.Validation.State != "valid" {
			t.Fatalf("%s: %v %+v", name, err, v.Validation)
		}
		html, err := pdfinvoice.HTML([]byte(v.XML), nil, nil, pdfinvoice.PaymentQROptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range lines[len(lines)-1].Attributes[:1] {
			if !strings.Contains(html, `class="attributes"`) || !strings.Contains(html, a.Name+": ") {
				t.Fatalf("%s: attribute %q missing from the page", name, a.Name)
			}
		}
		pdf, err := pdfinvoice.Render([]byte(v.XML))
		if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			t.Fatalf("%s: %v", name, err)
		}
		if out != "" {
			if err = os.WriteFile(filepath.Join(out, "attributes-"+name+".pdf"), pdf, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	plain := testDraft()
	v, err := s.ValidateInvoice(plain)
	if err != nil {
		t.Fatal(err)
	}
	html, err := pdfinvoice.HTML([]byte(v.XML), nil, nil, pdfinvoice.PaymentQROptions{})
	if err != nil || strings.Contains(html, `<p class="attributes"`) {
		t.Fatalf("an invoice without attributes shows some: %v", err)
	}
}
