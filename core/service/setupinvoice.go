package service

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	erechnung "github.com/papierleicht/go-e-rechnung-validator"
	"papierleicht.de/core/einvoice"
	"papierleicht.de/core/invoicexml"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// SetupInvoice is what an e-invoice the business wrote before says about it.
// The setup offers it; nothing is saved.
type SetupInvoice struct {
	Number    string         `json:"number"`
	IssueDate string         `json:"issueDate"`
	Company   model.Company  `json:"company"`
	Customer  model.Customer `json:"customer"`
	// TaxStatus is "standard" or "small-business" when the invoice says so.
	TaxStatus string `json:"taxStatus"`
	// Next continues the number of the invoice, "" if it cannot be counted on.
	Next string `json:"next"`
}

// SetupInvoiceChoice says what to take over besides the company.
type SetupInvoiceChoice struct {
	Customer bool `json:"customer"`
	Number   bool `json:"number"`
}

const maxSetupInvoice = 20 << 20

// § 19 UStG, as small businesses name it on their invoices.
var smallBusinessReason = regexp.MustCompile(`(?i)§\s*19\b|kleinunternehmer`)

// PreviewSetupInvoice reads an e-invoice of the business without saving.
func (s *MigrationService) PreviewSetupInvoice(path string) (SetupInvoice, error) {
	inv, err := readSetupInvoice(path)
	if err != nil {
		return SetupInvoice{}, err
	}
	return setupInvoiceOf(inv), nil
}

// TakeSetupInvoice archives the invoice and takes over the customer and the
// number after the company is set up. It returns what the next invoice gets.
func (s *MigrationService) TakeSetupInvoice(path string, choice SetupInvoiceChoice) (SetupInvoice, error) {
	inv, err := readSetupInvoice(path)
	if err != nil {
		return SetupInvoice{}, err
	}
	result := setupInvoiceOf(inv)
	archived, err := s.ImportFiles("andere", []string{path}, store.LegacyIncome)
	if err != nil {
		return result, err
	}
	if len(archived.Failed) > 0 {
		return result, errors.New(archived.Failed[0].Reason)
	}
	if choice.Customer {
		if result.Customer, err = s.setupCustomer(result.Customer); err != nil {
			return result, err
		}
	}
	if !choice.Number {
		result.Next = ""
	}
	if result.Next == "" {
		return result, nil
	}
	series, counter, _ := continuedSeries(inv)
	err = s.invoices.StartNumberSeries(NumberSeriesStart{Series: series, IssueDate: result.IssueDate, Next: counter + 1})
	return result, err
}

// setupCustomer saves the customer unless one of that name exists.
func (s *MigrationService) setupCustomer(c model.Customer) (model.Customer, error) {
	existing, err := s.invoices.store.Customers()
	if err != nil {
		return c, err
	}
	for _, known := range existing {
		if strings.EqualFold(strings.TrimSpace(known.Name), c.Name) {
			return known, nil
		}
	}
	return s.invoices.SaveCustomer(c)
}

func readSetupInvoice(path string) (*einvoice.Invoice, error) {
	paths, err := cleanPaths([]string{path})
	if err != nil {
		return nil, err
	}
	path = paths[0]
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("Die Datei ließ sich nicht öffnen. Wähle sie noch einmal aus.")
	}
	if info.Size() > maxSetupInvoice {
		return nil, errors.New("Die Datei ist zu groß. Rechnungen bis 20 MB werden unterstützt.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("Die Datei ließ sich nicht öffnen. Wähle sie noch einmal aus.")
	}
	none := errors.New("Diese Datei enthält keine E-Rechnung. Wähle eine ZUGFeRD-PDF oder eine XRechnung.")
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		if data, err = erechnung.ExtractXML(data); err != nil {
			return nil, none
		}
	}
	inv, err := invoicexml.Parse(data)
	if err != nil || strings.TrimSpace(inv.InvoiceNumber) == "" || strings.TrimSpace(inv.Seller.Name) == "" {
		return nil, none
	}
	if inv.InvoiceTypeCode == 381 {
		return nil, errors.New("Diese Datei ist eine Gutschrift. Wähle eine Rechnung.")
	}
	return inv, nil
}

