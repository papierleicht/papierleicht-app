package service

import (
	"encoding/base64"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// The text of a PDF invoice without invoice data can fill in forms. These are
// suggestions: only values the text names beyond doubt are returned, and the
// user checks them. Scans without text are not read.

// TextSuggestion is what the text of an invoice seems to say; "" is unknown.
type TextSuggestion struct {
	Number  string `json:"number"`
	Date    string `json:"date"`
	Partner string `json:"partner"`
	Gross   string `json:"gross"`
	TaxRate string `json:"taxRate"`
	// Side is "outgoing" (an income) or "incoming" (an expense).
	Side string `json:"side"`
}

const (
	maxTextLines   = 2000
	maxPDFReadSize = 10 << 20
)

var (
	textAmount  = regexp.MustCompile(`(?:^|[^\d.,])(-?\d{1,3}(?:[. ]\d{3})*,\d{2}|-?\d+,\d{2}|-?\d{1,3}(?:,\d{3})*\.\d{2}|-?\d+\.\d{2})(?:[^\d%.,]|[.,]?$|[.,]\s)`)
	textDate    = regexp.MustCompile(`\b(\d{1,2})\.\s?(\d{1,2})\.\s?(\d{4}|\d{2})\b|\b(\d{4})-(\d{2})-(\d{2})\b|\b(\d{1,2})\.\s?(Januar|Februar|März|April|Mai|Juni|Juli|August|September|Oktober|November|Dezember)\s(\d{4})`)
	textNumber  = regexp.MustCompile(`(?i)\b(?:rechnungs?|beleg|gutschrifts?|invoice|quittungs?|re)[\s.\-]*(?:nr\b\.?|nummer|no\b\.?|number|#)\s*[:.#]?\s*(.*)$`)
	textNumber2 = regexp.MustCompile(`(?i)^(?:rechnung|gutschrift|invoice)\s+(?:nr\.?\s*)?([A-Z0-9][A-Z0-9\-/._]{2,40})\s*$`)
	numberToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9\-/._]{0,39}$`)
	hasDigit    = regexp.MustCompile(`\d`)
	dateLabel   = regexp.MustCompile(`(?i)(rechnungsdatum|belegdatum|ausstellungsdatum|invoice date|^datum|\bdatum\s*:)`)
	grossLabel  = regexp.MustCompile(`(?i)(rechnungsbetrag|gesamtbetrag|zahlbetrag|rechnungssumme|gesamtsumme|endbetrag|endsumme|bruttobetrag|gesamt\s*\(?brutto|summe\s*\(?brutto|brutto\s*gesamt|zu zahlen|amount due|total due|grand total)`)
	weakGross   = regexp.MustCompile(`(?i)^(gesamt|total|summe|brutto)\b`)
	notGross    = regexp.MustCompile(`(?i)(netto|zwischensumme|subtotal|ohne\s+(ust|mwst)|zzgl)`)
	taxLabel    = regexp.MustCompile(`(?i)\b(ust|mwst|umsatzsteuer|mehrwertsteuer|vat)\b`)
	taxPercent  = regexp.MustCompile(`\b(19|7)(?:[.,]0{1,2})?\s?%`)
	noTaxLabel  = regexp.MustCompile(`(?i)(§\s*19\s*(abs\.\s*1\s*)?ustg|kleinunternehmer)`)
	// A supplier in another member state names its tax-free delivery, often
	// in its own language or by the article of the VAT directive.
	intraCommunityLabel = regexp.MustCompile(`(?i)(innergemeinschaftliche[nr]?\s+lieferung|intra[-\s]?community\s+(supply|supplies|delivery)|\bart(\.|ikel|icle)?\s*138\b|livraison\s+intracommunautaire|cessione\s+intracomunitaria|entrega\s+intracomunitaria|intracommunautaire\s+levering)`)
	postalLine          = regexp.MustCompile(`^(?:D-)?(\d{5})\s+\p{L}`)
	legalForm           = regexp.MustCompile(`\b(GmbH|UG|AG|e\.\s?K\.|GbR|KG|OHG|SE|e\.\s?V\.|eG|Ltd\.?|Limited|Inc\.?|B\.V\.|S\.à r\.l\.|S\.a\.r\.l\.)(\W|$)`)
	textVATID           = regexp.MustCompile(`\b(DE\s?\d{9}|AT\s?U\d{8}|IE\s?\d[0-9A-Z]{6,7}|NL\s?\d{9}B\d{2}|LU\s?\d{8}|FR\s?[0-9A-Z]{2}\d{9})\b`)
	textIBAN            = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?:\s?[0-9A-Z]{4}){3,7}(?:\s?[0-9A-Z]{1,3})?\b`)
	// A space may group thousands or part two columns: "1 119,00".
	spacedAmount = regexp.MustCompile(`(?:^|[^\d.,])\d{1,3}(?: \d{3})+[.,]\d{2}(?:\D|$)`)
	negative     = regexp.MustCompile(`[-−]\s?\d[\d.,]*[.,]\d{2}(?:\D|$)`)
	nonWord      = regexp.MustCompile(`[^\p{L}\d]`)
)

var germanMonths = map[string]int{"Januar": 1, "Februar": 2, "März": 3, "April": 4, "Mai": 5, "Juni": 6, "Juli": 7, "August": 8, "September": 9, "Oktober": 10, "November": 11, "Dezember": 12}

func squeeze(v string) string { return strings.ToUpper(nonWord.ReplaceAllString(v, "")) }

func amountsIn(line string) []decimal.Decimal {
	out := []decimal.Decimal{}
	// Neighbouring amounts share their separator, so search from each match's end.
	for rest := line; ; {
		at := textAmount.FindStringSubmatchIndex(rest)
		if at == nil {
			return out
		}
		v := strings.ReplaceAll(rest[at[2]:at[3]], " ", "")
		if i := strings.LastIndexAny(v, ".,"); i >= 0 {
			v = strings.NewReplacer(".", "", ",", "").Replace(v[:i]) + "." + v[i+1:]
		}
		rest = rest[at[3]:]
		if strings.HasPrefix(strings.TrimSpace(rest), "%") {
			continue
		}
		if d, err := decimal.NewFromString(v); err == nil {
			out = append(out, d)
		}
	}
}

func dateIn(line string) string {
	m := textDate.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	year, month, day := 0, 0, 0
	number := func(v string) int { n, _ := strconv.Atoi(v); return n }
	switch {
	case m[1] != "":
		day, month, year = number(m[1]), number(m[2]), number(m[3])
		if year < 100 {
			year += 2000
		}
	case m[4] != "":
		year, month, day = number(m[4]), number(m[5]), number(m[6])
	default:
		day, month, year = number(m[7]), germanMonths[m[8]], number(m[9])
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if year < 2000 || year > 2100 || int(t.Month()) != month || t.Day() != day {
		return ""
	}
	return t.Format(time.DateOnly)
}

func suggestFromText(lines []string, own model.Company) TextSuggestion {
	out := TextSuggestion{}
	if len(lines) > maxTextLines {
		lines = lines[:maxTextLines]
	}
	clean := make([]string, 0, len(lines))
	for _, l := range lines {
		if l = strings.Join(strings.Fields(strings.ToValidUTF8(l, "")), " "); l != "" && len(l) <= 500 {
			clean = append(clean, l)
		}
	}
	out.Number, out.Date = textInvoiceNumber(clean), textInvoiceDate(clean)
	gross := textGross(clean)
	if gross.IsPositive() {
		out.Gross = gross.StringFixed(2)
	}
	out.TaxRate = textTaxRate(clean, gross)
	out.Side = textSide(clean, own)
	// The receipt of a goods delivery from another member state: the tax is
	// owed by the buyer. On an own invoice the words describe the sale.
	if out.Side != "outgoing" && textIntraCommunity(clean) {
		out.TaxRate = store.RateIntraCommunity
	}
	out.Partner = textPartner(clean, own, out.Side)
	return out
}

func textInvoiceNumber(lines []string) string {
	token := func(v string) string {
		fields := strings.Fields(strings.TrimLeft(v, ":.# "))
		if len(fields) == 0 {
			return ""
		}
		n := strings.TrimRight(fields[0], ".,;:")
		if !numberToken.MatchString(n) || !hasDigit.MatchString(n) || dateIn(n) != "" {
			return ""
		}
		return n
	}
	for i, l := range lines {
		m := textNumber.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if n := token(m[1]); n != "" {
			return n
		}
		// The value stands below its label.
		if m[1] == "" && i+1 < len(lines) {
			if n := token(lines[i+1]); n != "" {
				return n
			}
		}
	}
	for _, l := range lines {
		if m := textNumber2.FindStringSubmatch(l); m != nil {
			if n := token(m[1]); n != "" {
				return n
			}
		}
	}
	return ""
}

func textInvoiceDate(lines []string) string {
	first, different := "", false
	for i, l := range lines {
		d := dateIn(l)
		if at := dateLabel.FindStringIndex(l); at != nil {
			if v := dateIn(l[at[0]:]); v != "" {
				return v
			}
			if i+1 < len(lines) && d == "" {
				if v := dateIn(lines[i+1]); v != "" {
					return v
				}
			}
		}
		for _, part := range textDate.FindAllString(l, -1) {
			if d := dateIn(part); d != "" {
				different = different || (first != "" && first != d)
				first = firstNonEmpty(first, d)
			}
		}
	}
	if different {
		return "" // several unlabelled dates: which one is it?
	}
	return first
}

func textGross(lines []string) decimal.Decimal {
	for _, label := range []*regexp.Regexp{grossLabel, weakGross} {
		found := decimal.Zero
		for _, l := range lines {
			if !label.MatchString(l) || notGross.MatchString(l) {
				continue
			}
			if spacedAmount.MatchString(l) || negative.MatchString(l) {
				return decimal.Zero // another line would only be a guess
			}
			if a := amountsIn(l); len(a) > 0 && a[len(a)-1].GreaterThan(found) {
				found = a[len(a)-1]
			}
		}
		if found.IsPositive() {
			return found
		}
	}
	return decimal.Zero
}

func textTaxRate(lines []string, gross decimal.Decimal) string {
	if !gross.IsPositive() {
		return ""
	}
	rates := map[string]bool{}
	for _, l := range lines {
		if noTaxLabel.MatchString(l) {
			return "none"
		}
		if !taxLabel.MatchString(l) {
			continue
		}
		m := taxPercent.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		for _, a := range amountsIn(l) {
			if a.IsPositive() {
				rates[m[1]] = true
			}
		}
	}
	if len(rates) != 1 {
		return ""
	}
	// One rate, and its tax fits the amount: then it is beyond doubt.
	for rate := range rates {
		_, tax, err := splitForText(gross, rate)
		if err != nil {
			return ""
		}
		for _, l := range lines {
			if !taxLabel.MatchString(l) {
				continue
			}
			for _, a := range amountsIn(l) {
				if a.Sub(tax).Abs().LessThanOrEqual(decimal.New(2, -2)) {
					return rate
				}
			}
		}
	}
	return ""
}

func textIntraCommunity(lines []string) bool {
	for _, l := range lines {
		if intraCommunityLabel.MatchString(l) {
			return true
		}
	}
	return false
}

func splitForText(gross decimal.Decimal, rate string) (decimal.Decimal, decimal.Decimal, error) {
	p, err := decimal.NewFromString(rate)
	if err != nil {
		return gross, decimal.Zero, err
	}
	net := gross.Div(decimal.NewFromInt(1).Add(p.Shift(-2))).Round(2)
	return net, gross.Sub(net), nil
}

// textSide tells who wrote the invoice: whoever's tax number or account it
// names. Two businesses' numbers, or none, leave it open.
func textSide(lines []string, own model.Company) string {
	text := squeeze(strings.Join(lines, " "))
	mine := func(v string) bool { v = squeeze(v); return len(v) >= 8 && strings.Contains(text, v) }
	ownAccount := mine(own.IBAN)
	for _, a := range own.AdditionalAccounts {
		ownAccount = ownAccount || mine(a.IBAN)
	}
	ownTax := mine(own.VATID) || mine(own.TaxNumber)
	foreignAccount, foreignTax := false, false
	for _, l := range lines {
		for _, v := range textIBAN.FindAllString(l, -1) {
			if v = squeeze(v); !ownsIBAN(own, v) {
				foreignAccount = true
			}
		}
		for _, v := range textVATID.FindAllString(l, -1) {
			if own.VATID == "" || squeeze(v) != squeeze(own.VATID) {
				foreignTax = true
			}
		}
	}
	named := own.Name != "" && strings.Contains(text, squeeze(own.Name))
	switch {
	// A seller also prints the buyer's USt-IdNr., the buyer's account only the buyer.
	case ownAccount && !foreignAccount:
		return "outgoing"
	case foreignAccount && !ownAccount && (named || ownTax || foreignTax):
		return "incoming"
	case ownAccount || foreignAccount:
		return ""
	case ownTax && !foreignTax:
		return "outgoing"
	case foreignTax && !ownTax && named:
		return "incoming"
	}
	return ""
}

func ownsIBAN(own model.Company, iban string) bool {
	if own.IBAN != "" && strings.HasPrefix(iban, squeeze(own.IBAN)) {
		return true
	}
	for _, a := range own.AdditionalAccounts {
		if a.IBAN != "" && strings.HasPrefix(iban, squeeze(a.IBAN)) {
			return true
		}
	}
	return false
}

func textPartner(lines []string, own model.Company, side string) string {
	name := func(v string) string {
		v = strings.TrimSpace(v)
		if len([]rune(v)) < 3 || len([]rune(v)) > 80 || (own.Name != "" && strings.Contains(squeeze(v), squeeze(own.Name))) {
			return ""
		}
		return v
	}
	switch side {
	case "incoming":
		for _, l := range lines[:min(len(lines), 25)] {
			// A sender line puts name and address side by side.
			l, _, _ = strings.Cut(strings.NewReplacer(" · ", "|", " • ", "|", " | ", "|", " - ", "|", " – ", "|").Replace(l), "|")
			if l, _, _ = strings.Cut(l, ", "); legalForm.MatchString(l) {
				if v := name(l); v != "" {
					return v
				}
			}
		}
	case "outgoing":
		for i, l := range lines[:min(len(lines), 30)] {
			m := postalLine.FindStringSubmatch(l)
			if m == nil || i < 2 || (own.Address.Postcode != "" && m[1] == own.Address.Postcode && own.Address.City != "" && strings.Contains(l, own.Address.City)) {
				continue
			}
			return name(lines[i-2])
		}
	}
	return ""
}

// SuggestFromText reads an invoice text, one line per entry, as suggestions.
func (s *InvoiceService) SuggestFromText(lines []string) (TextSuggestion, error) {
	company, err := s.store.Company()
	if err != nil {
		return TextSuggestion{}, err
	}
	return suggestFromText(lines, company), nil
}

// LegacyPDF is the PDF of a document in the legacy archive, base64, or "" if it
// has none the app can read.
func (s *InvoiceService) LegacyPDF(id string) (string, error) {
	docs, err := s.store.LegacyDocuments(store.LegacyFilter{})
	if err != nil {
		return "", err
	}
	for _, doc := range docs {
		if doc.ID != id {
			continue
		}
		for _, f := range doc.Files {
			if !strings.EqualFold(filepath.Ext(f.Name), ".pdf") {
				continue
			}
			file, err := s.store.LegacyFile(doc.ID, f.SHA256)
			if err != nil || len(file.Data) > maxPDFReadSize {
				return "", err
			}
			return base64.StdEncoding.EncodeToString(file.Data), nil
		}
	}
	return "", nil
}
