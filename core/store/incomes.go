package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"papierleicht.de/core/model"
	"papierleicht.de/core/vatid"
)

// Income is money received without an invoice of this app: the payment of an
// invoice from another program, other business income, or money a supplier
// gave back. It comes from a bank booking or is recorded by hand. Rows live in the settings table, so the regular
// backup includes them. Amounts never
// change: a mistake is cancelled with a reason and recorded again (GoBD Rz. 58,
// 107).
type Income struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Kind   string `json:"kind"`
	// Date is the day the money came in, the Zufluss in the EÜR: the day of
	// the bank booking once one is linked.
	Date string `json:"date"`
	// TaxDate places the tax in a Voranmeldung: the day of the supply, or of
	// the credit note for a refund.
	TaxDate        string `json:"taxDate"`
	Partner        string `json:"partner"`
	DocumentNumber string `json:"documentNumber,omitempty"`
	Note           string `json:"note,omitempty"`
	// Gross is the amount, with a booking the part of it this income takes; Net and Tax follow
	// from TaxRate ("19", "7", RateMixed, RateExempt or "none").
	Gross        string `json:"gross"`
	TaxRate      string `json:"taxRate"`
	ReducedGross string `json:"reducedGross,omitempty"`
	Net          string `json:"net"`
	Tax          string `json:"tax"`
	// Declared says that the tax was already declared, with the program the
	// invoice comes from; it then stays out of the Voranmeldung.
	Declared bool `json:"declared,omitempty"`
	// Category is the expense category that money from a supplier reduces.
	Category string `json:"category,omitempty"`
	// Country and VATID name a business abroad whose own country taxes the
	// supply (RateEU, RateAbroad).
	Country string `json:"country,omitempty"`
	VATID   string `json:"vatId,omitempty"`
	// BookingID links the bank booking; an income recorded by hand has none
	// until its booking arrives. PaidWith is how the money came (PaidBank,
	// PaidCash, PaidPrivate, PaidOffset); see Way.
	BookingID string `json:"bookingId"`
	PaidWith  string `json:"paidWith,omitempty"`
	// SelfProof says that there is no other document: the entry itself is the
	// proof (Eigenbeleg). ProofReason is why, ProofAt when it was confirmed.
	SelfProof   bool   `json:"selfProof,omitempty"`
	ProofReason string `json:"proofReason,omitempty"`
	ProofAt     string `json:"proofAt,omitempty"`
	// BookingAmount is the whole amount of the booking, if there is one.
	BookingAmount string `json:"bookingAmount"`
	// LegacyID names the document in the legacy archive that proves it.
	LegacyID string `json:"legacyId,omitempty"`
	// AttachmentName, AttachmentType and FileSum describe the file that proves
	// the income, e.g. the invoice of the other program. It lives in
	// expense_files under the income's ID and can be added once, later too.
	AttachmentName string `json:"attachmentName,omitempty"`
	AttachmentType string `json:"attachmentType,omitempty"`
	FileSum        string `json:"fileSum,omitempty"`
	// Attachment carries the file to and from the store; it is never part of
	// the stored row.
	Attachment   []byte `json:"attachment,omitempty"`
	CreatedAt    string `json:"createdAt"`
	CancelledAt  string `json:"cancelledAt,omitempty"`
	CancelReason string `json:"cancelReason,omitempty"`
}

// Kinds of income.
const (
	// IncomeLegacy is the payment of an invoice written with another program.
	IncomeLegacy = "legacy"
	// IncomeOther is other business income, e.g. a grant or a commission.
	IncomeOther = "other"
	// IncomeAsset is the sale of a fixed asset (Anlagevermögen).
	IncomeAsset = "asset"
	// IncomeRefund is a credit of a supplier: the purchase became cheaper.
	IncomeRefund = "refund"
	// IncomeReturn is a payment that came back, e.g. a returned direct debit;
	// the supplier's invoice and its tax stay as they are.
	IncomeReturn = "return"
)

// RateExempt marks a supply without Umsatzsteuer: exempt, or of a small
// business. "none" is no supply at all, e.g. a grant or damages.
const RateExempt = "exempt"

