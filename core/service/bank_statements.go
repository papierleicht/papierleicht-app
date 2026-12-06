package service

import (
	"bytes"
	"encoding/base64"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// maxStatementSize is the largest statement PDF the app files.
const maxStatementSize = 20 << 20

var statementDropRule = dropRule{
	extensions: []string{".pdf"},
	maxSize:    maxStatementSize,
	oneOnly:    "Lege immer nur einen einzelnen Kontoauszug ab.",
	wrongType:  "Lege den Kontoauszug als PDF ab, wie ihn deine Bank im Online-Banking bereitstellt.",
	wrongSize:  "Lege eine PDF-Datei bis 20 MB ab, die nicht leer ist.",
}

// ReadStatementDrop reads a statement PDF dropped on the window.
func ReadStatementDrop(paths []string) any { return readDrop(paths, statementDropRule) }

// BankStatements lists the filed statements per account, with the months
// whose bookings no statement covers yet. Accounts come from the online
// banking, from CSV imports and from the statements themselves.
func (s *InvoiceService) BankStatements() ([]model.BankStatementAccount, error) {
	statements, err := s.store.BankStatements()
	if err != nil {
		return nil, err
	}
	bookings, err := s.PaymentBookings()
	if err != nil {
		return nil, err
	}
	ibans := map[string]string{}
	if s.bank != nil {
		accounts, err := s.bank.Accounts()
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			if a.IBAN != "" {
				ibans[a.ID] = model.NormalizeStatementAccount(a.IBAN)
			}
		}
	}
	days := map[string][]string{}
	for _, b := range bookings {
		key := model.NormalizeStatementAccount(b.AccountID)
		if b.Source == "bank" {
			if key = ibans[b.AccountID]; key == "" {
				continue
			}
		}
		if len(b.Data.BookingDate) >= 10 {
			days[key] = append(days[key], b.Data.BookingDate[:10])
		}
	}
	byAccount := map[string]*model.BankStatementAccount{}
	account := func(key string) *model.BankStatementAccount {
		if byAccount[key] == nil {
			byAccount[key] = &model.BankStatementAccount{Account: key, Statements: []model.BankStatement{}, Missing: []string{}}
		}
		return byAccount[key]
	}
	for _, key := range ibans {
		account(key)
	}
	for key := range days {
		account(key)
	}
	for _, st := range statements {
		a := account(st.Account)
		a.Statements = append(a.Statements, st)
	}
	thisMonth := time.Now().Format("2006-01")
	out := make([]model.BankStatementAccount, 0, len(byAccount))
	for key, a := range byAccount {
		a.Missing = missingStatementMonths(days[key], a.Statements, thisMonth)
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Account < out[j].Account })
	return out, nil
}

// missingStatementMonths are the months before thisMonth with a booking day
// that no statement (still filed) covers, newest first.
func missingStatementMonths(days []string, statements []model.BankStatement, thisMonth string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, day := range days {
		month := day[:7]
		if month >= thisMonth || seen[month] {
			continue
		}
		covered := false
		for _, st := range statements {
			if st.Withdrawn == nil && st.From <= day && day <= st.To {
				covered = true
				break
			}
		}
		if !covered {
			seen[month] = true
			out = append(out, month)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// AddBankStatement files a statement PDF for an account and the period it
// covers (from and to as YYYY-MM-DD). The file is kept exactly as given.
func (s *InvoiceService) AddBankStatement(account, from, to, filename, encoded string) (model.BankStatement, error) {
	if base64.StdEncoding.DecodedLen(len(encoded)) > maxStatementSize+3 {
		return model.BankStatement{}, errors.New("Die Datei ist zu groß (höchstens 20 MB).")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return model.BankStatement{}, errors.New("Die Datei ließ sich nicht lesen.")
	}
	if len(data) > maxStatementSize {
		return model.BankStatement{}, errors.New("Die Datei ist zu groß (höchstens 20 MB).")
	}
	name := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	return s.fileBankStatement(model.BankStatement{Account: account, From: from, To: to, Filename: name, Source: model.BankStatementUpload}, data)
}

func (s *InvoiceService) fileBankStatement(st model.BankStatement, data []byte) (model.BankStatement, error) {
	st.Account = model.NormalizeStatementAccount(st.Account)
	if st.Account == "" {
		return st, errors.New("Wähle das Konto des Auszugs.")
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return st, errors.New("Die Datei ist kein PDF. Lege den Kontoauszug als PDF aus dem Online-Banking ab.")
	}
	from, err := time.Parse("2006-01-02", st.From)
	if err != nil {
		return st, errors.New("Der Beginn des Zeitraums ist ungültig.")
	}
	to, err := time.Parse("2006-01-02", st.To)
	if err != nil || to.Before(from) {
		return st, errors.New("Das Ende des Zeitraums ist ungültig.")
	}
	if to.Sub(from) > 400*24*time.Hour {
		return st, errors.New("Ein Kontoauszug umfasst höchstens ein Jahr.")
	}
	if st.Filename == "" || st.Filename == "." || st.Filename == "/" {
		st.Filename = "Kontoauszug.pdf"
	}
	return s.store.AddBankStatement(st, data)
}

// FileFetchedBankStatement files a statement the online banking fetched. It
// reports false when the bank's year and number or the file are already
// filed.
//
//wails:ignore
func (s *InvoiceService) FileFetchedBankStatement(iban, from, to string, year, number int, data []byte) (bool, error) {
	iban = model.NormalizeStatementAccount(iban)
	if known, err := s.store.HasFinTSStatement(iban, year, number); err != nil || known {
		return false, err
	}
	name := "Kontoauszug"
	if year > 0 && number > 0 {
		name += " " + strconv.Itoa(year) + "-" + strconv.Itoa(number)
	}
	_, err := s.fileBankStatement(model.BankStatement{Account: iban, From: from, To: to, Filename: name + ".pdf", Source: model.BankStatementFinTS, BankYear: year, BankNumber: number}, data)
	if errors.Is(err, store.ErrBankStatementKnown) {
		return false, nil
	}
	return err == nil, err
}

// StatementDue tells whether the last complete month has bookings of the
// IBAN that no filed statement covers. The bank fetch asks for a second TAN
// for the statements only then.
//
//wails:ignore
func (s *InvoiceService) StatementDue(iban string) (bool, error) {
	accounts, err := s.BankStatements()
	if err != nil {
		return false, err
	}
	now := time.Now()
	last := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0).Format("2006-01")
	key := model.NormalizeStatementAccount(iban)
	for _, a := range accounts {
		if a.Account == key {
			return slices.Contains(a.Missing, last), nil
		}
	}
	return false, nil
}

// HasFetchedBankStatement tells whether the statement the bank lists under
// this year and number is already filed for the IBAN.
//
//wails:ignore
func (s *InvoiceService) HasFetchedBankStatement(iban string, year, number int) (bool, error) {
	return s.store.HasFinTSStatement(model.NormalizeStatementAccount(iban), year, number)
}

// WithdrawBankStatement takes a wrongly filed statement back. The file stays
// in the archive with the reason.
func (s *InvoiceService) WithdrawBankStatement(id, reason string) error {
	return s.store.WithdrawBankStatement(id, reason)
}

// OpenBankStatement shows a filed statement in the system viewer.
func (s *InvoiceService) OpenBankStatement(id string) error {
	_, data, err := s.store.BankStatementFile(id)
	if err != nil {
		return err
	}
	if s.host == nil {
		return errors.New("Dateien kannst du nur in der App öffnen.")
	}
	return openTemporaryCopy(s.host, "papierleicht-kontoauszug-*.pdf", data)
}
