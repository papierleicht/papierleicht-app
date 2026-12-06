package service

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/store"
)

// cashInput has 2,000 € on the account and nothing else to pay.
func cashReportInput(cash ...moduleCash) financeInput {
	in := transitInput()
	in.Cash = cash
	return in
}

func findEntry(entries []FinanceEntry, id string) (FinanceEntry, bool) {
	for _, e := range entries {
		if e.ID == id {
			return e, true
		}
	}
	return FinanceEntry{}, false
}

func TestWithoutCashModuleNothingChanges(t *testing.T) {
	r := buildFinanceReport(cashReportInput())
	assertTraceable(t, r)
	if r.CashBalance.Available || r.CashBalance.Amount != "0.00" || len(r.CashBalance.Entries) != 0 {
		t.Fatalf("cash without a module: %+v", r.CashBalance)
	}
	if r.Available.Amount != "2000.00" || strings.Contains(r.Available.Explanation, "Bargeld") {
		t.Fatalf("available %s: %s", r.Available.Amount, r.Available.Explanation)
	}
	if _, ok := findEntry(r.Available.Entries, "cashBalance"); ok {
		t.Fatal("available lists cash without a module")
	}
}

func TestCashCountsAsMoneyTheBusinessHas(t *testing.T) {
	r := buildFinanceReport(cashReportInput(moduleCash{ID: "kasse", Title: "Kasse", Holdings: []extension.CashHolding{
		{Label: "Kasse", Amount: "350.50", Date: "2026-11-01", Counted: "2026-10-31", Note: "Tagesabschluss"},
		{Label: "Wechselgeld", Amount: "100", Currency: "EUR", Date: "2026-11-01"},
	}}))
	assertTraceable(t, r)
	if !r.CashBalance.Available || r.CashBalance.Amount != "450.50" || r.CashBalance.Incomplete {
		t.Fatalf("cash %+v", r.CashBalance)
	}
	if e := r.CashBalance.Entries[0]; e.Kind != "cash" || e.ID != "kasse:1" || e.Date != "2026-11-01" || e.Label != "Kasse" || e.Note != "Tagesabschluss, zuletzt gezählt am 31.10.2026" {
		t.Fatalf("entry %+v", e)
	}
	// The bank balance stays apart from the cash.
	if r.BankBalance.Amount != "2000.00" || r.Available.Amount != "2450.50" || !strings.Contains(r.Available.Explanation, "Bargeld") {
		t.Fatalf("bank %s, available %s", r.BankBalance.Amount, r.Available.Amount)
	}
	if e, ok := findEntry(r.Available.Entries, "cashBalance"); !ok || e.Amount != "450.50" {
		t.Fatalf("available entries %+v", r.Available.Entries)
	}
	if hasIssue(r, "cash_unavailable") {
		t.Fatalf("issues %+v", r.Issues)
	}
}

func TestFailingCashModuleIsAnIssue(t *testing.T) {
	r := buildFinanceReport(cashReportInput(
		moduleCash{ID: "kasse", Title: "Kasse", Err: errors.New("database is locked")},
		moduleCash{ID: "laden", Title: "Laden", Holdings: []extension.CashHolding{{Label: "Ladenkasse", Amount: "80.00", Date: "2026-11-02"}}},
	))
	assertTraceable(t, r)
	if r.CashBalance.Amount != "80.00" || r.Available.Amount != "2080.00" || !r.CashBalance.Incomplete || !r.Available.Incomplete {
		t.Fatalf("cash %+v, available %s", r.CashBalance, r.Available.Amount)
	}
	var found bool
	for _, i := range r.Issues {
		if i.Code == "cash_unavailable" {
			found = len(i.Entries) == 1 && i.Entries[0].Label == "Kasse" && !strings.Contains(i.Entries[0].Note, "locked")
		}
	}
	if !found {
		t.Fatalf("issues %+v", r.Issues)
	}
}