// Services for a business abroad, taxed where the customer is: in another
// member state (reported in the Voranmeldung and the Zusammenfassende Meldung)
// or outside the EU.
const (
	RateEU     = "eu"
	RateAbroad = "abroad"
)

// FromSupplier reports money that reduces expenses instead of adding income.
func (x Income) FromSupplier() bool { return x.Kind == IncomeRefund || x.Kind == IncomeReturn }

// Way is how the money came in. With a booking it came by bank.
func (x Income) Way() string {
	if x.BookingID != "" || x.PaidWith == "" {
		return PaidBank
	}
	return x.PaidWith
}

// AwaitsBooking reports an income recorded by hand that came by bank and has
// no bank booking linked yet.
func (x Income) AwaitsBooking() bool {
	return x.CancelledAt == "" && x.BookingID == "" && x.Way() == PaidBank
}

// CountsVAT reports an income whose tax belongs in a Voranmeldung.
func (x Income) CountsVAT() bool {
	return x.Kind != IncomeReturn && !x.Declared && x.TaxRate != "none"
}

// IncomePart is the share of an income taxed at one rate.
type IncomePart struct {
	Rate     string
	Net, Tax decimal.Decimal
}

// Parts splits an income by tax rate.
func (x Income) Parts() []IncomePart {
	gross, _ := decimal.NewFromString(x.Gross)
	if x.TaxRate == RateMixed {
		reduced, _ := decimal.NewFromString(x.ReducedGross)
		net19, tax19, _ := SplitGross(gross.Sub(reduced), "19")
		net7, tax7, _ := SplitGross(reduced, "7")
		return []IncomePart{{"19", net19, tax19}, {"7", net7, tax7}}
	}
	net, tax, err := splitIncome(gross, x.TaxRate)
	if err != nil {
		return nil
	}
	return []IncomePart{{x.TaxRate, net, tax}}
}

func splitIncome(gross decimal.Decimal, rate string) (decimal.Decimal, decimal.Decimal, error) {
	switch rate {
	case RateExempt, RateEU, RateAbroad:
		return gross, decimal.Zero, nil
	case "19", "7", "none":
		return SplitGross(gross, rate)
	}
	return decimal.Zero, decimal.Zero, errors.New("Wähle aus, wie viel Umsatzsteuer enthalten ist.")
}

func incomeLabel(x Income) string {
	return strings.TrimSpace("Einnahme " + x.Number + " " + x.Partner)
}

func nextIncomeNumber(q sqlRunner) (string, error) {
	year := time.Now().Year()
	name := fmt.Sprintf("income-%d", year)
	if _, err := q.Exec(`INSERT INTO counters(name,value) VALUES(?,1) ON CONFLICT(name) DO UPDATE SET value=value+1`, name); err != nil {
		return "", err
	}
	var n int
	if err := q.QueryRow(`SELECT value FROM counters WHERE name=?`, name).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("E-%d-%04d", year, n), nil
}

// checkIncomeFile validates an attached file: a PDF, a photo or an e-invoice.
func checkIncomeFile(x Income) error {
	switch {
	case len(x.Attachment) > MaxExpenseAttachment:
		return errors.New("Die Datei ist größer als 10 MB.")
	case len(x.Attachment) > 0 && !expenseAttachmentTypes[x.AttachmentType] && x.AttachmentType != "application/xml":
		return errors.New("Hänge ein PDF, ein Foto (JPG, PNG, HEIC), eine XML-Rechnung oder eine E-Mail (.eml) an.")
	case len(x.AttachmentName) > 255:
		return errors.New("Der Dateiname ist zu lang.")
	}
	return nil
}

// rawIncome is the stored row, without the file.
func rawIncome(x Income) ([]byte, error) {
	x.Attachment = nil
	return json.Marshal(x)
}

// The USt-IdNr. of a customer in another member state as the Zusammenfassende
// Meldung and DATEV take it: the country prefix and the shape of its country.
var (
	vatIDFiller = strings.NewReplacer(" ", "", ".", "", "-", "")
)

