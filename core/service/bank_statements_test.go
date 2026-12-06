package service

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func statementService(t *testing.T) (*InvoiceService, *store.Store) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &InvoiceService{sharedState: &sharedState{}, store: db}, db
}

func pdf(text string) string {
	return base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\n" + text))
}

func statementAccount(t *testing.T, s *InvoiceService, key string) model.BankStatementAccount {
	t.Helper()
	accounts, err := s.BankStatements()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accounts {
		if a.Account == key {
			return a
		}
	}
	t.Fatalf("account %s missing in %+v", key, accounts)
	return model.BankStatementAccount{}
}

func TestBankStatementsShowMonthsWithoutStatement(t *testing.T) {
	s, db := statementService(t)
	now := time.Now()
	earlier := now.AddDate(0, -2, 0).Format("2006-01")
	last := now.AddDate(0, -1, 0).Format("2006-01")
	current := now.Format("2006-01")
	csv := "Datum;Betrag;Währung;Partner;IBAN;Verwendungszweck;Referenz\n" +
		earlier + "-10;100;EUR;Kunde;DE1;Zahlung;r-1\n" +
		last + "-12;-20;EUR;Bank;DE2;Gebühr;r-2\n" +
		current + "-01;5;EUR;Kunde;DE1;Zahlung;r-3\n"
	if _, err := s.ImportPaymentCSV("de89 3704 0044 0532 0130 00", csv); err != nil {
		t.Fatal(err)
	}
	key := "DE89370400440532013000"
	a := statementAccount(t, s, key)
	if strings.Join(a.Missing, ",") != last+","+earlier {
		t.Fatalf("missing months = %v, want %s,%s (the current month is not due yet)", a.Missing, last, earlier)
	}

	st, err := s.AddBankStatement("DE89 3704 0044 0532 0130 00", last+"-01", last+"-28", "C:\\Bank\\Auszug.pdf", pdf("eins"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Filename != "Auszug.pdf" || st.Account != key || st.Source != model.BankStatementUpload || st.Size == 0 {
		t.Fatalf("statement = %+v", st)
	}
	if a = statementAccount(t, s, key); strings.Join(a.Missing, ",") != earlier || len(a.Statements) != 1 {
		t.Fatalf("after filing: missing %v, %d statements", a.Missing, len(a.Statements))
	}
	if _, err = s.AddBankStatement(key, last+"-01", last+"-28", "nochmal.pdf", pdf("eins")); err == nil || !strings.Contains(err.Error(), "schon abgelegt") {
		t.Fatalf("the same file was filed twice: %v", err)
	}

	if err = s.WithdrawBankStatement(st.ID, " "); err == nil {
		t.Fatal("withdrawn without a reason")
	}
	if err = s.WithdrawBankStatement(st.ID, "Falsches Konto"); err != nil {
		t.Fatal(err)
	}
	a = statementAccount(t, s, key)
	if strings.Join(a.Missing, ",") != last+","+earlier || len(a.Statements) != 1 || a.Statements[0].Withdrawn == nil || a.Statements[0].Withdrawn.Reason != "Falsches Konto" {
		t.Fatalf("after withdrawal: missing %v, statements %+v", a.Missing, a.Statements)
	}
	if err = s.WithdrawBankStatement(st.ID, "Noch mal"); err == nil {
		t.Fatal("withdrawn twice")
	}

	report, err := db.VerifyAudit(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		t.Fatalf("audit check failed: %+v", report.Problems)
	}
}

func TestBankStatementRefusesWhatIsNoStatement(t *testing.T) {
	s, _ := statementService(t)
	cases := []struct{ account, from, to, encoded, want string }{
		{"DE1", "2026-10-01", "2026-10-31", base64.StdEncoding.EncodeToString([]byte("Datum;Betrag")), "kein PDF"},
		{"", "2026-10-01", "2026-10-31", pdf("x"), "Konto"},
		{"DE1", "2026-10-31", "2026-10-01", pdf("x"), "Ende des Zeitraums"},
		{"DE1", "2025-01-01", "2026-10-31", pdf("x"), "höchstens ein Jahr"},
		{"DE1", "1.10.2026", "2026-10-31", pdf("x"), "Beginn"},
		{"DE1", "2026-10-01", "2026-10-31", "%%%", "nicht lesen"},
	}
	for _, c := range cases {
		if _, err := s.AddBankStatement(c.account, c.from, c.to, "a.pdf", c.encoded); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: error %v, want %q", c, err, c.want)
		}
	}
}

func TestFetchedStatementsAreFiledOncePerBankNumber(t *testing.T) {
	s, _ := statementService(t)
	added, err := s.FileFetchedBankStatement("DE11 2222", "2026-10-01", "2026-10-31", 2026, 10, []byte("%PDF-1.4 Oktober"))
	if err != nil || !added {
		t.Fatalf("first fetch: %v %v", added, err)
	}
	if known, _ := s.HasFetchedBankStatement("de112222", 2026, 10); !known {
		t.Fatal("fetched statement not recognised by its bank number")
	}
	if added, err = s.FileFetchedBankStatement("DE112222", "2026-10-01", "2026-10-31", 2026, 10, []byte("%PDF-1.4 Oktober, neu erzeugt")); err != nil || added {
		t.Fatalf("same bank number filed again: %v %v", added, err)
	}
	if added, err = s.FileFetchedBankStatement("DE112222", "2026-11-01", "2026-11-30", 2026, 11, []byte("%PDF-1.4 Oktober")); err != nil || added {
		t.Fatalf("same file under another number filed again: %v %v", added, err)
	}
	a := statementAccount(t, s, "DE112222")
	if len(a.Statements) != 1 || a.Statements[0].Source != model.BankStatementFinTS || a.Statements[0].Filename != "Kontoauszug 2026-10.pdf" {
		t.Fatalf("statements = %+v", a.Statements)
	}
}

func TestBankStatementsSurviveBackupAndRestore(t *testing.T) {
	s, db := statementService(t)
	st, err := s.AddBankStatement("DE1", "2026-10-01", "2026-10-31", "okt.pdf", pdf("Oktober"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.WithdrawBankStatement(st.ID, "Doppelt"); err != nil {
		t.Fatal(err)
	}
	backup, err := db.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(backup, `"version": 18`) || !strings.Contains(backup, `"bankStatements"`) {
		t.Fatal("the backup does not carry the statements under version 18")
	}
	other, odb := statementService(t)
	if err = odb.RestoreBackup(backup); err != nil {
		t.Fatal(err)
	}
	a := statementAccount(t, other, "DE1")
	if len(a.Statements) != 1 || a.Statements[0].ID != st.ID || a.Statements[0].Withdrawn == nil || a.Statements[0].Withdrawn.Reason != "Doppelt" {
		t.Fatalf("restored statements = %+v", a.Statements)
	}
	if _, data, err := odb.BankStatementFile(st.ID); err != nil || string(data) != "%PDF-1.7\nOktober" {
		t.Fatalf("restored file = %q, %v", data, err)
	}
	report, err := odb.VerifyAudit(nil)
	if err != nil || !report.OK {
		t.Fatalf("audit check after restore: %v %+v", err, report.Problems)
	}
	if err = odb.RestoreBackup(strings.Replace(backup, `"version": 18`, `"version": 19`, 1)); err == nil {
		t.Fatal("a newer backup version was accepted")
	}
}

func TestBankStatementsAreInTheAuditExport(t *testing.T) {
	s, _ := statementService(t)
	st, err := s.AddBankStatement("DE1", "2026-10-01", "2026-10-31", "okt.pdf", pdf("Oktober"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AddBankStatement("DE1", "2025-10-01", "2025-10-31", "alt.pdf", pdf("2025")); err != nil {
		t.Fatal(err)
	}
	r, err := s.auditRecords("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Statements) != 1 || r.Statements[0].ID != st.ID {
		t.Fatalf("statements of the period = %+v", r.Statements)
	}
	files, err := s.auditDocuments(r)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range files {
		if f.Key == "statement:"+st.ID {
			data, err := f.Read()
			found = err == nil && strings.HasPrefix(f.Path, "belege/kontoauszuege/DE1_2026-10-01_") && string(data) == "%PDF-1.7\nOktober"
		}
	}
	if !found {
		t.Fatal("the statement file is missing from the export")
	}
	for _, table := range r.tables(nil) {
		if table.Name == "Kontoauszuege" && len(table.Rows) == 1 && table.Rows[0][0] == st.ID {
			return
		}
	}
	t.Fatal("the export has no row for the statement")
}

func TestStatementIsDueOnlyForTheLastCompleteMonth(t *testing.T) {
	s, _ := statementService(t)
	now := time.Now()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	last := thisMonth.AddDate(0, -1, 0).Format("2006-01")
	earlier := thisMonth.AddDate(0, -3, 0).Format("2006-01")
	header := "Datum;Betrag;Währung;Partner;IBAN;Verwendungszweck;Referenz\n"
	if _, err := s.ImportPaymentCSV("DE1", header+earlier+"-05;10;EUR;Kunde;DE9;Alt;r-1\n"); err != nil {
		t.Fatal(err)
	}
	if due, err := s.StatementDue("DE1"); err != nil || due {
		t.Fatalf("an older gap alone must not ask for a TAN: %v %v", due, err)
	}
	if _, err := s.ImportPaymentCSV("DE1", header+last+"-12;20;EUR;Kunde;DE9;Neu;r-2\n"); err != nil {
		t.Fatal(err)
	}
	if due, err := s.StatementDue("de 1"); err != nil || !due {
		t.Fatalf("last month without statement must be due: %v %v", due, err)
	}
	from, to := last+"-01", thisMonth.AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := s.AddBankStatement("DE1", from, to, "a.pdf", pdf("letzter Monat")); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.StatementDue("DE1"); due {
		t.Fatal("a filed statement must end the due month")
	}
	if due, _ := s.StatementDue("DE2"); due {
		t.Fatal("an unknown account is never due")
	}
}

// Version 18 stands for the statements and for invoices that take over
// advances. A backup with both must bring both back.
func TestBackupCarriesStatementsAndARemainderInvoiceTogether(t *testing.T) {
	s := newTestService(t)
	advance := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, advance.Draft.ID, "2026-03-09", "3570.00")
	rest, err := s.IssueInvoice(finalDraft("RR-1", model.FinalModeRemainder, advance.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	owed := finalBalanceOf(t, s, rest.Draft.ID)
	st, err := s.AddBankStatement("DE1", "2026-03-01", "2026-03-31", "maerz.pdf", pdf("März"))
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"version": 18`, `"bankStatements"`, `"finalBilling"`} {
		if !strings.Contains(backup, part) {
			t.Fatalf("the backup lacks %s", part)
		}
	}

	other := newTestService(t)
	if err = other.RestoreBackup(backup); err != nil {
		t.Fatal(err)
	}
	if taken := finalBalanceOf(t, other, advance.Draft.ID); taken.AbsorbedBy != "RR-1" {
		t.Errorf("restored advance: %+v", taken)
	}
	if got := finalBalanceOf(t, other, rest.Draft.ID); got.Gross != owed.Gross || got.Remaining != owed.Remaining {
		t.Errorf("restored remainder invoice owes %s (remaining %s), want %s (%s)", got.Gross, got.Remaining, owed.Gross, owed.Remaining)
	}
	a := statementAccount(t, other, "DE1")
	if len(a.Statements) != 1 || a.Statements[0].ID != st.ID {
		t.Fatalf("restored statements = %+v", a.Statements)
	}
	if _, data, err := other.store.BankStatementFile(st.ID); err != nil || string(data) != "%PDF-1.7\nMärz" {
		t.Fatalf("restored file = %q, %v", data, err)
	}
	report, err := other.store.VerifyAudit(nil)
	if err != nil || !report.OK {
		t.Fatalf("audit check after restore: %v %+v", err, report.Problems)
	}
}