func TestUnreadableCashIsLeftOut(t *testing.T) {
	r := buildFinanceReport(cashReportInput(moduleCash{ID: "kasse", Title: "Kasse", Holdings: []extension.CashHolding{
		{Label: "Minus", Amount: "-5.00", Date: "2026-11-01"},
		{Label: "Komma", Amount: "5,00", Date: "2026-11-01"},
		{Label: "Drei Stellen", Amount: "5.001", Date: "2026-11-01"},
		{Label: "Ohne Tag", Amount: "5.00"},
		{Label: "Falsch gezählt", Amount: "5.00", Date: "2026-11-01", Counted: "31.10.2026"},
		{Label: "Dollar", Amount: "5.00", Currency: "USD", Date: "2026-11-01"},
		{Amount: "7.00", Date: "2026-11-01"},
	}}))
	assertTraceable(t, r)
	if r.CashBalance.Amount != "7.00" || len(r.CashBalance.Entries) != 1 || r.CashBalance.Entries[0].Label != "Kasse" {
		t.Fatalf("cash %+v", r.CashBalance)
	}
	for _, i := range r.Issues {
		if i.Code == "cash_unavailable" && len(i.Entries) != 5 {
			t.Fatalf("unreadable %+v", i.Entries)
		}
	}
	if !hasIssue(r, "cash_unavailable") || !hasIssue(r, "foreign_currency") {
		t.Fatalf("issues %+v", r.Issues)
	}
}

// cashModule reports what report returns as its balances.
func cashModule(report func(extension.Querier) ([]extension.CashHolding, error)) extension.Extension {
	return extension.Extension{ID: "kasse", Name: "Kasse", Migrations: []extension.Migration{{Version: 1, Up: func(tx *sql.Tx) error {
		_, err := tx.Exec("CREATE TABLE ext_kasse_stand (id TEXT PRIMARY KEY, betrag TEXT NOT NULL)")
		return err
	}}}, Hooks: extension.Hooks{Liquidity: report}}
}

func cashService(t *testing.T, modules ...extension.Extension) *InvoiceService {
	t.Helper()
	s, err := NewInvoiceService(t.TempDir(), modules...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	settings, err := s.FinanceSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.Balances = []store.AccountBalance{{AccountID: "DE02120300000000202051", Amount: "1000.00", Date: "2026-11-02"}}
	if _, err = s.SaveFinanceSettings(settings); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestModuleReportsCashThroughTheHook(t *testing.T) {
	s := cashService(t, cashModule(func(q extension.Querier) ([]extension.CashHolding, error) {
		var amount string
		if err := q.QueryRow("SELECT COALESCE(MAX(betrag), '0.00') FROM ext_kasse_stand").Scan(&amount); err != nil {
			return nil, err
		}
		return []extension.CashHolding{{Label: "Kasse", Amount: amount, Date: "2026-11-02"}}, nil
	}))
	if err := s.Store().ExtensionTx("kasse", func(tx extension.Tx) error {
		_, err := tx.Exec("INSERT INTO ext_kasse_stand (id, betrag) VALUES ('1', '240.00')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r, err := s.FinanceReport("2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if !r.CashBalance.Available || r.CashBalance.Amount != "240.00" || r.BankBalance.Amount != "1000.00" {
		t.Fatalf("cash %+v, bank %s", r.CashBalance, r.BankBalance.Amount)
	}
	if e, ok := findEntry(r.Available.Entries, "cashBalance"); !ok || e.Amount != "240.00" {
		t.Fatalf("available entries %+v", r.Available.Entries)
	}
}

func TestBrokenCashModuleKeepsTheReport(t *testing.T) {
	for name, report := range map[string]func(extension.Querier) ([]extension.CashHolding, error){
		"error": func(extension.Querier) ([]extension.CashHolding, error) { return nil, errors.New("no table") },
		"panic": func(extension.Querier) ([]extension.CashHolding, error) { panic("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			s := cashService(t, cashModule(report))
			r, err := s.FinanceReport("2026-11-01", "2026-11-30")
			if err != nil {
				t.Fatal(err)
			}
			if !r.CashBalance.Available || r.CashBalance.Amount != "0.00" || !hasIssue(r, "cash_unavailable") || r.BankBalance.Amount != "1000.00" {
				t.Fatalf("cash %+v, issues %+v", r.CashBalance, r.Issues)
			}
		})
	}
}

func TestWithoutModuleTheReportHasNoCash(t *testing.T) {
	s := cashService(t)
	r, err := s.FinanceReport("2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if r.CashBalance.Available || len(r.CashBalance.Entries) != 0 || hasIssue(r, "cash_unavailable") {
		t.Fatalf("cash %+v", r.CashBalance)
	}
}
