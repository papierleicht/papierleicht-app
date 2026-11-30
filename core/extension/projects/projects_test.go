package projects_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/extension"
	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/extension/projects"
	"papierleicht.de/core/model"
	"papierleicht.de/core/service"
	"papierleicht.de/core/store"
	validator "papierleicht.de/core/validation"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "papierleicht-projects-test-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", dir)
	// One validator for every service, as in the service's own tests.
	var once sync.Once
	var shared *validator.Validator
	var sharedErr error
	service.NewValidator = func(string) (*validator.Validator, error) {
		once.Do(func() { shared, sharedErr = validator.New(filepath.Join(dir, "validator-cache")) })
		return shared, sharedErr
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func company() model.Company {
	return model.Company{Name: "Muster GmbH", ContactName: "Max Mustermann", Email: "rechnung@example.de", VATID: "DE123456789", IBAN: "DE89370400440532013000", BIC: "COBADEFFXXX", BankName: "Musterbank", Address: model.Address{Street: "Musterweg 1", Postcode: "10115", City: "Berlin", Country: "DE"}}
}

// newService opens a company with both modules, given in the wrong order:
// the store runs the notes module first all the same.
func newService(t *testing.T, extra ...extension.Extension) (*service.InvoiceService, *store.Store) {
	t.Helper()
	s, err := service.NewInvoiceService(t.TempDir(), append([]extension.Extension{projects.New(), notes.New()}, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.SaveCompany(company()); err != nil {
		t.Fatal(err)
	}
	return s, s.Store()
}

func customer(t *testing.T, s *service.InvoiceService) model.Customer {
	t.Helper()
	c, err := s.SaveCustomer(model.Customer{Name: "Beispielkunde GmbH", Email: "kunde@example.de", Address: model.Address{Street: "Kundenweg 2", Postcode: "20095", City: "Hamburg", Country: "DE"}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func verifyOK(t *testing.T, st *store.Store) {
	t.Helper()
	report, err := st.VerifyAudit(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		t.Fatalf("log check failed: %+v", report.Problems)
	}
}

func count(t *testing.T, q extension.Querier, query string, args ...any) int {
	t.Helper()
	var n int
	if err := q.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func expense(gross string) store.Expense {
	return store.Expense{Date: "2026-03-10", Supplier: "Bürobedarf Müller", Category: "sonstige", Gross: gross, TaxRate: "19", PaidWith: "bank"}
}

func TestAProgramMustBringTheModulesAModuleRequires(t *testing.T) {
	if _, err := store.Open(filepath.Join(t.TempDir(), "test.db"), projects.New()); err == nil || !strings.Contains(err.Error(), "requires module notes") {
		t.Fatalf("open without notes: %v", err)
	}
	a := extension.Extension{ID: "aa", Requires: []string{"bb"}, Migrations: notes.Migrations[:1]}
	b := extension.Extension{ID: "bb", Requires: []string{"aa"}, Migrations: notes.Migrations[:1]}
	if _, err := store.Open(filepath.Join(t.TempDir(), "test.db"), a, b); err == nil || !strings.Contains(err.Error(), "require each other") {
		t.Fatalf("circle: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"), projects.New(), notes.New())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var ids []string
	for _, e := range st.Extensions() {
		ids = append(ids, e.ID)
	}
	if !reflect.DeepEqual(ids, []string{"notes", "projects"}) {
		t.Fatalf("order %v", ids)
	}
}

func TestOneTransactionChangesBothModules(t *testing.T) {
	s, st := newService(t)
	c := customer(t, s)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt", CustomerID: c.ID}, "Start im März"); err != nil {
		t.Fatal(err)
	}
	got, err := notes.List(st.DB())
	if err != nil || len(got) != 1 || got[0].ID != "project-p1" || got[0].Text != "Start im März" {
		t.Fatalf("notes %+v %v", got, err)
	}
	// Each record is logged and hashed by the module that owns its table.
	for _, kind := range []string{extension.ObjectKind(notes.ID, "note"), extension.ObjectKind(projects.ID, "project")} {
		entries, err := st.AuditEntries(store.AuditFilter{Object: kind})
		if err != nil || len(entries) != 1 || entries[0].Sum == "" {
			t.Fatalf("%s: %+v %v", kind, entries, err)
		}
	}
	verifyOK(t, st)

	// A second project with the same ID fails after its note was written:
	// neither the note nor any log entry stays.
	head, _, err := st.AuditHead()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = projects.Create(st, projects.Project{ID: "p1", Name: "Doppelt"}, "bleibt nicht"); err == nil {
		t.Fatal("duplicate project accepted")
	}
	if n := count(t, st.DB(), `SELECT COUNT(*) FROM ext_notes_note`); n != 1 {
		t.Fatalf("%d notes after the rollback", n)
	}
	if after, _, _ := st.AuditHead(); after != head {
		t.Fatalf("log grew from %d to %d", head, after)
	}
	verifyOK(t, st)

	// A module may only log records of the modules it requires.
	err = st.ExtensionTx(notes.ID, func(tx extension.Tx) error {
		return tx.Log(extension.Change{Module: projects.ID, Action: "changed", Object: "project", ID: "p1", Label: "Projekt"})
	})
	if err == nil || !strings.Contains(err.Error(), "may only log") {
		t.Fatalf("notes logged a project: %v", err)
	}
}

func TestCoreOperationsRunInTheModuleTransaction(t *testing.T) {
	s, st := newService(t)
	c := customer(t, s)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt", CustomerID: c.ID}, ""); err != nil {
		t.Fatal(err)
	}
	e, err := projects.RecordCost(st, "p1", expense("119.00"))
	if err != nil {
		t.Fatal(err)
	}
	if e.Net != "100.00" || e.Tax != "19.00" || !strings.HasPrefix(e.Number, "B-") {
		t.Fatalf("expense %+v", e)
	}
	entries, err := st.AuditEntries(store.AuditFilter{Object: store.AuditExpense})
	if err != nil || len(entries) != 1 || entries[0].Action != store.AuditCreated {
		t.Fatalf("log %+v %v", entries, err)
	}

	// The core's checks apply: an unknown category is refused, nothing stays.
	bad := expense("50.00")
	bad.Category = "erfunden"
	if _, err = projects.RecordCost(st, "p1", bad); err == nil || !strings.Contains(err.Error(), "wofür") {
		t.Fatalf("unknown category: %v", err)
	}
	// The receipt is rolled back with the assignment that fails after it,
	// its number included.
	if _, err = projects.RecordCost(st, "fehlt", expense("50.00")); err == nil {
		t.Fatal("cost of a missing project accepted")
	}
	all, err := store.Records(st.DB()).Expenses()
	if err != nil || len(all) != 1 {
		t.Fatalf("expenses %+v %v", all, err)
	}
	next, err := projects.RecordCost(st, "p1", expense("10.00"))
	if err != nil || next.Number[len(next.Number)-4:] != "0002" {
		t.Fatalf("next number %s %v", next.Number, err)
	}

	// A closed period protects the receipt as on the service's way: it can
	// only be cancelled.
	if _, err = st.LockPeriod("2026-01-01", "2026-03-31"); err != nil {
		t.Fatal(err)
	}
	err = st.ExtensionTx(projects.ID, func(tx extension.Tx) error {
		core, err := store.Core(tx)
		if err != nil {
			return err
		}
		changed := e
		changed.Gross = "238.00"
		_, err = core.SaveExpense(changed)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "festgeschrieben") {
		t.Fatalf("closed receipt changed: %v", err)
	}
	if err = projects.CancelCost(st, e.ID, ""); err == nil {
		t.Fatal("cancelled without a reason")
	}
	if err = projects.CancelCost(st, e.ID, "doppelt erfasst"); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Records(st.DB()).Expense(e.ID); got.CancelReason != "doppelt erfasst" {
		t.Fatalf("cancelled %+v", got)
	}

	// A draft gets its number and gross total as on the service's way.
	lines := []model.InvoiceLine{{ID: "1", Name: "Leistung", Quantity: "2", Unit: "HUR", UnitPrice: "50.00", TaxRate: "19", TaxCategory: "S"}}
	d, err := projects.Bill(st, "p1", "2026-04-02", lines)
	if err != nil {
		t.Fatal(err)
	}
	same := model.NewDraft()
	same.CustomerID, same.Customer, same.IssueDate, same.Lines = c.ID, d.Customer, "2026-04-02", lines
	view, err := s.PreviewInvoice(same)
	if err != nil {
		t.Fatal(err)
	}
	summaries, err := store.Records(st.DB()).Invoices()
	if err != nil || len(summaries) != 1 || summaries[0].Status != "draft" || summaries[0].Gross != view.Totals.Gross || d.Number != view.Draft.Number || !d.AutomaticNumber {
		t.Fatalf("draft %+v number %s, service %s %s", summaries, d.Number, view.Totals.Gross, view.Draft.Number)
	}
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := projects.Settle(st, issued.Draft.ID, "119.00", "2026-04-10")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Records(st.DB()).Invoice(issued.Draft.ID); got.Status != "paid" {
		t.Fatalf("status %s", got.Status)
	}
	if err = projects.Unsettle(st, p.ID, "Rücklastschrift"); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Records(st.DB()).Invoice(issued.Draft.ID); got.Status != "issued" {
		t.Fatalf("status after revoking %s", got.Status)
	}
	payments, err := store.Records(st.DB()).Payments()
	if err != nil || len(payments) != 1 || payments[0].RevokedAt == "" || payments[0].Method != model.PaymentNonCash {
		t.Fatalf("payments %+v %v", payments, err)
	}
	// A payment needs the same checks: no payment for a draft.
	if _, err = projects.Settle(st, "fehlt", "1.00", "2026-04-10"); err == nil {
		t.Fatal("payment for a missing invoice")
	}
	verifyOK(t, st)
}

func TestTheCoreNeedsTheServicesRules(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"), notes.New(), projects.New())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err = projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = projects.RecordCost(st, "p1", expense("1.00")); err == nil || !strings.Contains(err.Error(), "rules") {
		t.Fatalf("expense without rules: %v", err)
	}
	if _, err = store.Core(nil); err == nil {
		t.Fatal("core without a transaction")
	}
}

func received(id, seller, gross string) model.ReceivedInvoice {
	return model.ReceivedInvoice{ID: id, Filename: id + ".xml", Kind: "xml", ImportedAt: "2026-03-12T10:00:00Z",
		Inspection: model.ImportInspection{InvoiceNumber: "L-" + id, IssueDate: "2026-03-11", SellerName: seller, Currency: "EUR", Totals: model.Totals{Gross: gross},
			Validation: model.ValidationResult{State: "valid", Issues: []model.ValidationIssue{}}}}
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// failing is a module that fails when a received document is imported.
func failing() extension.Extension {
	return extension.Extension{ID: "failing", Migrations: []extension.Migration{{Version: 1, Up: func(*sql.Tx) error { return nil }}},
		Hooks: extension.Hooks{Received: func(tx extension.Tx, ev extension.Event) error {
			if ev.Action == extension.EventCreated {
				return errors.New("module failed")
			}
			return nil
		}}}
}

func TestAReceiptRecordedInAnEventRollsBackWithALaterError(t *testing.T) {
	for _, fail := range []bool{false, true} {
		var extra []extension.Extension
		if fail {
			extra = append(extra, failing())
		}
		_, st := newService(t, extra...)
		if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt"}, ""); err != nil {
			t.Fatal(err)
		}
		if err := projects.Capture(st, "p1", "Lieferant AG", "sonstige", "19", "bank"); err != nil {
			t.Fatal(err)
		}
		original := []byte("<Invoice/>")
		_, err := st.SaveReceived(received(sum(original), "Lieferant AG", "238.00"), original)
		expenses, listErr := store.Records(st.DB()).Expenses()
		if listErr != nil {
			t.Fatal(listErr)
		}
		docs, _ := store.Records(st.DB()).ReceivedInvoices()
		if fail {
			if err == nil || len(expenses) != 0 || len(docs) != 0 || count(t, st.DB(), `SELECT COUNT(*) FROM ext_projects_item`) != 0 {
				t.Fatalf("failed import kept %d receipts, %d documents: %v", len(expenses), len(docs), err)
			}
			verifyOK(t, st)
			continue
		}
		if err != nil || len(expenses) != 1 || expenses[0].ReceivedID != docs[0].ID || expenses[0].Number != docs[0].ReceiptNumber || expenses[0].Net != "200.00" {
			t.Fatalf("receipt %+v documents %+v: %v", expenses, docs, err)
		}
		verifyOK(t, st)
	}
}

func TestModulesWarnBeforeARecordGoes(t *testing.T) {
	s, st := newService(t)
	c := customer(t, s)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt", CustomerID: c.ID}, ""); err != nil {
		t.Fatal(err)
	}
	e, err := projects.RecordCost(st, "p1", expense("119.00"))
	if err != nil {
		t.Fatal(err)
	}
	original := []byte("<Invoice>2</Invoice>")
	doc, err := st.SaveReceived(received(sum(original), "Papier GmbH", "11.90"), original)
	if err != nil {
		t.Fatal(err)
	}
	if err = projects.Assign(st, "p1", projects.KindReceived, doc.Invoice.ID); err != nil {
		t.Fatal(err)
	}
	for kind, id := range map[string]string{"expense": e.ID, "received": doc.Invoice.ID, "customer": c.ID} {
		got, err := s.UsedBy(kind, id)
		if err != nil || len(got) != 1 || !strings.Contains(got[0], "„Jahresprojekt“") {
			t.Fatalf("%s: %v %v", kind, got, err)
		}
	}
	if got, err := s.UsedBy("expense", "unbekannt"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("unused: %#v %v", got, err)
	}
	if _, err = s.UsedBy("invoice", "x"); err == nil {
		t.Fatal("unknown kind accepted")
	}
	// The warning never blocks: the core's rules decide.
	if _, err = s.CancelExpense(e.ID, "falsch erfasst"); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteCustomer(c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestModulesFollowReceiptsAndReceivedDocuments(t *testing.T) {
	s, st := newService(t)
	saved, err := s.SaveExpense(service.ExpenseUpload{Expense: expense("119.00")})
	if err != nil {
		t.Fatal(err)
	}
	saved.Note = "mit Lieferschein"
	if _, err = s.SaveExpense(service.ExpenseUpload{Expense: saved}); err != nil {
		t.Fatal(err)
	}
	// Saving without a change is no event.
	if _, err = s.SaveExpense(service.ExpenseUpload{Expense: saved}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CancelExpense(saved.ID, "doppelt"); err != nil {
		t.Fatal(err)
	}
	original := []byte("<Invoice>3</Invoice>")
	doc, err := st.SaveReceived(received(sum(original), "Papier GmbH", "11.90"), original)
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Invoice.ID
	if _, err = st.SaveReceived(doc.Invoice, original); err != nil {
		t.Fatal(err) // the same file again changes nothing
	}
	inspection := doc.Invoice.Inspection
	inspection.Validation = model.ValidationResult{State: "invalid", Issues: []model.ValidationIssue{{RuleID: "BR-1"}}}
	if err = st.UpdateReceivedInspection(id, inspection); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ChangeReceivedStatus(id, "misimport", "Testdatei"); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteReceivedMisimport(id, doc.Invoice.Filename, true); err != nil {
		t.Fatal(err)
	}
	got, err := projects.Events(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"expense created " + saved.ID, "expense changed " + saved.ID, "expense cancelled " + saved.ID,
		"received created " + id, "received changed " + id, "received status " + id, "received deleted " + id}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events\n%v\nwant\n%v", got, want)
	}
	journal, err := notes.Journal(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	if len(journal) != 7 || journal[5] != "received-status "+id+" "+doc.Invoice.ReceiptNumber+" misimport" {
		t.Fatalf("notes journal %v", journal)
	}
	verifyOK(t, st)
}

func TestWithoutModulesNothingChanges(t *testing.T) {
	s, err := service.NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.SaveExpense(service.ExpenseUpload{Expense: expense("11.90")}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UsedBy("customer", "x"); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	verifyOK(t, s.Store())
}

func TestAComputedTableJoinsTheAuditExport(t *testing.T) {
	s, st := newService(t)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt"}, ""); err != nil {
		t.Fatal(err)
	}
	for _, gross := range []string{"119.00", "23.80"} {
		if _, err := projects.RecordCost(st, "p1", expense(gross)); err != nil {
			t.Fatal(err)
		}
	}
	later := expense("50.00")
	later.Date = "2026-05-02"
	if _, err := projects.RecordCost(st, "p1", later); err != nil {
		t.Fatal(err)
	}
	records, err := s.AuditRecords("2026-03-01", "2026-03-31")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	var found bool
	for _, table := range records.Tables() {
		if table.Name == "Projektkosten" {
			found, rows = true, table.Rows
		}
	}
	if !found || len(rows) != 1 || !reflect.DeepEqual(rows[0], []string{"p1", "Jahresprojekt", "2", "142,80"}) {
		t.Fatalf("computed rows %v (found %v)", rows, found)
	}
	target := filepath.Join(t.TempDir(), "export.zip")
	if _, err = s.WriteAuditPackage(target, "2026-03-01", "2026-03-31", nil, nil); err != nil {
		t.Fatal(err)
	}
	files := readZip(t, target)
	if !strings.Contains(string(files["ext_projects_cost.csv"]), "Jahresprojekt") || !strings.Contains(string(files["index.xml"]), "ext_projects_cost.csv") || !strings.Contains(string(files["index.xml"]), "ext_projects_item.csv") {
		t.Fatal("the computed table is missing from the export")
	}
}

func TestMarginsOfADraft(t *testing.T) {
	s, st := newService(t)
	c := customer(t, s)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Ankauf", CustomerID: c.ID}, ""); err != nil {
		t.Fatal(err)
	}
	d, err := projects.Bill(st, "p1", "2026-04-02", []model.InvoiceLine{
		{ID: "a", Name: "Gebrauchtes Gerät", Quantity: "1", Unit: "H87", UnitPrice: "1190", PurchasePrice: "595", TaxCategory: "E", TaxRate: "0", TaxTreatment: "margin-goods"},
	})
	if err != nil {
		t.Fatal(err)
	}
	d.TaxTreatment = "margin-goods"
	if _, err = s.SaveInvoice(d); err != nil {
		t.Fatal(err)
	}
	lines, groups, err := projects.Margins(st.DB(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := service.SaleMargin(decimal.RequireFromString("1190"), decimal.RequireFromString("595"))
	if len(lines) != 1 || !lines[0].Known || !lines[0].Tax.Equal(want.Tax) || !groups["VATEX-EU-F"].Base.Equal(want.Base) || want.Base.StringFixed(2) != "500.00" {
		t.Fatalf("lines %+v groups %+v want %+v", lines, groups, want)
	}
}

// A module links its own records to invoices and their lines, sets one as
// the source of a purchase price and writes an item attribute; a correction
// keeps the links, and the module finds every invoice of a project.
func TestProjectLinksFollowTheInvoiceIntoItsCorrection(t *testing.T) {
	s, st := newService(t)
	c := customer(t, s)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Umbau", CustomerID: c.ID}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := projects.Create(st, projects.Project{ID: "p2", Name: "Wartung", CustomerID: c.ID}, ""); err != nil {
		t.Fatal(err)
	}
	item := model.Link{Kind: extension.ObjectKind(projects.ID, "item"), ID: "p1:expense:ankauf", Label: "Ankauf im Projekt Umbau"}
	d, err := projects.Bill(st, "p1", "2026-04-02", []model.InvoiceLine{
		{ID: "a", Name: "Montage", Quantity: "2", Unit: "HUR", UnitPrice: "50.00", TaxRate: "19", TaxCategory: "S",
			Attributes: []model.LineAttribute{{Name: "Seriennummer", Value: "SN-2026-0042"}}},
		{ID: "b", Name: "Gebrauchtes Gerät", Quantity: "1", Unit: "H87", UnitPrice: "300", TaxCategory: "E", TaxRate: "0", TaxTreatment: "margin-goods",
			PurchasePrice: "200", PurchaseSource: &item},
	})
	if err != nil {
		t.Fatal(err)
	}
	d.TaxTreatment = "mixed"
	d.Lines[0].TaxTreatment = "standard"
	project := model.Link{Kind: projects.LinkKind, ID: "p1", Label: "Projekt Umbau"}
	if len(d.Links) != 1 || d.Links[0] != project || len(d.Lines[0].Links) != 1 || d.Lines[0].Links[0] != project {
		t.Fatalf("draft links %+v %+v", d.Links, d.Lines[0].Links)
	}
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(issued.XML, "SN-2026-0042") || strings.Contains(issued.XML, projects.LinkKind) || strings.Contains(issued.XML, "Ankauf im Projekt") {
		t.Fatal("the attribute is missing from the XML or a link reached it")
	}
	if src := issued.Draft.Lines[1].PurchaseSource; src == nil || *src != item {
		t.Fatalf("purchase source %+v", src)
	}
	correction, err := s.CreateCorrectionDraft(issued.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(correction.Draft.Links) != 1 || correction.Draft.Links[0] != project || correction.Draft.Lines[0].Links[0] != project ||
		correction.Draft.Lines[1].PurchaseSource == nil || *correction.Draft.Lines[1].PurchaseSource != item || correction.Draft.Lines[0].Attributes[0].Value != "SN-2026-0042" {
		t.Fatalf("correction %+v", correction.Draft)
	}

	invoices, err := projects.Invoices(st.DB(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(invoices) != 2 || invoices[0].ID != correction.Draft.ID || invoices[0].Status != "draft" || invoices[0].Kind != "credit-note" ||
		invoices[1].ID != issued.Draft.ID || invoices[1].Status != "issued" || !invoices[1].Invoice || len(invoices[1].Lines) != 2 {
		t.Fatalf("invoices of the project %+v", invoices)
	}
	if other, err := projects.Invoices(st.DB(), "p2"); err != nil || len(other) != 0 {
		t.Fatalf("invoices of another project %+v %v", other, err)
	}
	if bought, err := st.InvoicesLinkingTo(item.Kind, item.ID); err != nil || len(bought) != 2 || bought[1].Lines[0] != "b" {
		t.Fatalf("invoices of the purchase %+v %v", bought, err)
	}
	verifyOK(t, st)
}

func TestBackupAndRestoreWithTwoDependentModules(t *testing.T) {
	_, st := newService(t)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Jahresprojekt"}, "Notiz zum Projekt"); err != nil {
		t.Fatal(err)
	}
	if _, err := projects.RecordCost(st, "p1", expense("119.00")); err != nil {
		t.Fatal(err)
	}
	if _, err := notes.Save(st, notes.Note{ID: "n1", Day: "2026-03-10", Text: "mit Datei", File: []byte("Foto")}); err != nil {
		t.Fatal(err)
	}
	doc, files := snapshot(t, st)
	want := state(t, st)

	// Restored into a program that brings the modules in the wrong order.
	both := open(t, filepath.Join(t.TempDir(), "both.db"), projects.New(), notes.New())
	restore(t, both, doc, files)
	if got := state(t, both); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored %v, want %v", got, want)
	}
	verifyOK(t, both)

	// A program without the modules parks their data and checks its log.
	none := open(t, filepath.Join(t.TempDir(), "none.db"))
	restore(t, none, doc, files)
	verifyOK(t, none)
	parked, parkedFiles := snapshot(t, none)

	// Its backup brings both modules back, again in the wrong order.
	again := open(t, filepath.Join(t.TempDir(), "again.db"), projects.New(), notes.New())
	restore(t, again, parked, parkedFiles)
	if got := state(t, again); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored from parked %v, want %v", got, want)
	}
	verifyOK(t, again)

	// The parked database itself opens with the modules, in the wrong order.
	path := filepath.Join(t.TempDir(), "parked.db")
	first := open(t, path)
	restore(t, first, doc, files)
	first.Close()
	reopened := open(t, path, projects.New(), notes.New())
	if got := state(t, reopened); !reflect.DeepEqual(got, want) {
		t.Fatalf("unparked %v, want %v", got, want)
	}
	verifyOK(t, reopened)

	impact, err := reopened.RestoreImpact(doc)
	if err != nil || !reflect.DeepEqual(impact.Modules, []string{"Notizen", "Projekte"}) || len(impact.ModulesMissing) != 0 {
		t.Fatalf("impact %+v %v", impact, err)
	}
	impact, err = reopened.RestoreImpact([]byte(`{"format":"x","version":10}`))
	if err != nil || len(impact.Modules) != 0 || !reflect.DeepEqual(impact.ModulesMissing, []string{"Notizen", "Projekte"}) {
		t.Fatalf("impact without module data %+v %v", impact, err)
	}
}

func open(t *testing.T, path string, extensions ...extension.Extension) *store.Store {
	t.Helper()
	st, err := store.Open(path, extensions...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func snapshot(t *testing.T, st *store.Store) ([]byte, map[string][]byte) {
	t.Helper()
	snap, err := st.ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, b := range snap.Blobs {
		data, err := st.ReadBlob(b)
		if err != nil {
			t.Fatal(err)
		}
		files[b.Sum] = data
	}
	return snap.Document, files
}

func opener(files map[string][]byte) store.BlobOpener {
	return func(sum string) ([]byte, error) {
		data, ok := files[sum]
		if !ok {
			return nil, errors.New("missing file")
		}
		return data, nil
	}
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	out := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = data
	}
	return out
}

func restore(t *testing.T, st *store.Store, doc []byte, files map[string][]byte) {
	t.Helper()
	if err := st.RestoreSnapshot(doc, opener(files), store.BackupEvent{Kind: store.BackupEventRestore, OK: true}); err != nil {
		t.Fatal(err)
	}
}

// state describes the data of both modules and the receipts.
func state(t *testing.T, st *store.Store) []string {
	t.Helper()
	var out []string
	list, err := notes.List(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range list {
		out = append(out, "note "+n.ID+" "+n.Text+" "+string(n.File))
	}
	rows, err := st.DB().Query(`SELECT p.id||' '||p.name||' '||COALESCE(p.note_id,'')||' '||COUNT(i.id) FROM ext_projects_project p LEFT JOIN ext_projects_item i ON i.project_id=p.id GROUP BY p.id ORDER BY p.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err = rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, "project "+s)
	}
	expenses, err := store.Records(st.DB()).Expenses()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range expenses {
		out = append(out, "expense "+e.Number+" "+e.Gross)
	}
	slices.Sort(out)
	return out
}

// echo records a receipt for every receipt recorded: core operations and
// hooks that call each other end at a fixed depth instead of the stack.
func echo() extension.Extension {
	return extension.Extension{ID: "echo", Migrations: []extension.Migration{{Version: 1, Up: func(*sql.Tx) error { return nil }}},
		Hooks: extension.Hooks{Expense: func(tx extension.Tx, ev extension.Event) error {
			if ev.Action != extension.EventCreated {
				return nil
			}
			core, err := store.Core(tx)
			if err != nil {
				return err
			}
			_, err = core.SaveExpense(expense("1.00"))
			return err
		}}}
}

func TestCoreOperationsAndHooksNestOnlySoDeep(t *testing.T) {
	s, st := newService(t, echo())
	if _, err := s.SaveExpense(service.ExpenseUpload{Expense: expense("11.90")}); err == nil || !strings.Contains(err.Error(), "too deeply") {
		t.Fatalf("endless hooks: %v", err)
	}
	if list, _ := store.Records(st.DB()).Expenses(); len(list) != 0 {
		t.Fatalf("%d receipts kept", len(list))
	}
	verifyOK(t, st)
}

// A module sets its own documents with the core's document builder.
// E_RECHNUNG_STUDIO_DOCUMENT_TEST_OUTPUT keeps the PDF to look at.
func TestAModuleSetsADocumentInTheLookOfTheInvoices(t *testing.T) {
	s, st := newService(t)
	c := customer(t, s)
	if _, err := projects.Create(st, projects.Project{ID: "p1", Name: "Umbau Ladenlokal", CustomerID: c.ID}, ""); err != nil {
		t.Fatal(err)
	}
	for _, gross := range []string{"119.00", "59.50"} {
		if _, err := projects.RecordCost(st, "p1", expense(gross)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := projects.Bill(st, "p1", "2026-04-02", []model.InvoiceLine{{ID: "a", Name: "Montage", Quantity: "2", Unit: "HUR", UnitPrice: "50.00", TaxRate: "19", TaxCategory: "S"}}); err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	for _, draft := range []bool{false, true} {
		pdf, err := projects.Overview(st.DB(), "p1", date, draft)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf, []byte("pdfaid:part")) {
			t.Fatalf("not a PDF/A: %.20q", pdf)
		}
		if dir := os.Getenv("E_RECHNUNG_STUDIO_DOCUMENT_TEST_OUTPUT"); dir != "" {
			if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("projects-overview-draft-%v.pdf", draft)), pdf, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := projects.Overview(st.DB(), "fehlt", date, false); err == nil {
		t.Fatal("an overview of a missing project")
	}
}

func TestThePagesCallTheModulesActions(t *testing.T) {
	s, err := service.NewInvoiceServiceWithModules(t.TempDir(), []service.Module{projects.Module(), {Extension: notes.New()}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	created, err := s.As("anna@example.org").CallModule(ctx, projects.ID, "create", json.RawMessage(`{"id":"p1","name":"Umbau","note":"Start im März"}`))
	if err != nil {
		t.Fatal(err)
	}
	var p projects.Project
	if err = json.Unmarshal(created, &p); err != nil || p.ID != "p1" || p.NoteID != "project-p1" || p.CreatedAt == "" {
		t.Fatalf("created %s %v", created, err)
	}
	list, err := s.CallModule(ctx, projects.ID, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []projects.Project
	if err = json.Unmarshal(list, &got); err != nil || len(got) != 1 || got[0] != p {
		t.Fatalf("list %s %v", list, err)
	}
	entries, err := s.Store().AuditEntries(store.AuditFilter{Object: extension.ObjectKind(projects.ID, "project")})
	if err != nil || len(entries) != 1 || entries[0].Actor != "anna@example.org" {
		t.Fatalf("log %+v %v", entries, err)
	}
	verifyOK(t, s.Store())

	// Read-only, the list still answers and creating is refused.
	s.Close()
	dir := t.TempDir()
	ro, err := service.NewInvoiceServiceWithModules(dir, []service.Module{projects.Module(), {Extension: notes.New()}}, projects.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ro.Close() })
	if _, err = ro.CallModule(ctx, projects.ID, "create", json.RawMessage(`{"id":"p2","name":"Neu"}`)); !errors.Is(err, service.ErrModuleReadOnly) {
		t.Fatalf("create read-only: %v", err)
	}
	if list, err = ro.CallModule(ctx, projects.ID, "list", nil); err != nil || string(list) != "[]" {
		t.Fatalf("list read-only %s %v", list, err)
	}
}
