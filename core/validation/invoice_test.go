package validation

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func fieldsOf(issues []model.ValidationIssue) string {
	var fields []string
	for _, issue := range issues {
		fields = append(fields, issue.Field)
	}
	return strings.Join(fields, ",")
}

func completeInvoice() (model.InvoiceDraft, model.Company) {
	d := model.NewDraft()
	d.Customer = model.Customer{Name: "Kunde", Address: model.Address{Street: "Weg 1", Postcode: "10115", City: "Berlin", Country: "DE"}}
	c := model.Company{Name: "Firma", Address: model.Address{Street: "Straße 2", Postcode: "20095", City: "Hamburg", Country: "DE"}}
	return d, c
}

func TestInvoiceIssuesAcceptsACompleteInvoice(t *testing.T) {
	d, c := completeInvoice()
	if issues := InvoiceIssues(d, c); len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestInvoiceIssuesRequiresTheDateOfSupply(t *testing.T) {
	d, c := completeInvoice()
	d.DeliveryDate = ""
	if got := fieldsOf(InvoiceIssues(d, c)); got != "deliveryDate" {
		t.Fatalf("got %q", got)
	}
	// A period of supply does not replace the date; it comes in addition.
	d.PeriodStart, d.PeriodEnd = "2026-09-01", "2026-09-30"
	if got := fieldsOf(InvoiceIssues(d, c)); got != "deliveryDate" {
		t.Fatalf("with a period: got %q", got)
	}
	d.DeliveryDate = "2026-09-30"
	if issues := InvoiceIssues(d, c); len(issues) != 0 {
		t.Fatalf("date and period: %+v", issues)
	}
}

func TestInvoiceIssuesRequiresACompleteAddress(t *testing.T) {
	d, c := completeInvoice()
	d.Customer.Address = model.Address{Country: "de"}
	c.Address.Postcode = " "
	got := fieldsOf(InvoiceIssues(d, c))
	want := "customer.address.street,customer.address.city,customer.address.postcode,company.address.postcode"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, issue := range InvoiceIssues(d, c) {
		if issue.Stage != "input" || issue.Severity != "error" || issue.Message == "" {
			t.Fatalf("a missing address part must block with a message: %+v", issue)
		}
	}
}

func TestInvoiceIssuesNeedsNoPostcodeOutsideGermany(t *testing.T) {
	d, c := completeInvoice()
	d.Customer.Address = model.Address{Street: "Rue Exemple 2", City: "Dublin", Country: "IE"}
	if issues := InvoiceIssues(d, c); len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestAdviceIssuesPointsOutBriefSupplies(t *testing.T) {
	line := func(name, description string) model.InvoiceLine {
		return model.InvoiceLine{Name: name, Description: description}
	}
	cases := []struct {
		name  string
		lines []model.InvoiceLine
		want  string
	}{
		{"one generic word", []model.InvoiceLine{line("Beratung", "")}, "lines.0.description"},
		{"one word of any kind", []model.InvoiceLine{line("Webdesign", "")}, "lines.0.description"},
		{"generic words only", []model.InvoiceLine{line("Leistung 03/2026", ""), line("Beratung und Support", "")}, "lines.0.description,lines.1.description"},
		{"substantial name", []model.InvoiceLine{line("Beratung zur Umsatzsteuer, 2 Std.", "")}, ""},
		{"two specific words", []model.InvoiceLine{line("Webdesign Relaunch", "")}, ""},
		{"brief name with a description", []model.InvoiceLine{line("Beratung", "Umsatzsteuerliche Prüfung des Vertriebsmodells")}, ""},
		{"second line only", []model.InvoiceLine{line("Relaunch der Startseite", ""), line("Support", "")}, "lines.1.description"},
		{"blank line is the form's job", []model.InvoiceLine{line("  ", "")}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := model.NewDraft()
			d.Lines = tc.lines
			issues := AdviceIssues(d)
			if got := fieldsOf(issues); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			for _, issue := range issues {
				if issue.Severity != "information" || issue.Stage != "advice" || issue.RuleID != "APP-DESCRIPTION" {
					t.Fatalf("a hint must not look like an error: %+v", issue)
				}
			}
		})
	}
}

func TestAdviceIssuesOnlyForInvoicesAndShortensLongNames(t *testing.T) {
	d := model.NewDraft()
	d.Lines = []model.InvoiceLine{{Name: strings.Repeat("Programmierung", 10)}}
	issues := AdviceIssues(d)
	if len(issues) != 1 || strings.Count(issues[0].Message, "Programmierung") > 3 {
		t.Fatalf("long names must be cut in the message: %+v", issues)
	}
	for _, kind := range []string{"credit-note", "corrected-invoice"} {
		d.Kind = kind
		if got := AdviceIssues(d); got != nil {
			t.Fatalf("%s: %+v", kind, got)
		}
	}
}

func TestAdviceIssuesPointOutAPartnerWhoseCountryAndNumberDoNotFit(t *testing.T) {
	draft := func(treatment, country, postcode, vat string) model.InvoiceDraft {
		d := model.NewDraft()
		d.TaxTreatment = treatment
		d.Lines = []model.InvoiceLine{{Name: "Webdesign Relaunch"}}
		d.Customer = model.Customer{Name: "Kunde", VATID: vat, Address: model.Address{Country: country, Postcode: postcode}}
		return d
	}
	rules := func(d model.InvoiceDraft) string {
		var out []string
		for _, issue := range AdviceIssues(d) {
			if issue.Severity != "information" || issue.Stage != "advice" {
				t.Errorf("a hint must never block: %+v", issue)
			}
			out = append(out, issue.RuleID)
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct {
		name string
		d    model.InvoiceDraft
		want string
	}{
		{"matching number", draft("standard", "FR", "75001", "FR40303265045"), ""},
		{"greek number under GR", draft("standard", "GR", "", "EL123456789"), ""},
		{"number of another country", draft("standard", "DE", "10115", "FR40303265045"), "APP-VAT-COUNTRY"},
		{"badly built number is the format check's job", draft("standard", "FR", "", "FR123"), ""},
		{"supply to another member state", draft("intra-community", "AT", "1010", "ATU12345678"), ""},
		{"intra-community to a German address", draft("intra-community", "DE", "10115", "DE123456789"), "APP-IC-COUNTRY"},
		{"intra-community to Switzerland", draft("intra-community", "CH", "8001", "CHE123456789MWST"), "APP-IC-COUNTRY"},
		{"intra-community to Northern Ireland", draft("intra-community", "GB", "BT1 1AA", "XI123456789"), ""},
		{"intra-community to Great Britain", draft("intra-community", "GB", "SW1A 1AA", "GB123456789"), "APP-IC-COUNTRY"},
		{"reverse charge in Germany", draft("reverse-charge", "DE", "10115", "DE123456789"), ""},
		{"reverse charge in the EU", draft("reverse-charge", "FR", "", "FR40303265045"), ""},
		{"reverse charge outside the EU", draft("reverse-charge", "CH", "", ""), "APP-RC-COUNTRY"},
		{"reverse charge to Northern Ireland", draft("reverse-charge", "GB", "", "XI123456789"), "APP-RC-COUNTRY"},
		{"Helgoland", draft("standard", "DE", "27498", ""), "APP-TERRITORY"},
		{"Büsingen with a supply to a member state", draft("intra-community", "DE", "78266", ""), "APP-IC-COUNTRY,APP-TERRITORY"},
		{"Helgoland as an export", draft("export", "DE", "27498", ""), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules(tc.d); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	mixed := draft("mixed", "DE", "10115", "")
	mixed.Lines = []model.InvoiceLine{{Name: "Webdesign Relaunch", TaxTreatment: "standard"}, {Name: "Hosting Jahresbeitrag", TaxTreatment: "intra-community"}}
	if got := rules(mixed); got != "APP-IC-COUNTRY" {
		t.Fatalf("mixed treatments: %q", got)
	}
}
