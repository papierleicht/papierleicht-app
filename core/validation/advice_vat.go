package validation

import (
	"fmt"
	"strings"

	"papierleicht.de/core/model"
	"papierleicht.de/core/vatid"
)

// treatments lists the tax treatments the lines of a draft carry.
func treatments(d model.InvoiceDraft) map[string]bool {
	out := map[string]bool{}
	for _, line := range d.Lines {
		kind := d.TaxTreatment
		if kind == "mixed" {
			kind = line.TaxTreatment
		}
		if kind == "" {
			kind = "standard"
		}
		out[kind] = true
	}
	if len(d.Lines) == 0 && d.TaxTreatment != "mixed" {
		out[d.TaxTreatment] = true
	}
	return out
}

// partnerAdvice hints at a customer whose country, USt-IdNr. and tax treatment
// do not fit together. None of it blocks issuing: the user knows the case, and
// Northern Ireland, Helgoland and Büsingen have rules of their own.
func partnerAdvice(d model.InvoiceDraft) []model.ValidationIssue {
	customer := model.NormalizeCustomer(d.Customer)
	country := strings.ToUpper(strings.TrimSpace(customer.Address.Country))
	id := vatid.Normalize(customer.VATID)
	kinds := treatments(d)
	var issues []model.ValidationIssue
	hint := func(field, rule, message string) {
		issues = append(issues, model.ValidationIssue{Stage: "advice", RuleID: rule, Severity: "information", Field: field, Message: message})
	}
	if id != "" && vatid.Valid(id) && !vatid.Matches(id, country) {
		hint("customer.vatId", "APP-VAT-COUNTRY", fmt.Sprintf("Die USt-IdNr. des Empfängers beginnt mit %s, seine Anschrift liegt aber in %s. Prüfe, ob Land und Nummer zusammengehören.", vatid.Prefix(id), country))
	}
	if kinds["intra-community"] && country != "" && !vatid.OtherMember(country) && !(country == "GB" && vatid.Prefix(id) == "XI") {
		hint("customer.address.country", "APP-IC-COUNTRY", fmt.Sprintf("Du hast eine steuerfreie innergemeinschaftliche Lieferung gewählt, die Anschrift des Empfängers liegt aber in %s und nicht in einem anderen EU-Land. Nach Nordirland geht eine solche Lieferung nur mit einer USt-IdNr., die mit XI beginnt; für Deutschland, die Schweiz und Großbritannien passt sie nicht.", country))
	}
	if kinds["reverse-charge"] && country != "" && country != "DE" && !vatid.OtherMember(country) {
		hint("customer.address.country", "APP-RC-COUNTRY", fmt.Sprintf("Für einen Kunden in %s gilt Reverse Charge nach den Regeln der EU nicht. Eine Leistung an ein Unternehmen außerhalb der EU, auch in Nordirland, ist meist im Inland nicht steuerbar. Prüfe, ob der Steuerfall „Nicht steuerbar“ passt. Die Voranmeldung führt diese Rechnung sonst bei den im Inland nicht steuerbaren Umsätzen.", country))
	}
	if place := vatid.Territory(country, customer.Address.Postcode); place != "" && (kinds["standard"] || kinds["intra-community"] || kinds["reverse-charge"]) {
		hint("customer.address.postcode", "APP-TERRITORY", fmt.Sprintf("%s gehört umsatzsteuerlich nicht zum Inland und nicht zur EU. Eine Lieferung dorthin kann eine Ausfuhr sein, für Leistungen gelten andere Ortsregeln. Prüfe den Steuerfall.", place))
	}
	return issues
}
