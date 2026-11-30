// Package vatid checks the shape of a USt-IdNr. (VAT identification number)
// the way the member states build it, and names the places a German business
// treats differently from their country code. A format check shows a typing
// error; it does not tell whether the number has been assigned, which only the
// Bundeszentralamt für Steuern can confirm.
package vatid

import (
	"regexp"
	"strings"
	"unicode"
)

// formats are the national shapes of the numbers, including the prefix. They
// follow the table of the European Commission for VIES. Greece uses EL, not
// its ISO code GR, and Northern Ireland XI for goods under the Windsor
// Framework.
var formats = map[string]*regexp.Regexp{
	"AT": regexp.MustCompile(`^ATU[0-9]{8}$`),
	"BE": regexp.MustCompile(`^BE[01][0-9]{9}$`),
	"BG": regexp.MustCompile(`^BG[0-9]{9,10}$`),
	"CY": regexp.MustCompile(`^CY[0-9]{8}[A-Z]$`),
	"CZ": regexp.MustCompile(`^CZ[0-9]{8,10}$`),
	"DE": regexp.MustCompile(`^DE[0-9]{9}$`),
	"DK": regexp.MustCompile(`^DK[0-9]{8}$`),
	"EE": regexp.MustCompile(`^EE[0-9]{9}$`),
	"EL": regexp.MustCompile(`^EL[0-9]{9}$`),
	"ES": regexp.MustCompile(`^ES([A-Z][0-9]{7}[A-Z0-9]|[0-9]{8}[A-Z])$`),
	"FI": regexp.MustCompile(`^FI[0-9]{8}$`),
	"FR": regexp.MustCompile(`^FR[A-Z0-9]{2}[0-9]{9}$`),
	"HR": regexp.MustCompile(`^HR[0-9]{11}$`),
	"HU": regexp.MustCompile(`^HU[0-9]{8}$`),
	"IE": regexp.MustCompile(`^IE([0-9]{7}[A-Z]{1,2}|[0-9][A-Z+*][0-9]{5}[A-Z])$`),
	"IT": regexp.MustCompile(`^IT[0-9]{11}$`),
	"LT": regexp.MustCompile(`^LT([0-9]{9}|[0-9]{12})$`),
	"LU": regexp.MustCompile(`^LU[0-9]{8}$`),
	"LV": regexp.MustCompile(`^LV[0-9]{11}$`),
	"MT": regexp.MustCompile(`^MT[0-9]{8}$`),
	"NL": regexp.MustCompile(`^NL[0-9]{9}B[0-9]{2}$`),
	"PL": regexp.MustCompile(`^PL[0-9]{10}$`),
	"PT": regexp.MustCompile(`^PT[0-9]{9}$`),
	"RO": regexp.MustCompile(`^RO[1-9][0-9]{1,9}$`),
	"SE": regexp.MustCompile(`^SE[0-9]{10}01$`),
	"SI": regexp.MustCompile(`^SI[0-9]{8}$`),
	"SK": regexp.MustCompile(`^SK[0-9]{10}$`),
	"XI": regexp.MustCompile(`^XI([0-9]{9}|[0-9]{12}|GD[0-9]{3}|HA[0-9]{3})$`),
}

// other is the loose shape of a number from a country without a format here,
// such as Switzerland or Norway.
var other = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{2,14}$`)

// Normalize removes spaces, dots, dashes and slashes and uppercases the number.
func Normalize(id string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '.' || r == '-' || r == '/' {
			return -1
		}
		return r
	}, id))
}

// Prefix is the country part of a number, or "" when it has none.
func Prefix(id string) string {
	id = Normalize(id)
	if len(id) < 2 || !unicode.IsLetter(rune(id[0])) || !unicode.IsLetter(rune(id[1])) {
		return ""
	}
	return id[:2]
}

// Valid tells whether the number has the shape of its country. A member state,
// Northern Ireland and Germany follow their own format; any other prefix needs
// two letters and a few more characters. GR is never right for Greece.
func Valid(id string) bool {
	id = Normalize(id)
	if re, ok := formats[Prefix(id)]; ok {
		return re.MatchString(id)
	}
	return Prefix(id) != "GR" && other.MatchString(id)
}

// PrefixOf returns the prefix a number of a country starts with: ISO GR is EL
// in VAT numbers, and everything else is the country code itself.
func PrefixOf(country string) string {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "GR" {
		return "EL"
	}
	return country
}

// Matches tells whether the prefix of the number fits the country of the
// address. Northern Ireland has the country code GB but numbers with XI, and a
// number from there is not wrong for a GB address. An empty side matches.
func Matches(id, country string) bool {
	prefix := Prefix(id)
	country = strings.ToUpper(strings.TrimSpace(country))
	if prefix == "" || country == "" {
		return true
	}
	return prefix == PrefixOf(country) || (prefix == "XI" && country == "GB")
}

// Territory names a place that is neither part of Germany for the Umsatzsteuer
// nor part of the EU: the island of Helgoland and the municipality of Büsingen.
// They have German addresses and postcodes. It returns "" for any other place.
func Territory(country, postcode string) string {
	if c := strings.ToUpper(strings.TrimSpace(country)); c != "DE" && c != "" {
		return ""
	}
	switch strings.TrimSpace(postcode) {
	case "27498":
		return "Helgoland"
	case "78266":
		return "Büsingen"
	}
	return ""
}

var members = map[string]bool{"AT": true, "BE": true, "BG": true, "CY": true, "CZ": true, "DK": true, "EE": true, "ES": true, "FI": true, "FR": true,
	"GR": true, "EL": true, "HR": true, "HU": true, "IE": true, "IT": true, "LT": true, "LU": true, "LV": true, "MT": true, "NL": true, "PL": true,
	"PT": true, "RO": true, "SE": true, "SI": true, "SK": true}

// OtherMember tells whether the country is an EU member state other than
// Germany. Greece counts under GR and EL. Northern Ireland (GB) does not: it
// follows the EU rules only for goods.
func OtherMember(country string) bool { return members[strings.ToUpper(strings.TrimSpace(country))] }