func normalizeIncome(x *Income, validCategory func(string) bool) error {
	x.Partner, x.Note, x.DocumentNumber = strings.TrimSpace(x.Partner), strings.TrimSpace(x.Note), strings.TrimSpace(x.DocumentNumber)
	if x.TaxDate == "" {
		x.TaxDate = x.Date
	}
	switch {
	case x.Kind != IncomeLegacy && x.Kind != IncomeOther && x.Kind != IncomeAsset && x.Kind != IncomeRefund && x.Kind != IncomeReturn:
		return errors.New("Wähle aus, wofür das Geld kam.")
	case !validDate(x.Date):
		return errors.New("Gib an, wann das Geld kam.")
	case x.BookingID == "" && x.PaidWith != PaidBank && x.PaidWith != PaidCash && x.PaidWith != PaidPrivate && x.PaidWith != PaidOffset:
		return errors.New("Gib an, wie das Geld kam.")
	case x.Kind == IncomeReturn && x.Way() != PaidBank:
		return errors.New("Eine Rücklastschrift kommt auf das Bankkonto zurück.")
	case !validDate(x.TaxDate):
		return errors.New("Gib ein gültiges Datum für die Umsatzsteuer an.")
	case x.Partner == "" || len(x.Partner) > 200:
		return errors.New("Gib an, von wem das Geld kam.")
	case len(x.Note) > 2000 || len(x.DocumentNumber) > 100:
		return errors.New("Fasse Notiz und Belegnummer kürzer.")
	case x.FromSupplier() && !validCategory(x.Category):
		return errors.New("Wähle aus, zu welcher Ausgabe das Geld gehört.")
	}
	x.PaidWith = x.Way()
	if !x.FromSupplier() {
		x.Category = ""
	}
	x.Country, x.VATID = strings.ToUpper(strings.TrimSpace(x.Country)), strings.ToUpper(vatIDFiller.Replace(strings.TrimSpace(x.VATID)))
	switch {
	case x.TaxRate != RateEU && x.TaxRate != RateAbroad:
		x.Country, x.VATID = "", ""
	case x.FromSupplier() || x.Kind == IncomeAsset:
		return errors.New("Wähle aus, wie viel Umsatzsteuer enthalten ist.")
	case len(x.Country) != 2 || x.Country == "DE" || x.TaxRate == RateEU != vatid.OtherMember(x.Country):
		return errors.New("Gib das Land des Kunden als zwei Buchstaben an, zum Beispiel IE für Irland. Es muss zur gewählten Steuer passen.")
	case x.TaxRate == RateEU && (!vatid.Valid(x.VATID) || !vatid.OtherMember(x.VATID[:2])):
		return errors.New("Gib die USt-IdNr. des Kunden mit dem Länderkürzel und im Aufbau seines Landes an, zum Beispiel IE1234567A. Griechenland beginnt mit EL. Sie gehört in die Zusammenfassende Meldung.")
	}
	if x.TaxRate == RateAbroad {
		x.VATID = ""
	}
	if err := checkSelfProof(x.SelfProof, &x.ProofReason, x.Note); err != nil {
		return err
	}
	if x.Kind == IncomeOther || x.Kind == IncomeAsset {
		x.LegacyID = ""
	}
	if x.Kind != IncomeLegacy {
		x.Declared = false
	}
	gross, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(x.Gross), ",", "."))
	if err != nil || !gross.IsPositive() || !gross.Equal(gross.Round(2)) {
		return errors.New("Gib den Betrag mit höchstens zwei Nachkommastellen ein.")
	}
	x.Gross = gross.StringFixed(2)
	if x.TaxRate == RateMixed {
		reduced, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(x.ReducedGross), ",", "."))
		if err != nil || !reduced.IsPositive() || !reduced.LessThan(gross) || !reduced.Equal(reduced.Round(2)) {
			return errors.New("Gib an, welcher Teil des Betrags mit 7 % besteuert ist. Er muss kleiner als der Gesamtbetrag sein.")
		}
		x.ReducedGross = reduced.StringFixed(2)
	} else {
		x.ReducedGross = ""
		if _, _, err = splitIncome(gross, x.TaxRate); err != nil {
			return err
		}
	}
	net, tax := decimal.Zero, decimal.Zero
	for _, p := range x.Parts() {
		net, tax = net.Add(p.Net), tax.Add(p.Tax)
	}
	x.Net, x.Tax = net.StringFixed(2), tax.StringFixed(2)
	return nil
}

