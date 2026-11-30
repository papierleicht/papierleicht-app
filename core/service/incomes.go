package service

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// Money received without an invoice of this app: payments of invoices from the
// legacy archive, other business income and money back from suppliers. The app
// suggests, the user decides what a receipt is.

var incomeKindLabels = map[string]string{
	store.IncomeLegacy: "Rechnung aus anderem Programm",
	store.IncomeOther:  "Sonstige Betriebseinnahme",
	store.IncomeAsset:  "Verkauf von Anlagevermögen",
	store.IncomeRefund: "Gutschrift eines Lieferanten",
	store.IncomeReturn: "Zurückgekommene Zahlung",
}

// incomePaidNotes says how the money of an income came in.
var incomePaidNotes = map[string]string{store.PaidBank: "per Bank", store.PaidCash: "bar", store.PaidPrivate: "auf ein privates Konto", store.PaidOffset: "verrechnet"}

func incomeEntry(x store.Income) taxforms.Entry {
	return taxforms.Entry{Kind: "income", ID: x.ID, Date: x.Date, Label: incomeKindLabels[x.Kind] + " " + invoiceLabel(firstNonEmpty(x.DocumentNumber, x.Number), x.Partner), Note: x.Note}
}

func fromTaxEntry(e taxforms.Entry) FinanceEntry {
	return FinanceEntry{Kind: e.Kind, ID: e.ID, Date: e.Date, Label: e.Label, Amount: e.Amount, Note: e.Note}
}

// incomeCategory is the EN 16931 VAT category of a tax rate.
func incomeCategory(rate string) string {
	switch rate {
	case store.RateExempt:
		return "E"
	case store.RateEU, store.RateAbroad:
		return "AE"
	case "none":
		return "O"
	}
	return "S"
}

func ratePercent(rate string) decimal.Decimal {
	percent, err := decimal.NewFromString(rate)
	if err != nil {
		return decimal.Zero
	}
	return percent
}

// incomeTaxDate places the tax of an income: under Ist-Versteuerung on the day
// of the payment, else on the day of the supply.
func incomeTaxDate(x store.Income, ist bool) string {
	// Services taxed in another member state follow the supply (§ 18b Satz 2 UStG).
	if ist && !x.FromSupplier() && x.TaxRate != store.RateEU {
		return x.Date
	}
	return firstNonEmpty(x.TaxDate, x.Date)
}

// incomeTaxes lists what incomes add to the Voranmeldung. A refund reduces the
// input tax (§ 17 Abs. 1 Satz 2 UStG); a payment that came back changes none.
func incomeTaxes(in financeInput) ([]taxforms.Sale, []taxforms.Purchase) {
	var sales []taxforms.Sale
	var purchases []taxforms.Purchase
	if in.SmallBusiness {
		return sales, purchases
	}
	for _, x := range in.Incomes {
		date := incomeTaxDate(x, in.Settings.TaxBasis == "ist")
		if !x.CountsVAT() || !inPeriod(date, in.From, in.To) {
			continue
		}
		e := incomeEntry(x)
		e.Date = date
		for _, part := range x.Parts() {
			if x.FromSupplier() {
				purchases = append(purchases, taxforms.Purchase{Entry: e, Category: "S", Percent: ratePercent(part.Rate), Net: part.Net.Neg(), Tax: part.Tax.Neg()})
				continue
			}
			sales = append(sales, taxforms.Sale{Entry: e, Category: incomeCategory(part.Rate), Percent: ratePercent(part.Rate), Net: part.Net, Tax: part.Tax, BuyerCountry: x.Country})
		}
	}
	return sales, purchases
}

func validIncomeCategory(id string) bool {
	return id != taxforms.AssetCategory && validExpenseCategory(id)
}

// IncomeUpload carries an attached file base64-encoded from the UI.
type IncomeUpload struct {
	Income store.Income `json:"income"`
	// File is base64; empty records the income without a file.
	File string `json:"file"`
}

func incomeFile(encoded string) ([]byte, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(store.MaxExpenseAttachment) {
		return nil, errors.New("Die Datei ist größer als 10 MB.")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("Die Datei lässt sich nicht lesen.")
	}
	return data, nil
}

