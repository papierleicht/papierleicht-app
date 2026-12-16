package validation

import (
	"strings"
	"testing"

	"papierleicht.de/core/einvoice"
	"papierleicht.de/core/model"
)

func TestInputIssuesCollectMissingFields(t *testing.T) {
	d := model.NewDraft()
	d.Lines = append(d.Lines, model.InvoiceLine{Name: "Beratung", Quantity: "-2", UnitPrice: "abc", TaxRate: "19"})
	issues := InputIssues(d, model.Company{})
	fields := map[string]string{}
	for _, issue := range issues {
		fields[issue.Field] = issue.Message
	}
	for _, field := range []string{"company.name", "company.address.country", "customer.name", "customer.address.country", "lines.0.name", "lines.0.unitPrice", "lines.1.quantity", "lines.1.unitPrice"} {
		if fields[field] == "" {
			t.Errorf("missing guidance for %s", field)
		}
	}
	if !strings.Contains(fields["lines.1.quantity"], "Position 2") {
		t.Fatal("position number missing")
	}
}

func TestInputIssuesAcceptCommaAndZeroPrice(t *testing.T) {
	d := model.NewDraft()
	d.Customer.Name, d.Customer.Address.Country = "Kunde", "DE"
	d.Lines = []model.InvoiceLine{{Name: "Leistung", Quantity: "1,5", UnitPrice: "0", TaxRate: "19"}}
	c := model.Company{Name: "Firma", Address: model.Address{Country: "DE"}}
	if issues := InputIssues(d, c); len(issues) > 0 {
		t.Fatalf("valid input rejected: %+v", issues)
	}
	d.TaxTreatment = "small-business"
	d.Lines[0].TaxRate = ""
	if issues := InputIssues(d, c); len(issues) > 0 {
		t.Fatalf("effective zero rate rejected: %+v", issues)
	}
}

func TestGermanPreservesDiagnosticsAndSeverity(t *testing.T) {
	for _, tc := range []struct{ id, stage, original, location, field, contains string }{
		{"BR-07", "rules", "Buyer name is required", "/BuyerTradeParty", "customer.name", "Rechnungsempfängers"},
		{"XSD", "xsd", "/SellerTradeParty/PostalTradeAddress: expected CountryID", "", "company.address.country", "Land deines Unternehmens"},
		{"BR-25", "rules", "Item name is required", "/*:IncludedSupplyChainTradeLineItem[2]", "lines.1.name", "Position 2"},
		{"BR-25", "rules", "Item name is required", "/*:IncludedSupplyChainTradeLineItem[namespace-uri()='urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100'][3]", "lines.2.name", "Position 3"},
		{"PEPPOL-EN16931-R008", "rules", "Document MUST not contain empty elements.", "/*:CrossIndustryInvoice[1]/*:SupplyChainTradeTransaction[1]/*:ApplicableHeaderTradeAgreement[1]/*:SellerTradeParty[1]/*:URIUniversalCommunication[1]/*:URIID[1]", "company.endpoint", "Absenderadresse ist leer"},
		{"PEPPOL-EN16931-R008", "rules", "Document MUST not contain empty elements.", "/*:CrossIndustryInvoice[1]/*:SupplyChainTradeTransaction[1]/*:ApplicableHeaderTradeAgreement[1]/*:BuyerTradeParty[1]/*:URIUniversalCommunication[1]/*:URIID[1]", "customer.endpoint", "Empfängers ist leer"},
		{"PEPPOL-EN16931-R008", "rules", "Document MUST not contain empty elements.", "/*:CrossIndustryInvoice[1]/*:ExchangedDocument[1]/*:IncludedNote[1]", "notes", "leere Felder"},
		{"BR-UNKNOWN", "rules", "A future assertion", "/*:CrossIndustryInvoice[1]/*:SupplyChainTradeTransaction[1]/*:ApplicableHeaderTradeAgreement[1]/*:SellerTradeParty[1]/*:PostalTradeAddress[1]/*:PostcodeCode[1]", "company.address.postcode", "erfüllt die Regel BR-UNKNOWN nicht"},
		{"BR-UNKNOWN", "rules", "A future assertion", "/*:Invoice[1]/*:InvoiceLine[4]/*:Item[1]", "lines.3", "erfüllt die Regel BR-UNKNOWN nicht"},
		{"BR-UNKNOWN", "rules", "A future assertion", "/*:CrossIndustryInvoice[1]/*:SupplyChainTradeTransaction[1]/*:ApplicableHeaderTradeSettlement[1]/*:SpecifiedTradePaymentTerms[1]", "paymentTerms", "erfüllt die Regel BR-UNKNOWN nicht"},
		{"BR-UNKNOWN", "rules", "A future assertion", "/*:Invoice[1]/*:AccountingCustomerParty[1]/*:Party[1]/*:EndpointID[1]", "customer.endpoint", "erfüllt die Regel BR-UNKNOWN nicht"},
		{"BR-UNKNOWN", "rules", "A future assertion", "/future", "", "erfüllt die Regel BR-UNKNOWN nicht"},
		{"DOCTYPE", "syntax", "DOCTYPE is forbidden", "", "", "nicht erlaubte"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			r := German(model.ValidationResult{State: "invalid", Issues: []model.ValidationIssue{{RuleID: tc.id, Stage: tc.stage, Severity: "fatal", Message: tc.original, Location: tc.location}}})
			i := r.Issues[0]
			if r.State != "invalid" || i.Severity != "fatal" || i.RuleID != tc.id || i.Details != tc.original || i.Location != tc.location || i.Field != tc.field || !strings.Contains(i.Message, tc.contains) {
				t.Fatalf("translation lost meaning or metadata: %+v", r)
			}
			if twice := German(r); twice.Issues[0].Details != tc.original {
				t.Fatal("original overwritten on second translation")
			}
		})
	}
}

