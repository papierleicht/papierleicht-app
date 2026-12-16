package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func TestInvoiceTextSuggestions(t *testing.T) {
	own := model.Company{Name: "Studio Beispiel", VATID: "DE123456789", IBAN: "DE02120300000000202051", Address: model.Address{Postcode: "10115", City: "Berlin"}}
	for name, c := range map[string]struct {
		text string
		want TextSuggestion
	}{
		"own invoice": {`Studio Beispiel · Weg 1 · 10115 Berlin
Kundin Muster GmbH
Hafenstraße 5
20457 Hamburg
Rechnung Nr. RE-2025-017
Rechnungsdatum: 03.11.2025  Leistungsdatum: 31.10.2025
Beratung 1 1.000,00 € 1.000,00 €
Summe netto 1.000,00 €
zzgl. 19 % USt. 190,00 €
Gesamtbetrag 1.190,00 €
IBAN DE02 1203 0000 0000 2020 51  USt-IdNr. DE123456789`,
			TextSuggestion{Number: "RE-2025-017", Date: "2025-11-03", Partner: "Kundin Muster GmbH", Gross: "1190.00", TaxRate: "19", Side: "outgoing"}},
		"purchase": {`Bürobedarf Nord GmbH, Kai 3, 20457 Hamburg
Studio Beispiel
Weg 1
10115 Berlin
Rechnungsnummer
4711-25
Datum: 5. Dezember 2025
Papier 47,60 €
enthaltene MwSt 19,00 % 7,60 €
Zu zahlen 47,60 €
Bank: DE89 3704 0044 0532 0130 00`,
			TextSuggestion{Number: "4711-25", Date: "2025-12-05", Partner: "Bürobedarf Nord GmbH", Gross: "47.60", TaxRate: "19", Side: "incoming"}},
		"small business": {`Rechnung 2025/12
Datum 01.12.25
Gesamt 80,00 EUR
Kein Ausweis von Umsatzsteuer nach § 19 UStG`,
			TextSuggestion{Number: "2025/12", Date: "2025-12-01", Gross: "80.00", TaxRate: "none"}},
		"two rates": {`Quittung Nr: 88
7 % MwSt 0,70 € 10,70 €
19 % MwSt 1,90 € 11,90 €
Gesamtbetrag 22,60 €
01.02.2025 und 03.02.2025`, TextSuggestion{Number: "88", Gross: "22.60"}},
		"english": {`ACME Ltd.
Invoice number: INV-9
Invoice date 2025-10-02
Total due $1,234.50`, TextSuggestion{Number: "INV-9", Date: "2025-10-02", Gross: "1234.50"}},
		"intra-community": {`Grossiste Exemple S.à r.l., 1 Rue Test, L-1234 Luxembourg
TVA LU12345678
Studio Beispiel
Weg 1
10115 Berlin
USt-IdNr. DE123456789
Invoice number: F-2026-31
Invoice date 2026-08-20
Total due 2,000.00 EUR
Exempt intra-community supply, Art. 138 Directive 2006/112/EC
IBAN LU28 0019 4006 4475 0000`,
			TextSuggestion{Number: "F-2026-31", Date: "2026-08-20", Partner: "Grossiste Exemple S.à r.l.", Gross: "2000.00", TaxRate: "intra-community", Side: "incoming"}},
		"own intra-community delivery": {`Studio Beispiel · Weg 1 · 10115 Berlin
Rechnung Nr. RE-2026-40
Rechnungsdatum: 03.08.2026
Steuerfreie innergemeinschaftliche Lieferung
Gesamtbetrag 500,00 €
IBAN DE02 1203 0000 0000 2020 51`,
			TextSuggestion{Number: "RE-2026-40", Date: "2026-08-03", Gross: "500.00", Side: "outgoing"}},
		"nothing": {"Hallo\nWelt 99.99.2025", TextSuggestion{}},
	} {
		if got := suggestFromText(strings.Split(c.text, "\n"), own); got != c.want {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, c.want)
		}
	}
}

// A space can group thousands or part two columns, and a negative total has no
// other line to fall back on: then nothing is suggested.
func TestInvoiceTextLeavesDoubtfulAmountsOut(t *testing.T) {
	for text, want := range map[string]string{
		"Gesamtbetrag 1 119,00 €":                          "",
		"Gesamt 1 119,00 €":                                "",
		"Gesamtbetrag -119,00 €\nSumme Versand 5,00 €":     "",
		"Gesamtbetrag −119,00 €\nGesamt 5,00 €":            "",
		"Gesamtbetrag 119,00 €":                            "119.00",
		"Zu zahlen bis 14.12.2026 119,00 €":                "119.00",
		"Gesamtbetrag 1.119,00 €":                          "1119.00",
		"Rechnungsbetrag RE-2026-01 vom 01.12.26 119,00 €": "119.00",
	} {
		if got := suggestFromText(strings.Split(text, "\n"), model.Company{}).Gross; got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