// SaveIncome records an income for a bank booking or by hand. Day and amount
// of a booking are resolved locally, never trusted from the UI.
func (s *InvoiceService) SaveIncome(u IncomeUpload) (store.Income, error) {
	recordUse("einnahme_speichern")
	x := u.Income
	var err error
	if x.Attachment, err = incomeFile(u.File); err != nil {
		return x, err
	}
	saved, err := s.saveIncome(x)
	saved.Attachment = nil
	return saved, err
}

// AttachIncomeFile adds the missing file of an income.
func (s *InvoiceService) AttachIncomeFile(id, name, mime, file string) (store.Income, error) {
	data, err := incomeFile(file)
	if err != nil {
		return store.Income{}, err
	}
	return s.store.AttachIncomeFile(id, name, mime, data)
}

// ConfirmIncomeProof makes an income without a document its own proof.
func (s *InvoiceService) ConfirmIncomeProof(id, note, reason string) (store.Income, error) {
	return s.store.ConfirmIncomeProof(id, note, reason)
}

// OpenIncomeFile shows the file of an income, or the archived invoice it
// refers to, in the system viewer.
func (s *InvoiceService) OpenIncomeFile(id string) error {
	name, data, err := s.incomeEvidence(id)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("Für diese Einnahme ist keine Datei gespeichert.")
	}
	if s.host == nil {
		return errors.New("Dateien kannst du nur in der App öffnen.")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" || len(ext) > 6 {
		ext = ".pdf"
	}
	return openTemporaryCopy(s.host, "papierleicht-einnahme-*"+ext, data)
}

// incomeEvidence is the file that proves an income: the attached one, else the
// first file of the invoice in the legacy archive.
func (s *InvoiceService) incomeEvidence(id string) (string, []byte, error) {
	x, err := s.store.IncomeFile(id)
	if err != nil || len(x.Attachment) > 0 {
		return x.AttachmentName, x.Attachment, err
	}
	if x.LegacyID != "" || !x.SelfProof {
		return s.legacyEvidence(x.LegacyID)
	}
	data, err := s.incomeProofPDF(x)
	return "Eigenbeleg " + x.Number + ".pdf", data, err
}

// legacyEvidence is the first file of a document in the legacy archive.
func (s *InvoiceService) legacyEvidence(id string) (string, []byte, error) {
	if id == "" {
		return "", nil, nil
	}
	docs, err := s.store.LegacyDocuments(store.LegacyFilter{})
	if err != nil {
		return "", nil, err
	}
	for _, d := range docs {
		if d.ID == id && len(d.Files) > 0 {
			f, err := s.store.LegacyFile(d.ID, d.Files[0].SHA256)
			return f.Name, f.Data, err
		}
	}
	return "", nil, nil
}

func (s *InvoiceService) saveIncome(x store.Income) (store.Income, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	if x.BookingID != "" {
		b, err := s.incomeBooking(x.BookingID)
		if err != nil {
			return x, err
		}
		x.Date, x.BookingAmount = b.Data.BookingDate, bookingEuro(b).StringFixed(2)
	}
	company, err := s.store.Company()
	if err != nil {
		return x, err
	}
	if company.SmallBusiness && !x.FromSupplier() && x.TaxRate != store.RateExempt && x.TaxRate != "none" {
		return x, errors.New("Als Kleinunternehmer enthält die Einnahme keine Umsatzsteuer.")
	}
	if follows, err := s.incomeTaxFollowsPayment(x); err != nil {
		return x, err
	} else if follows {
		x.TaxDate = x.Date
	}
	return s.store.AddIncome(x, validIncomeCategory)
}

// incomeTaxFollowsPayment reports an income taxed on the day of the payment.
func (s *InvoiceService) incomeTaxFollowsPayment(x store.Income) (bool, error) {
	settings, err := s.store.FinanceSettings()
	return settings.TaxBasis == "ist" && !x.FromSupplier() && x.TaxRate != store.RateEU, err
}

func bookingEuro(b PaymentBooking) decimal.Decimal {
	return decimal.NewFromInt(b.Data.Amount).Shift(-2)
}

