package service

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
)

func TestDocumentDesigns(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	upload, err := s.PrepareCompanyLogo(testLogoUpload(t))
	if err != nil {
		t.Fatal(err)
	}
	settings := model.AppSettings{ExportDirectory: t.TempDir()}
	c := testCompany()
	c.Logo = upload.Logo
	preview := func(design model.DocumentDesign) string {
		t.Helper()
		c.Design = design
		if _, err := s.SaveSettings(settings, &c); err != nil {
			t.Fatal(err)
		}
		d := testDraft()
		html, err := s.InvoiceDocumentHTML(d)
		if err != nil {
			t.Fatal(design, err)
		}
		// E_RECHNUNG_STUDIO_LOGO_TEST_OUTPUT keeps the files to look at.
		if dir := os.Getenv("E_RECHNUNG_STUDIO_LOGO_TEST_OUTPUT"); dir != "" {
			xml, d, company, err := s.previewInvoiceXML(d)
			if err != nil {
				t.Fatal(err)
			}
			pdf, err := pdfinvoice.RenderWithSnapshot(xml, &company, &d.Customer, pdfinvoice.Options{Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			name := fmt.Sprintf("design-%s-%s-%s-%d-%t", design.Layout, design.Accent, design.LogoPosition, design.LogoScale, design.HideSender)
			for ext, data := range map[string][]byte{".pdf": pdf, ".html": []byte(html)} {
				if err = os.WriteFile(filepath.Join(dir, name+ext), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return html
	}
	body := func(html string) string { return html[strings.Index(html, "</style>"):] }

	for _, layout := range []string{model.DesignClassic, model.DesignModern, model.DesignPlain} {
		for _, hide := range []bool{false, true} {
			html := body(preview(model.DocumentDesign{Layout: layout, HideSender: hide}))
			if !strings.Contains(html, `<body class="design-`+layout+`"`) {
				t.Fatalf("%q is not set in its design", layout)
			}
			// Whatever the design leaves out, the details an invoice needs stay.
			for _, want := range []string{`class="return-address"`, c.Name, c.Address.Street, c.Address.Postcode, "TEST-2026-001", "09.09.2026", "23.09.2026", c.VATID, "Beispielkunde AG", "238,00"} {
				if !strings.Contains(html, want) {
					t.Fatalf("%q with hidden sender %t lacks %q", layout, hide, want)
				}
			}
			if strings.Contains(html, "sender-name") == hide {
				t.Fatalf("%q: sender shown although hidden, or missing", layout)
			}
			if strings.Contains(html, "<h2") == false || strings.Count(html, "data-top=") < 20 {
				t.Fatalf("%q: the preview does not know where the PDF sets its text", layout)
			}
		}
	}

	// A note that continues over several rows keeps its place in the page plan.
	for _, layout := range []string{model.DesignClassic, model.DesignModern, model.DesignPlain} {
		preview(model.DocumentDesign{Layout: layout})
		long := testDraft()
		long.Notes = strings.Repeat("Ausführlicher Hinweis mit Zahlungsinformationen.\n", 30)
		if _, err := s.InvoiceDocumentHTML(long); err != nil {
			t.Fatalf("%q: %v", layout, err)
		}
		long = testDraft()
		long.Customer = model.Customer{}
		if _, err := s.InvoiceDocumentHTML(long); err != nil {
			t.Fatalf("%q without a recipient: %v", layout, err)
		}
	}

	// The 3:1 test logo: beside the sender at most 70 mm wide, alone at most
	// 30 mm high.
	for _, tt := range []struct {
		design       model.DocumentDesign
		size, indent string
	}{
		{model.DocumentDesign{}, "width:45.50mm;height:15.17mm", "32.70"},
		{model.DocumentDesign{LogoPosition: model.LogoLeft, LogoScale: 100}, "width:70.00mm;height:23.33mm", "0.00"},
		{model.DocumentDesign{LogoPosition: model.LogoCenter, LogoScale: 100}, "width:70.00mm;height:23.33mm", "50.00"},
		{model.DocumentDesign{HideSender: true}, "width:58.50mm;height:19.50mm", "111.50"},
		{model.DocumentDesign{HideSender: true, LogoPosition: model.LogoLeft, LogoScale: 30}, "width:27.00mm;height:9.00mm", "0.00"},
		{model.DocumentDesign{HideSender: true, LogoPosition: model.LogoCenter, LogoScale: 100}, "width:90.00mm;height:30.00mm", "40.00"},
		// Values out of bounds never leave the area of the logo.
		{model.DocumentDesign{HideSender: true, LogoPosition: "beliebig", LogoScale: 900}, "width:90.00mm;height:30.00mm", "80.00"},
	} {
		html := body(preview(tt.design))
		if !strings.Contains(html, tt.size) || !strings.Contains(html, "margin-left:"+tt.indent+"mm") {
			t.Fatalf("%+v: logo misplaced", tt.design)
		}
	}

	if html := preview(model.DocumentDesign{Accent: "navy"}); !strings.Contains(html, pdfinvoice.Accents["navy"]) || strings.Contains(html, pdfinvoice.AppColors.Accent) {
		t.Fatal("the accent color is not used")
	}
	if html := preview(model.DocumentDesign{Layout: model.DesignPlain, Accent: "navy"}); strings.Contains(html, pdfinvoice.Accents["navy"]) {
		t.Fatal("the plain design uses an accent color")
	}

	design := model.DocumentDesign{Layout: model.DesignModern, Accent: "blue", HideSender: true, LogoPosition: model.LogoLeft, LogoScale: 80, Font: model.FontSerif}
	preview(design)
	issued, err := s.IssueInvoice(testDraft())
	if err != nil {
		t.Fatal(err)
	}
	if issued.Draft.IssuerSnapshot == nil || issued.Draft.IssuerSnapshot.Design != design {
		t.Fatal("issued invoice did not keep its design")
	}
	preview(model.DocumentDesign{})
	if html, err := s.InvoiceDocumentHTML(issued.Draft); err != nil || !strings.Contains(html, `class="design-modern"`) {
		t.Fatalf("issued preview lost its design: %v", err)
	}
}

func TestDocumentFont(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	settings := model.AppSettings{ExportDirectory: t.TempDir()}
	c := testCompany()
	render := func(font string) (string, []byte) {
		t.Helper()
		c.Design = model.DocumentDesign{Font: font}
		if _, err := s.SaveSettings(settings, &c); err != nil {
			t.Fatal(err)
		}
		d := testDraft()
		// A character Crimson Pro lacks takes the standard typeface.
		d.Lines[0].Description = "Kurs A → Kurs B"
		html, err := s.InvoiceDocumentHTML(d)
		if err != nil {
			t.Fatal(font, err)
		}
		xml, d, company, err := s.previewInvoiceXML(d)
		if err != nil {
			t.Fatal(err)
		}
		pdf, err := pdfinvoice.RenderWithSnapshot(xml, &company, &d.Customer)
		if err != nil {
			t.Fatal(font, err)
		}
		// E_RECHNUNG_STUDIO_LOGO_TEST_OUTPUT keeps the files to look at.
		if dir := os.Getenv("E_RECHNUNG_STUDIO_LOGO_TEST_OUTPUT"); dir != "" {
			if err = os.WriteFile(filepath.Join(dir, "font-"+font+".pdf"), pdf, 0600); err != nil {
				t.Fatal(err)
			}
		}
		return html, pdf
	}

	html, pdf := render(model.FontStandard)
	if strings.Contains(html, "crimsonpro") || bytes.Contains(pdf, []byte("CrimsonPro")) {
		t.Fatal("the standard typeface uses serifs")
	}
	html, pdf = render(model.FontSerif)
	if !strings.Contains(html, "font-family: crimsonpro, sans;") || strings.Contains(html, "font-family: sans;") {
		t.Fatal("the preview is not set with serifs")
	}
	if !bytes.Contains(pdf, []byte("CrimsonPro-Regular")) || !bytes.Contains(pdf, []byte("CrimsonPro-Bold")) {
		t.Fatal("the PDF does not embed Crimson Pro")
	}
	if !bytes.Contains(pdf, []byte("TeXGyreHeros")) {
		t.Fatal("the arrow did not fall back to the standard typeface")
	}
	fonts := pdfinvoice.PreviewFonts()
	for _, want := range []string{"font-family:'sans';font-weight:400", "font-family:'sans';font-weight:700", "font-family:'crimsonpro';font-weight:400", "font-family:'crimsonpro';font-weight:700"} {
		if !strings.Contains(fonts, want) {
			t.Fatalf("the preview lacks %s", want)
		}
	}

	// Open Sans, choosable in 1.6.0, becomes the standard typeface.
	c.Design = model.DocumentDesign{Font: "opensans"}
	if _, err := s.SaveSettings(settings, &c); err != nil {
		t.Fatal(err)
	}
	if stored, err := s.store.Company(); err != nil || stored.Design.Font != model.FontStandard {
		t.Fatalf("Open Sans was kept: %+v, %v", stored.Design, err)
	}

	c.Design = model.DocumentDesign{Font: "Comic Sans"}
	if _, err := s.SaveSettings(settings, &c); err != nil {
		t.Fatal(err)
	}
	if stored, err := s.store.Company(); err != nil || stored.Design.Font != model.FontStandard {
		t.Fatalf("an unknown typeface was kept: %+v, %v", stored.Design, err)
	}
}

func TestDesignExample(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	design := model.DocumentDesign{Layout: model.DesignModern, Accent: "copper"}
	// During the setup nothing is entered yet, and nothing gets saved.
	html, err := s.DesignExample(model.Company{Design: design}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"papierleicht Plus", "MUSTER-0001", "Beispielrechnung", `class="design-modern"`, pdfinvoice.Accents["copper"], "<img "} {
		if !strings.Contains(html, want) {
			t.Fatalf("the example lacks %q", want)
		}
	}
	for _, kind := range []model.Company{{}, {SmallBusiness: true}, {PaymentMeansCode: "10"}, {Name: "Atelier Lindner", Address: model.Address{Country: "d"}}} {
		html, err = s.DesignExample(kind, true)
		if err != nil {
			t.Fatalf("%+v: %v", kind, err)
		}
		if strings.Contains(html, "papierleicht") || !strings.Contains(html, "MUSTER-0001") {
			t.Fatal("the own example shows papierleicht")
		}
	}
	if stored, err := s.store.Company(); err != nil || stored.Name != "" {
		t.Fatalf("the example was saved: %v", err)
	}
	if _, err = s.DesignExample(model.Company{Logo: "kaputt"}, true); err == nil {
		t.Fatal("a broken logo went unnoticed")
	}
}