func setupInvoiceOf(inv *einvoice.Invoice) SetupInvoice {
	result := SetupInvoice{Number: strings.TrimSpace(inv.InvoiceNumber), Company: issuerOf(inv), Customer: setupCustomerOf(inv), TaxStatus: setupTaxStatus(inv)}
	if !inv.InvoiceDate.IsZero() {
		result.IssueDate = inv.InvoiceDate.Format("2006-01-02")
	}
	c := &result.Company
	if c.EndpointScheme != "EM" {
		c.Endpoint, c.EndpointScheme = "", ""
	} else if c.Email == "" {
		c.Email = c.Endpoint
	}
	c.SmallBusiness = result.TaxStatus == "small-business"
	// The invoice data name no bank where the sender wrote none.
	if strings.EqualFold(strings.TrimSpace(c.BankName), strings.TrimSpace(c.Name)) {
		c.BankName = ""
	}
	// XRechnung and ZUGFeRD may carry the tax number as a VAT registration.
	if c.VATID != "" && c.TaxNumber == "" && strings.Trim(c.VATID, "0123456789/ ") == "" {
		c.VATID, c.TaxNumber = "", c.VATID
	}
	if _, _, next := continuedSeries(inv); next != "" {
		result.Next = next
	}
	return result
}

func setupCustomerOf(inv *einvoice.Invoice) model.Customer {
	p := inv.Buyer
	c := model.Customer{Name: strings.TrimSpace(p.Name), VATID: p.VATaxRegistration, Endpoint: p.URIUniversalCommunication,
		EndpointScheme: p.URIUniversalCommunicationScheme, Address: addressOf(p.PostalAddress)}
	c.ContactName, c.Email, _ = contactOf(p)
	if c.Email == "" && c.EndpointScheme == "EM" {
		c.Email = c.Endpoint
	}
	for _, terms := range inv.SpecifiedTradePaymentTerms {
		days := int(terms.DueDate.Sub(inv.InvoiceDate).Hours() / 24)
		if !terms.DueDate.IsZero() && !inv.InvoiceDate.IsZero() && days >= 0 && days <= 365 {
			c.PaymentTermDays = &days
			break
		}
	}
	// A Leitweg-ID belongs to the customer, an order number to one invoice.
	if leitwegID.MatchString(strings.TrimSpace(inv.BuyerReference)) {
		c.BuyerReference = strings.TrimSpace(inv.BuyerReference)
	}
	return model.NormalizeCustomer(c)
}

var leitwegID = regexp.MustCompile(`(?i)^\d{2,12}(-[a-z0-9]{1,30})?-\d{2}$`)

// setupTaxStatus says only what the invoice itself states.
func setupTaxStatus(inv *einvoice.Invoice) string {
	for _, tax := range inv.TradeTaxes {
		if tax.CategoryCode == "S" && tax.Percent.IsPositive() {
			return "standard"
		}
	}
	for _, tax := range inv.TradeTaxes {
		if smallBusinessReason.MatchString(tax.ExemptionReason) {
			return "small-business"
		}
	}
	return ""
}

// continuedSeries counts on from the number of the invoice.
func continuedSeries(inv *einvoice.Invoice) (series string, counter int64, next string) {
	number := strings.TrimSpace(inv.InvoiceNumber)
	series, ok := model.SeriesFromNumber(number, inv.InvoiceDate)
	if !ok {
		return "", 0, ""
	}
	parts, err := model.ResolveSeries(series, inv.InvoiceDate)
	if err != nil {
		return "", 0, ""
	}
	if counter, ok = parts.Counter(number); !ok {
		return "", 0, ""
	}
	return series, counter, parts.Format(counter + 1)
}