// incomeBooking is the bank booking of an income, in euro.
func (s *InvoiceService) incomeBooking(id string) (PaymentBooking, error) {
	bookings, err := s.PaymentBookings()
	if err != nil {
		return PaymentBooking{}, err
	}
	for _, b := range bookings {
		if b.ID != id {
			continue
		}
		if b.Data.Currency != "EUR" {
			return b, errors.New("Einnahmen ohne Rechnung erfasst die App nur in Euro.")
		}
		return b, nil
	}
	return PaymentBooking{}, errors.New("Bankumsatz nicht gefunden.")
}

// IncomeCashLimit checks an income with the values of the form: received in
// cash, its amount may reach a legal limit. It saves nothing and never blocks.
func (s *InvoiceService) IncomeCashLimit(x store.Income) (*CashNotice, error) {
	x.Gross, x.CancelledAt = strings.ReplaceAll(strings.TrimSpace(x.Gross), ",", "."), ""
	if _, err := time.Parse(time.DateOnly, x.Date); err != nil {
		return nil, nil
	}
	cash, ok := store.IncomeCash(x)
	if !ok {
		return nil, nil
	}
	cash.ID = firstNonEmpty(x.ID, "preview")
	return checkCash(store.CashSum{}.With(cash), 1, "zu dieser Einnahme"), nil
}

// AssignBookingToIncome links a bank booking to an income recorded by hand.
func (s *InvoiceService) AssignBookingToIncome(bookingID, incomeID string) (store.Income, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	b, err := s.incomeBooking(bookingID)
	if err != nil {
		return store.Income{}, err
	}
	incomes, err := s.store.ActiveIncomes()
	if err != nil {
		return store.Income{}, err
	}
	for _, x := range incomes {
		if x.ID != incomeID {
			continue
		}
		follows, err := s.incomeTaxFollowsPayment(x)
		if err != nil {
			return x, err
		}
		// Without tax to declare the two days stay together.
		if !x.CountsVAT() && x.TaxDate == x.Date {
			follows = true
		}
		return s.store.LinkIncomeBooking(x.ID, b.ID, b.Data.BookingDate, bookingEuro(b).StringFixed(2), follows)
	}
	return store.Income{}, errors.New("Die Einnahme wurde nicht gefunden.")
}

// BookingsForIncome lists the bank bookings that can belong to an income
// recorded by hand: unassigned incoming euro bookings with exactly its amount
// open. It only reads; AssignBookingToIncome links one.
func (s *InvoiceService) BookingsForIncome(incomeID string) ([]PaymentBooking, error) {
	out := []PaymentBooking{}
	incomes, err := s.store.ActiveIncomes()
	if err != nil {
		return out, err
	}
	var gross decimal.Decimal
	for _, x := range incomes {
		if x.ID == incomeID && x.AwaitsBooking() {
			gross, _ = decimal.NewFromString(x.Gross)
		}
	}
	if !gross.IsPositive() {
		return out, nil
	}
	treatments, err := s.store.BookingTreatments()
	if err != nil {
		return out, err
	}
	hidden := map[string]bool{}
	for _, t := range treatments {
		hidden[t.BookingID] = t.Kind != ""
	}
	bookings, err := s.PaymentBookings()
	if err != nil {
		return out, err
	}
	o, err := s.Payments()
	if err != nil {
		return out, err
	}
	twins := bookingTwins(bookings, s.bookingAccounts())
	for _, b := range bookings {
		if hidden[b.ID] || twins[b.ID] != "" || b.Data.Currency != "EUR" {
			continue
		}
		if left, err := bookingUnallocated(b, o.Payments, incomes); err == nil && left.Equal(gross) {
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Data.BookingDate > out[j].Data.BookingDate })
	return out, nil
}

// Incomes lists all incomes without an invoice, newest first.
func (s *InvoiceService) Incomes() ([]store.Income, error) { return s.store.Incomes() }

// CancelIncome takes an income out of all figures; it stays visible with its reason.
func (s *InvoiceService) CancelIncome(id, reason string) (store.Income, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()
	return s.store.CancelIncome(id, reason)
}

// LegacyMatch is a document of the legacy archive that may prove a booking.
type LegacyMatch struct {
	Document model.LegacyDocument `json:"document"`
	// Paid is what incomes or expenses already recorded for this document.
	Paid    string   `json:"paid"`
	Reasons []string `json:"reasons"`
	// TaxRate is the rate the invoice data show, or empty when they are
	// missing or name more than one rate.
	TaxRate string `json:"taxRate"`
}

