package validation

import (
	"strings"

	"papierleicht.de/core/einvoice"
	"papierleicht.de/core/model"
)

// identifierGaps says which tax identifiers the parties of the XML lack: the
// VAT ID of the seller (or of its tax representative) and of the buyer, the
// seller's VAT ID and tax number, and the buyer's VAT ID and registration ID.
func identifierGaps(inv *einvoice.Invoice) (sellerMissing, buyerMissing, sellerTaxMissing, buyerIdentifierMissing bool) {
	sellerMissing = strings.TrimSpace(inv.Seller.VATaxRegistration) == ""
	if rep := inv.SellerTaxRepresentativeTradeParty; rep != nil && strings.TrimSpace(rep.VATaxRegistration) != "" {
		sellerMissing = false
	}
	buyerMissing = strings.TrimSpace(inv.Buyer.VATaxRegistration) == ""
	sellerTaxMissing = sellerMissing && strings.TrimSpace(inv.Seller.FCTaxRegistration) == ""
	buyerIdentifierMissing = buyerMissing
	if legal := inv.Buyer.SpecifiedLegalOrganization; legal != nil && strings.TrimSpace(legal.ID) != "" {
		buyerIdentifierMissing = false
	}
	return
}

// Use the actual XML parties, not saved customer records, to explain official
// failures. Preserve the rule, severity and original diagnostic in Details.
func explainIntraCommunityIdentifiers(result model.ValidationResult, inv *einvoice.Invoice) model.ValidationResult {
	sellerMissing, buyerMissing, sellerTaxMissing, buyerIdentifierMissing := identifierGaps(inv)
	for i := range result.Issues {
		issue := &result.Issues[i]
		switch issue.RuleID {
		case "BR-AE-02", "BR-AE-03", "BR-AE-04":
			switch {
			case sellerTaxMissing && buyerIdentifierMissing:
				issue.Message = "Für diese Rechnung mit Reverse Charge fehlen steuerliche Kennungen auf beiden Seiten. Ergänze zuerst deine Steuernummer oder USt-IdNr. in den Unternehmensdaten und danach die USt-IdNr. deines Kunden."
				issue.Field = "company.taxNumber"
			case sellerTaxMissing:
				issue.Message = "Die Kennung deines Kunden ist vorhanden. Es fehlt noch deine Steuernummer oder USt-IdNr. Ergänze eine dieser Angaben in den Unternehmensdaten."
				issue.Field = "company.taxNumber"
			case buyerIdentifierMissing:
				issue.Message = "Deine steuerliche Kennung ist vorhanden. Für diese Rechnung mit Reverse Charge fehlt noch die USt-IdNr. oder zulässige Registerkennung deines Kunden. Ergänze die USt-IdNr. in den Empfängerdaten der Rechnung."
				issue.Field = "customer.vatId"
			}
		case "BR-IC-02", "BR-IC-03", "BR-IC-04":
			switch {
			case sellerMissing && buyerMissing:
				issue.Message = "Für diese steuerfreie Lieferung in ein anderes EU-Land fehlen deine eigene USt-IdNr. und die deines Kunden. Ergänze zuerst deine USt-IdNr. in den Unternehmensdaten. Deine Steuernummer reicht dafür nicht aus."
				issue.Field = "company.vatId"
			case sellerMissing:
				issue.Message = "Die USt-IdNr. deines Kunden ist eingetragen. Es fehlt noch deine eigene USt-IdNr. Ergänze sie in den Unternehmensdaten. Deine Steuernummer reicht für diese steuerfreie EU-Lieferung nicht aus."
				issue.Field = "company.vatId"
			case buyerMissing:
				issue.Message = "Auf deiner Seite ist die erforderliche Kennung vorhanden. Für diese steuerfreie Lieferung in ein anderes EU-Land fehlt noch die USt-IdNr. deines Kunden auf dieser Rechnung. Ergänze sie in den Empfängerdaten der Rechnung."
				issue.Field = "customer.vatId"
			}
		}
	}
	return result
}