// AddIncome records an income, for a bank booking or by hand. A booking may pay
// several invoices and incomes, but never more than its amount.
func (s *Store) AddIncome(x Income, validCategory func(string) bool) (Income, error) {
	if err := normalizeIncome(&x, validCategory); err != nil {
		return x, err
	}
	if err := checkIncomeFile(x); err != nil {
		return x, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return x, err
	}
	defer tx.Rollback()
	if x.BookingID == "" {
		x.BookingAmount = ""
	} else if err = incomeFits(tx, x); err != nil {
		return x, err
	}
	if x.LegacyID != "" {
		side := LegacyIncome
		if x.FromSupplier() {
			side = LegacyExpense
		}
		if err = s.useLegacy(tx, x.LegacyID, side); err != nil {
			return x, err
		}
	}
	x.ID, x.CreatedAt, x.CancelledAt, x.CancelReason = newID("inc"), now(), "", ""
	if x.Number, err = nextIncomeNumber(tx); err != nil {
		return x, err
	}
	x.FileSum, x.ProofAt = "", ""
	if x.SelfProof {
		x.ProofAt = x.CreatedAt
	}
	if len(x.Attachment) > 0 {
		if x.FileSum, err = saveExpenseFile(tx, x.ID, x.Attachment, now()); err != nil {
			return x, err
		}
	} else {
		x.AttachmentName, x.AttachmentType = "", ""
	}
	raw, err := rawIncome(x)
	if err != nil {
		return x, err
	}
	if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?)", incomePrefix+x.ID, raw); err != nil {
		return x, err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditCreated, Object: AuditIncome, ObjectID: x.ID, Label: incomeLabel(x), After: string(raw), Sum: jsonSum(raw)}); err != nil {
		return x, err
	}
	return x, tx.Commit()
}

// incomeFits checks that the booking of an income is free and large enough.
func incomeFits(tx *sql.Tx, x Income) error {
	total, err := decimal.NewFromString(x.BookingAmount)
	if err != nil || !total.IsPositive() {
		return errors.New("Nur ein Geldeingang lässt sich als Einnahme erfassen.")
	}
	if err = bookingFree(tx, x.BookingID); err != nil {
		return err
	}
	gross, _ := decimal.NewFromString(x.Gross)
	used, err := bookingIncome(tx, x.BookingID)
	if err != nil {
		return err
	}
	payments, err := readPayments(tx)
	if err != nil {
		return err
	}
	for _, p := range payments {
		if p.BookingID == x.BookingID && p.RevokedAt == "" {
			used = used.Add(UsedOfBooking(p, total))
		}
	}
	if used.Add(gross).GreaterThan(total) {
		return errors.New("Der Betrag ist höher als der noch offene Teil des Bankumsatzes.")
	}
	return nil
}

// LinkIncomeBooking links the bank booking to an income recorded by hand. The
// day of the booking becomes the day of the income; taxFollows moves the tax
// with it. An income of a closed period only takes a booking of the same day,
// and none moves into a period closed after it was recorded.
func (s *Store) LinkIncomeBooking(id, bookingID, date, amount string, taxFollows bool) (Income, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Income{}, err
	}
	defer tx.Rollback()
	x, before, err := readIncome(tx, id)
	if err != nil {
		return x, err
	}
	switch {
	case x.CancelledAt != "":
		return x, errors.New("Diese Einnahme ist storniert.")
	case !x.AwaitsBooking():
		return x, errors.New("Diese Einnahme braucht keinen Bankumsatz.")
	case bookingID == "" || !validDate(date):
		return x, errors.New("Wähle den Bankumsatz aus.")
	}
	if date != x.Date {
		rules, err := lockRules(tx)
		if err != nil {
			return x, err
		}
		if why := lockedBy(rules, x.CreatedAt, x.Date, x.TaxDate, date); why != "" {
			return x, fmt.Errorf("Der Bankumsatz ist vom %s, die Einnahme vom %s. %s Storniere die Einnahme und erfasse den Bankumsatz.", model.FormatDay(date), model.FormatDay(x.Date), why)
		}
	}
	x.BookingID, x.BookingAmount, x.PaidWith = bookingID, amount, PaidBank
	if err = incomeFits(tx, x); err != nil {
		return x, err
	}
	x.Date = date
	if taxFollows {
		x.TaxDate = date
	}
	raw, err := rawIncome(x)
	if err != nil {
		return x, err
	}
	if _, err = tx.Exec("UPDATE settings SET value=? WHERE key=?", raw, incomePrefix+id); err != nil {
		return x, err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditIncome, ObjectID: id, Label: incomeLabel(x), Reason: "Bankumsatz zugeordnet", Before: string(before), After: string(raw), Sum: jsonSum(raw)}); err != nil {
		return x, err
	}
	return x, tx.Commit()
}

