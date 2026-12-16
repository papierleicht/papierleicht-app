package pdfinvoice

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"os"
	"strings"

	"github.com/boxesandglue/htmlbag/fonts/texgyreherosbold"
	"github.com/boxesandglue/htmlbag/fonts/texgyreherosregular"
	"papierleicht.de/core/model"
)

// HTML uses the exact escaped template, XML amounts, snapshot enrichment and
// layout styles used by the PDF exporter. A typesetting-only pass supplies the
// authoritative page assignment without finalizing or parsing a PDF file.
func HTML(xml []byte, issuer *model.Company, buyer *model.Customer, paymentQR PaymentQROptions) (string, error) {
	return documentHTML(xml, issuer, buyer, paymentQR, nil)
}

func documentHTML(xml []byte, issuer *model.Company, buyer *model.Customer, paymentQR PaymentQROptions, quote *QuoteDetails) (string, error) {
	inv, err := presentationInvoice(xml, issuer, buyer)
	if err != nil {
		return "", err
	}
	var plan pagePlan
	if _, err = renderWithPlan(xml, issuer, buyer, &plan, paymentQR, quote); err != nil {
		return "", err
	}
	var qrSource template.HTMLAttr
	if paymentQR.Enabled {
		path, err := paymentQRImage(inv, paymentQR.Example)
		if err != nil {
			return "", err
		}
		if path != "" {
			defer os.Remove(path)
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			qrSource = template.HTMLAttr(`src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data) + `"`)
		}
	}
	logo, err := issuerLogo(issuer)
	if err != nil {
		return "", err
	}
	var logoSource template.HTMLAttr
	if logo != nil {
		logoSource = template.HTMLAttr(`src="data:image/png;base64,` + logo.Encode() + `"`)
	}
	var out bytes.Buffer
	margin := isMarginSchemeInvoice(inv)
	head := headOf(issuer, logoSource, logo)
	err = invoiceTemplate.Execute(&out, invoiceTemplateData{
		Invoice: inv, Rows: layoutRows(inv.InvoiceLines, margin), BottomGroups: bottomGroups(inv, margin),
		MarginScheme: margin, PaymentQR: qrSource, HidePaymentQRDetails: paymentQR.HideDetails,
		Opening: openingOf(inv, head, quote), FooterCountry: footerCountry(head, inv.Seller.PostalAddress.CountryID),
	})
	if err != nil {
		return "", err
	}
	// Only renderer-owned CSS is inserted as markup. All invoice fields continue
	// through html/template's escaping. No user HTML is accepted.
	style := "<head><meta charset=\"utf-8\"><style>" + styled(invoiceCSS, issuer) + "</style></head>"
	return flowDocument(strings.Replace(out.String(), "<body", style+"<body", 1), &plan, false)
}

// Loaded once by the frontend; identical font bytes to the PDF's.
func PreviewFonts() string {
	type face struct {
		family, format string
		weight         int
		data           []byte
	}
	faces := []face{{"sans", "otf", 400, texgyreherosregular.TTF}, {"sans", "otf", 700, texgyreherosbold.TTF}}
	for _, font := range documentFonts {
		faces = append(faces, face{font.family, "ttf", 400, font.regular}, face{font.family, "ttf", 700, font.bold})
	}
	var css strings.Builder
	for _, f := range faces {
		fmt.Fprintf(&css, "@font-face{font-family:'%s';font-weight:%d;src:url(data:font/%s;base64,%s)}\n", f.family, f.weight, f.format, base64.StdEncoding.EncodeToString(f.data))
	}
	return css.String()
}