func TestGermanUBLPositionAndVATLocations(t *testing.T) {
	for _, tc := range []struct{ rule, location, field string }{
		{"BR-25", "/*:Invoice[1]/*:InvoiceLine[2]/*:Item[1]", "lines.1.name"},
		{"BR-25", "/*:CreditNote[1]/*:CreditNoteLine[3]/*:Item[1]", "lines.2.name"},
		{"BR-CO-09", "/*:Invoice[1]/*:AccountingCustomerParty[1]/*:Party[1]/*:PartyTaxScheme[1]", "customer.vatId"},
		{"BR-CO-09", "/*:CrossIndustryInvoice[1]/*:BuyerTradeParty[1]/*:SpecifiedTaxRegistration[1]", "customer.vatId"},
	} {
		t.Run(tc.location, func(t *testing.T) {
			result := German(model.ValidationResult{Issues: []model.ValidationIssue{{RuleID: tc.rule, Stage: "rules", Message: "original", Location: tc.location}}})
			if result.Issues[0].Field != tc.field {
				t.Fatalf("got %s, want %s", result.Issues[0].Field, tc.field)
			}
		})
	}
}

// A rule without German words of its own was checked and is not met. The text
// says so and quotes the rule; it must not sound as if the check broke off.
func TestGermanWordsRulesWithoutOwnText(t *testing.T) {
	for _, tc := range []struct{ rule, severity, original, want string }{
		{"BR-UNKNOWN", "fatal", "[BR-UNKNOWN]-A future assertion", "Die E-Rechnung erfüllt die Regel BR-UNKNOWN nicht. Wortlaut der Regel: „A future assertion“"},
		{"BR-DE-UNKNOWN", "error", "[BR-DE-UNKNOWN] Das Element muss angegeben werden.", "Die E-Rechnung erfüllt die Regel BR-DE-UNKNOWN nicht. Wortlaut der Regel: „Das Element muss angegeben werden.“"},
		{"CII-SR-005", "warning", "[CII-SR-005] - SpecifiedDocumentVersion should not be present", "Die Regel CII-SR-005 gibt einen Hinweis. Wortlaut der Regel: „SpecifiedDocumentVersion should not be present“"},
		{"CII-SR-005", "fatal", "[CII-SR-005] - SpecifiedDocumentVersion should not be present", "Die E-Rechnung erfüllt die Regel CII-SR-005 nicht. Wortlaut der Regel: „SpecifiedDocumentVersion should not be present“"},
		{"FX-SCH-A-000027", "error", "\n\tElement 'ram:SellerTradeParty' must occur exactly 1 times.", "Die E-Rechnung erfüllt die Regel FX-SCH-A-000027 nicht. Wortlaut der Regel: „Element 'ram:SellerTradeParty' must occur exactly 1 times.“"},
		{"FX-SCH-A-000150", "error", "Attribute '@format' is marked as not used in the given context.", "Die E-Rechnung enthält ein Element, das ihr Profil an dieser Stelle nicht vorsieht. Wortlaut der Regel: „Attribute '@format' is marked as not used in the given context.“"},
		{"UBL-CR-001", "information", "[UBL-CR-001]-A UBL invoice should not include extensions", "Die Regel UBL-CR-001 gibt einen Hinweis. Wortlaut der Regel: „A UBL invoice should not include extensions“"},
		{"", "error", "Some assertion", "Die E-Rechnung erfüllt eine Prüfregel ohne eigene Kennung nicht. Wortlaut der Regel: „Some assertion“"},
		{"FX-SCH-A-000999", "error", "", "Die E-Rechnung erfüllt die Regel FX-SCH-A-000999 nicht."},
	} {
		t.Run(tc.rule+"/"+tc.severity, func(t *testing.T) {
			if _, ok := germanRules[tc.rule]; ok {
				t.Fatalf("%s has German words of its own; pick a rule without", tc.rule)
			}
			in := model.ValidationResult{State: "invalid", Issues: []model.ValidationIssue{{Stage: "rules", RuleID: tc.rule, Severity: tc.severity, Message: tc.original}}}
			german := German(in)
			got := german.Issues[0]
			if got.Message != tc.want {
				t.Fatalf("got  %q\nwant %q", got.Message, tc.want)
			}
			if got.Details != strings.TrimSpace(tc.original) || got.Severity != tc.severity {
				t.Fatalf("original or severity lost: %+v", got)
			}
			// The recipient reads the same words: they speak of the document, not to its issuer.
			if received := GermanReceived(german, nil).Issues[0].Message; received != tc.want {
				t.Fatalf("received: got %q", received)
			}
		})
	}
}