const incomePrefix = "income:"

// bookingFree reports why a booking cannot become an income.
func bookingFree(q sqlRunner, bookingID string) error {
	if err := bookingUntreated(q, bookingID); err != nil {
		return err
	}
	return bookingWithoutExpense(q, bookingID)
}

// bookingUntreated checks that a booking is not marked as a movement of money
// without an invoice.
func bookingUntreated(q sqlRunner, bookingID string) error {
	var raw []byte
	err := q.QueryRow("SELECT value FROM settings WHERE key=?", "booking-treatment:"+bookingID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		var t BookingTreatment
		if err = json.Unmarshal(raw, &t); err != nil {
			return err
		}
		if t.Kind != "" {
			return errors.New("Hebe zuerst die Einordnung als andere Geldbewegung auf.")
		}
	}
	return nil
}

// bookingWithoutExpense checks that no receipt takes the booking.
func bookingWithoutExpense(q sqlRunner, bookingID string) error {
	expenses, err := readExpenses(q)
	if err != nil {
		return err
	}
	for _, e := range expenses {
		if e.BookingID == bookingID && e.CancelledAt == "" {
			return errors.New("Für diesen Bankumsatz ist bereits ein Beleg erfasst.")
		}
	}
	return nil
}

// bookingIncome is what active incomes take of a booking.
func bookingIncome(q sqlRunner, bookingID string) (decimal.Decimal, error) {
	list, err := readIncomes(q)
	if err != nil {
		return decimal.Zero, err
	}
	used := decimal.Zero
	for _, x := range list {
		if x.BookingID == bookingID && x.CancelledAt == "" {
			v, _ := decimal.NewFromString(x.Gross)
			used = used.Add(v)
		}
	}
	return used, nil
}

func readIncomes(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]Income, error) {
	out := []Income{}
	rows, err := q.Query("SELECT value FROM settings WHERE key LIKE 'income:%' ORDER BY json_extract(CAST(value AS TEXT),'$.date') DESC,key")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var x Income
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		if err = json.Unmarshal(raw, &x); err != nil {
			return out, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Incomes lists all incomes with cancelled ones, newest first.
func (s *Store) Incomes() ([]Income, error) {
	list, err := readIncomes(s.db)
	if err != nil {
		return list, err
	}
	if scope := s.scope.Load(); scope != nil {
		kept := make([]Income, 0, len(list))
		for _, x := range list {
			if scope.covers(x.Date, x.TaxDate) {
				kept = append(kept, x)
			}
		}
		list = kept
	}
	return list, nil
}

// ActiveIncomes lists the incomes that count for taxes and reports.
func (s *Store) ActiveIncomes() ([]Income, error) {
	list, err := s.Incomes()
	if err != nil {
		return list, err
	}
	active := make([]Income, 0, len(list))
	for _, x := range list {
		if x.CancelledAt == "" {
			active = append(active, x)
		}
	}
	return active, nil
}

func readIncome(q sqlRunner, id string) (Income, []byte, error) {
	var x Income
	var raw []byte
	err := q.QueryRow("SELECT value FROM settings WHERE key=?", incomePrefix+id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return x, nil, errors.New("Die Einnahme wurde nicht gefunden.")
	}
	if err != nil {
		return x, nil, err
	}
	return x, raw, json.Unmarshal(raw, &x)
}

// IncomeFile returns an income with the bytes of its file.
func (s *Store) IncomeFile(id string) (Income, error) {
	x, _, err := readIncome(s.db, id)
	if err != nil || x.FileSum == "" {
		return x, err
	}
	err = s.db.QueryRow("SELECT data FROM expense_files WHERE expense_id=? AND sha256=?", id, x.FileSum).Scan(&x.Attachment)
	return x, err
}

// AttachIncomeFile adds the missing file of an income. Amounts stay as they
// are, so a closed period takes it too.
func (s *Store) AttachIncomeFile(id, name, mime string, data []byte) (Income, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Income{}, err
	}
	defer tx.Rollback()
	x, before, err := readIncome(tx, id)
	if err != nil {
		return x, err
	}
	switch {
	case x.CancelledAt != "":
		return x, errors.New("Diese Einnahme ist storniert.")
	case x.FileSum != "":
		return x, errors.New("Zu dieser Einnahme ist schon eine Datei gespeichert. Storniere sie und erfasse sie neu, wenn die Datei nicht stimmt.")
	case len(data) == 0:
		return x, errors.New("Wähle eine Datei aus.")
	}
	x.AttachmentName, x.AttachmentType, x.Attachment = name, mime, data
	if err = checkIncomeFile(x); err != nil {
		return x, err
	}
	if x.FileSum, err = saveExpenseFile(tx, id, data, now()); err != nil {
		return x, err
	}
	raw, err := rawIncome(x)
	if err != nil {
		return x, err
	}
	if _, err = tx.Exec("UPDATE settings SET value=? WHERE key=?", raw, incomePrefix+id); err != nil {
		return x, err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditIncome, ObjectID: id, Label: incomeLabel(x), Reason: "Beleg ergänzt", Before: string(before), After: string(raw), Sum: jsonSum(raw)}); err != nil {
		return x, err
	}
	x.Attachment = nil
	return x, tx.Commit()
}

