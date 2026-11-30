package service

import (
	_ "embed"
	"fmt"
	"strings"

	"papierleicht.de/core/invoicelogo"
	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
)

// The logo of papierleicht, for its example invoice only.
//
//go:embed example/papierleicht.png
var exampleLogo []byte

// DesignExample renders an example invoice in the company's design with the
// typesetter of the real ones, so the design is chosen by what it yields. It
// comes from papierleicht or, with own, from the company itself. Nothing is
// saved, and its QR code starts no payment.
func (s *InvoiceService) DesignExample(company model.Company, own bool) (string, error) {
	xml, draft, issuer, err := s.designExample(company, own)
	if err != nil {
		return "", err
	}
	return pdfinvoice.HTML(xml, &issuer, &draft.Customer, pdfinvoice.PaymentQROptions{Enabled: true, Example: true})
}

func (s *InvoiceService) designExample(company model.Company, own bool) ([]byte, model.InvoiceDraft, model.Company, error) {
	issuer := exampleIssuer(company, own)
	if own {
		if _, err := invoicelogo.Decode(issuer.Logo); err != nil {
			return nil, model.InvoiceDraft{}, issuer, err
		}
	}
	draft := exampleDraft(issuer, own)
	inv, err := s.engine.Build(draft, issuer)
	if err != nil {
		return nil, draft, issuer, fmt.Errorf("Die Vorschau ist noch nicht möglich: %w", err)
	}
	xml, err := s.engine.XML(inv)
	return xml, draft, issuer, err
}

// exampleIssuer is papierleicht, or the company with placeholders for what it
// has not entered yet.
func exampleIssuer(company model.Company, own bool) model.Company {
	if !own {
		return model.Company{
			Name: "papierleicht", Email: "kontakt@papierleicht.de", SmallBusiness: true, TaxNumber: "12/345/67890",
			IBAN: exampleIBAN, BankName: "Musterbank", PaymentMeansCode: "58",
			Address: model.Address{Street: "Musterstraße 1", Postcode: "12345", City: "Musterstadt", Country: "DE"},
			Logo:    invoicelogo.Logo{PNG: exampleLogo}.Encode(), Design: company.Design,
		}
	}
	c := model.NormalizeCompany(company)
	placeholder := func(value *string, text string) {
		if strings.TrimSpace(*value) == "" {
			*value = text
		}
	}
	placeholder(&c.Name, "Dein Unternehmen")
	placeholder(&c.Address.Street, "Musterstraße 1")
	placeholder(&c.Address.Postcode, "12345")
	placeholder(&c.Address.City, "Musterstadt")
	if len(c.Address.Country) != 2 {
		c.Address.Country = "DE"
	}
	placeholder(&c.PaymentMeansCode, "58")
	if c.PaymentMeansCode == "58" || c.PaymentMeansCode == "30" {
		placeholder(&c.IBAN, exampleIBAN)
	}
	return c
}

// A published example, no account of anyone.
const exampleIBAN = "DE02120300000000202051"

func exampleDraft(issuer model.Company, own bool) model.InvoiceDraft {
	d := model.NewDraft()
	d.Number = "MUSTER-0001"
	d.PaymentMeansCode = issuer.PaymentMeansCode
	d.PaymentTerms = "Zahlbar innerhalb von 14 Tagen ohne Abzug."
	d.Notes = "Beispielrechnung zur Ansicht, bitte nicht bezahlen."
	d.Customer = model.Customer{Name: "Beispielkunde GmbH", ContactName: "Erika Beispiel", Email: "erika@beispielkunde.example",
		Address: model.Address{Street: "Beispielweg 5", Postcode: "54321", City: "Beispielstadt", Country: "DE"}}
	line := model.InvoiceLine{ID: "1", Name: "papierleicht Plus", Description: "Jahresabo\nMehr Automatik und ein Änderungsprotokoll, dessen Stand täglich bestätigt wird",
		Quantity: "1", Unit: "LS", UnitPrice: "94.00", TaxRate: "19", TaxCategory: "S"}
	d.Lines = []model.InvoiceLine{line}
	if own {
		d.Lines[0].Name, d.Lines[0].Description = "Beratung", "Vorbereitung, Termin und Zusammenfassung"
		d.Lines[0].Quantity, d.Lines[0].Unit, d.Lines[0].UnitPrice = "4", "HUR", "95.00"
		d.Lines = append(d.Lines, model.InvoiceLine{ID: "2", Name: "Anfahrt", Quantity: "1", Unit: "LS", UnitPrice: "35.00", TaxRate: "19", TaxCategory: "S"})
	}
	if issuer.SmallBusiness {
		d.TaxTreatment = "small-business"
		for i := range d.Lines {
			d.Lines[i].TaxRate, d.Lines[i].TaxCategory = "0", "E"
		}
	}
	return d
}