// When the check itself fails, the result is unknown and the text says that.
func TestGermanEngineFailureStaysUnchecked(t *testing.T) {
	for rule := range engineFailures {
		if rule == "TIMEOUT" {
			continue
		}
		got := German(model.ValidationResult{Issues: []model.ValidationIssue{{Stage: "rules", RuleID: rule, Severity: "error", Message: "engine failure"}}}).Issues[0]
		if !strings.HasPrefix(got.Message, "Die Prüfung konnte nicht vollständig abgeschlossen werden.") {
			t.Errorf("%s: got %q", rule, got.Message)
		}
	}
}

// A ZUGFeRD / Factur-X document breaks BR-CO-15 once in the FeRD rules and
// once in the CEN rules; the user reads it once, at the higher severity.
// Findings of different lines stay apart.
func TestGermanShowsARepeatedFindingOnce(t *testing.T) {
	r := German(model.ValidationResult{State: "invalid", Issues: []model.ValidationIssue{
		{RuleID: "BR-CO-15", Stage: "rules", Severity: "error", Message: "[BR-CO-15]-Invoice total amount with VAT", Location: "/*:CrossIndustryInvoice[1]/*:SupplyChainTradeTransaction[1]/*:ApplicableHeaderTradeSettlement[1]/*:SpecifiedTradeSettlementHeaderMonetarySummation[1]"},
		{RuleID: "BR-25", Stage: "rules", Severity: "fatal", Message: "Item name is required", Location: "/*:IncludedSupplyChainTradeLineItem[1]"},
		{RuleID: "BR-CO-15", Stage: "rules", Severity: "fatal", Message: "[BR-CO-15]-Invoice total amount with VAT", Location: "/Q{urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100}CrossIndustryInvoice[1]"},
		{RuleID: "BR-25", Stage: "rules", Severity: "fatal", Message: "Item name is required", Location: "/*:IncludedSupplyChainTradeLineItem[2]"},
		{RuleID: "BR-CO-16", Stage: "rules", Severity: "fatal", Message: "[BR-CO-16]-Amount due for payment", Location: "/Q{urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100}CrossIndustryInvoice[1]"},
		{RuleID: "BR-CO-16", Stage: "rules", Severity: "error", Message: "[BR-CO-16]-Amount due for payment", Location: "/*:CrossIndustryInvoice[1]/*:SupplyChainTradeTransaction[1]/*:ApplicableHeaderTradeSettlement[1]/*:SpecifiedTradeSettlementHeaderMonetarySummation[1]"},
	}})
	var got []string
	for _, i := range r.Issues {
		got = append(got, i.RuleID+" "+i.Severity+" "+i.Field)
	}
	if want := "BR-CO-15 fatal lines|BR-25 fatal lines.0.name|BR-25 fatal lines.1.name|BR-CO-16 fatal lines"; strings.Join(got, "|") != want {
		t.Fatalf("got %s, want %s", strings.Join(got, "|"), want)
	}
	received := GermanReceived(model.ValidationResult{State: "invalid", Issues: []model.ValidationIssue{r.Issues[0], r.Issues[0]}}, nil)
	if len(received.Issues) != 1 {
		t.Fatalf("received: got %+v", received.Issues)
	}
}