// ConfirmIncomeProof makes an income without a document its own proof.
// Amounts stay as they are, so a closed period takes it too.
func (s *Store) ConfirmIncomeProof(id, note, reason string) (Income, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Income{}, err
	}
	defer tx.Rollback()
	x, before, err := readIncome(tx, id)
	if err != nil {
		return x, err
	}
	switch {
	case x.CancelledAt != "":
		return x, errors.New("Diese Einnahme ist storniert.")
	case x.SelfProof:
		return x, errors.New("Diese Buchung gilt schon als Eigenbeleg.")
	}
	if strings.TrimSpace(x.Note) == "" {
		x.Note = strings.TrimSpace(note)
	}
	x.SelfProof, x.ProofReason, x.ProofAt = true, reason, now()
	if err = checkSelfProof(true, &x.ProofReason, x.Note); err != nil {
		return x, err
	}
	raw, err := rawIncome(x)
	if err != nil {
		return x, err
	}
	if _, err = tx.Exec("UPDATE settings SET value=? WHERE key=?", raw, incomePrefix+id); err != nil {
		return x, err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditIncome, ObjectID: id, Label: incomeLabel(x), Reason: "Eigenbeleg bestätigt", Before: string(before), After: string(raw), Sum: jsonSum(raw)}); err != nil {
		return x, err
	}
	return x, tx.Commit()
}

// CancelIncome takes an income out of all figures; a booking is open again.
// Like a receipt it can also be cancelled in a closed period.
func (s *Store) CancelIncome(id, reason string) (Income, error) {
	var x Income
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return x, errors.New("Gib an, warum du die Einnahme stornierst.")
	}
	if len([]rune(reason)) > 500 {
		return x, errors.New("Fasse den Grund in höchstens 500 Zeichen zusammen.")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return x, err
	}
	defer tx.Rollback()
	x, before, err := readIncome(tx, id)
	if err != nil {
		return x, err
	}
	if x.CancelledAt != "" {
		return x, errors.New("Diese Einnahme ist bereits storniert.")
	}
	x.CancelledAt, x.CancelReason = now(), reason
	raw, err := json.Marshal(x)
	if err != nil {
		return x, err
	}
	if _, err = tx.Exec("UPDATE settings SET value=? WHERE key=?", raw, incomePrefix+id); err != nil {
		return x, err
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditCancelled, Object: AuditIncome, ObjectID: id, Label: incomeLabel(x), Reason: reason, Before: string(before), After: string(raw), Sum: jsonSum(raw)}); err != nil {
		return x, err
	}
	return x, tx.Commit()
}