// LegacyMatches lists documents of the legacy archive that can prove an income
// (side "outgoing") or an expense ("incoming"), the likely ones first. Documents
// nobody sorted yet come last; using one sorts it.
func (s *InvoiceService) LegacyMatches(side, bookingID, query string) ([]LegacyMatch, error) {
	out := []LegacyMatch{}
	if side != store.LegacyIncome && side != store.LegacyExpense {
		return out, errors.New("Wähle aus, ob der Beleg zu einer Einnahme oder zu einer Ausgabe gehört.")
	}
	docs, err := s.store.LegacyDocuments(store.LegacyFilter{Query: query})
	if err != nil {
		return out, err
	}
	incomes, err := s.store.ActiveIncomes()
	if err != nil {
		return out, err
	}
	expenses, err := s.store.ActiveExpenses()
	if err != nil {
		return out, err
	}
	paid := map[string]decimal.Decimal{}
	count := func(id, amount string) {
		if gross, err := decimal.NewFromString(amount); err == nil && id != "" {
			paid[id] = paid[id].Add(gross)
		}
	}
	for _, x := range incomes {
		count(x.LegacyID, x.Gross)
	}
	for _, x := range expenses {
		count(x.LegacyID, x.Gross)
	}
	bookings, err := s.PaymentBookings()
	if err != nil {
		return out, err
	}
	var booking *PaymentBooking
	for i := range bookings {
		if bookings[i].ID == bookingID {
			booking = &bookings[i]
		}
	}
	for _, d := range docs {
		if d.Kind == "export" || d.Direction != side && d.Direction != "" {
			continue
		}
		// A credit note to a customer is no income.
		if side == store.LegacyIncome && d.Kind == "credit-note" {
			continue
		}
		if d.Currency != "" && d.Currency != "EUR" {
			continue
		}
		m := LegacyMatch{Document: d, Paid: money(paid[d.ID]), Reasons: []string{}, TaxRate: legacyRate(d)}
		if booking != nil {
			m.Reasons = legacyReasons(d, *booking, paid[d.ID])
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.Reasons) != len(b.Reasons) {
			return len(a.Reasons) > len(b.Reasons)
		}
		return a.Document.Direction != "" && b.Document.Direction == ""
	})
	const limit = 50
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func legacyReasons(d model.LegacyDocument, b PaymentBooking, paid decimal.Decimal) []string {
	reasons := []string{}
	gross, err := decimal.NewFromString(d.Gross)
	if err == nil && gross.IsPositive() && !paid.LessThan(gross) {
		return reasons // already paid in full
	}
	if len(strings.TrimSpace(d.Number)) >= 3 && referenceMatches(b.Data.Description+" "+b.Data.CustomerReference, d.Number) {
		reasons = append(reasons, "Rechnungsnummer")
	}
	if err == nil && gross.Sub(paid).Equal(decimal.NewFromInt(b.Data.Amount).Shift(-2).Abs()) {
		reasons = append(reasons, "Betrag")
	}
	partner, payer := normalized(d.Partner), normalized(b.Data.CounterpartyName)
	if partner != "" && payer != "" && (strings.Contains(partner, payer) || strings.Contains(payer, partner)) {
		reasons = append(reasons, "Geschäftspartner")
	}
	return reasons
}

// legacyRate reads the one tax rate an archived invoice shows.
func legacyRate(d model.LegacyDocument) string {
	net, e1 := decimal.NewFromString(d.Net)
	tax, e2 := decimal.NewFromString(d.Tax)
	if !d.EInvoice || e1 != nil || e2 != nil || !net.IsPositive() || !tax.IsPositive() {
		return ""
	}
	// A cent per position may be rounded differently; more is another rate.
	for _, rate := range []string{"19", "7"} {
		want := net.Mul(ratePercent(rate)).Div(decimal.NewFromInt(100)).Round(2)
		if tax.Sub(want).Abs().LessThanOrEqual(decimal.RequireFromString("0.05")) {
			return rate
		}
	}
	return ""
}