// The user reads findings in words: no field numbers of the standard, no tax
// category letters and no file syntax. The rule ID stays in the details.
func TestFindingsNameNoTechnicalCodes(t *testing.T) {
	codes := []string{"BT-", "EN 16931", "Kategorie O", "XML-Syntax"}
	texts := map[string]string{}
	for rule, g := range germanRules {
		texts["issuer "+rule] = g.message
	}
	for rule, words := range receivedWording {
		texts["received "+rule] = words
	}
	unsupported := German(model.ValidationResult{State: "unsupported", Issues: []model.ValidationIssue{{Stage: "profile", RuleID: "UNSUPPORTED", Severity: "error"}}})
	texts["unsupported"] = unsupported.Issues[0].Message
	for name, text := range texts {
		for _, code := range codes {
			if strings.Contains(text, code) {
				t.Errorf("%s names %q: %s", name, code, text)
			}
		}
	}
}

// One rule, one name: findings about reverse charge say "Reverse Charge", never
// the legal term the invoice itself has to carry.
func TestReverseChargeFindingsUseOneName(t *testing.T) {
	old := []string{"Steuerschuldnerschaft", "Steuerschuld beim", "Steuerschuld des"}
	texts := []string{germanRules["BR-AE-02"].message, receivedWording["BR-AE-02"]}
	bare := &einvoice.Invoice{}
	withSellerVAT := &einvoice.Invoice{Seller: einvoice.Party{VATaxRegistration: "DE123456789"}}
	withBuyerVAT := &einvoice.Invoice{Buyer: einvoice.Party{VATaxRegistration: "ATU12345678"}}
	for _, inv := range []*einvoice.Invoice{bare, withSellerVAT, withBuyerVAT} {
		texts = append(texts, intraCommunityWording("BR-AE-02", inv))
		explained := explainIntraCommunityIdentifiers(model.ValidationResult{Issues: []model.ValidationIssue{{Stage: "rules", RuleID: "BR-AE-02", Severity: "error"}}}, inv)
		texts = append(texts, explained.Issues[0].Message)
	}
	for i, text := range texts {
		if text == "" {
			continue
		}
		if i < 2 && !strings.Contains(text, "Reverse Charge") {
			t.Errorf("no name: %s", text)
		}
		for _, word := range old {
			if strings.Contains(text, word) {
				t.Errorf("old name %q: %s", word, text)
			}
		}
	}
}
