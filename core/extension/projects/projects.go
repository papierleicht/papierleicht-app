// Package projects is a second module for the core's tests of package
// extension. It builds on package notes and uses what modules can do
// beyond it: projects keep a note in the notes module, collect receipts,
// received documents and invoices, record costs and bill them through the
// core's own operations, link the invoices and their lines to the project,
// warn before a collected record goes, follow receipts and received
// documents, add a computed table to the tax audit and set a summary
// through the core's document builder. Module adds actions for its pages
// (see service.Module). No program uses it.
package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/extension"
	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/gdpdu"
	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
	"papierleicht.de/core/service"
	"papierleicht.de/core/store"
)

// ID is the module's ID.
const ID = "projects"

// Migrations of the module. Its tables refer to the notes module's.
var Migrations = []extension.Migration{
	{Version: 1, Up: func(tx *sql.Tx) error {
		_, err := tx.Exec(`
CREATE TABLE ext_projects_project (id TEXT PRIMARY KEY, name TEXT NOT NULL, customer_id TEXT NOT NULL DEFAULT '', note_id TEXT REFERENCES ext_notes_note(id), created_at TEXT NOT NULL);
CREATE TABLE ext_projects_item (id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES ext_projects_project(id), kind TEXT NOT NULL, ref TEXT NOT NULL, day TEXT NOT NULL);
CREATE INDEX ext_projects_item_ref ON ext_projects_item(kind, ref);
CREATE TABLE ext_projects_rule (supplier TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES ext_projects_project(id), category TEXT NOT NULL, tax_rate TEXT NOT NULL, paid_with TEXT NOT NULL);
CREATE TABLE ext_projects_event (seq INTEGER PRIMARY KEY, record TEXT NOT NULL, action TEXT NOT NULL, ref TEXT NOT NULL);`)
		return err
	}},
}

// Kinds of the records a project collects.
const (
	KindExpense  = "expense"
	KindReceived = "received"
	KindInvoice  = "invoice"
)

// New describes the module.
func New() extension.Extension {
	return extension.Extension{
		ID:         ID,
		Name:       "Projekte",
		Requires:   []string{notes.ID},
		Migrations: Migrations,
		Tracked:    []string{"project", "item"},
		Hooks: extension.Hooks{
			Expense:  func(tx extension.Tx, ev extension.Event) error { return event(tx, "expense", ev) },
			Received: received,
			UsedBy:   usedBy,
		},
		AuditTables: []extension.AuditTable{{
			Table: "item", Name: "Projektzuordnungen", Description: "Belege und Rechnungen, die einem Projekt zugeordnet sind", DateColumn: "day", Keys: 1,
			Columns: []extension.AuditColumn{
				{Source: "id", Column: gdpdu.Column{Name: "Zuordnung_ID", Kind: gdpdu.Text}},
				{Source: "project_id", Column: gdpdu.Column{Name: "Projekt_ID", Kind: gdpdu.Text}},
				{Source: "kind", Column: gdpdu.Column{Name: "Art", Kind: gdpdu.Text}},
				{Source: "ref", Column: gdpdu.Column{Name: "Datensatz_ID", Kind: gdpdu.Text}},
				{Source: "day", Column: gdpdu.Column{Name: "Datum", Kind: gdpdu.Date}},
			},
		}, {
			Table: "cost", Name: "Projektkosten", Description: "Brutto der zugeordneten, nicht stornierten Ausgaben je Projekt im Zeitraum, berechnet", Keys: 1,
			Columns: []extension.AuditColumn{
				{Column: gdpdu.Column{Name: "Projekt_ID", Kind: gdpdu.Text}},
				{Column: gdpdu.Column{Name: "Projekt", Kind: gdpdu.Text}},
				{Column: gdpdu.Column{Name: "Belege", Kind: gdpdu.Number}},
				{Column: gdpdu.Column{Name: "Brutto", Kind: gdpdu.Number, Accuracy: 2}},
			},
			Rows: costRows,
		}},
		Procedure: []extension.Section{{Title: "Projekte", Text: "Projekte fassen Belege und Rechnungen zusammen.\n\nZuordnungen stehen im Änderungsprotokoll; die Projektkosten werden für den Zeitraum berechnet."}},
	}
}

// Project groups records of the core.
type Project struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CustomerID string `json:"customerId"`
	NoteID     string `json:"noteId"`
	CreatedAt  string `json:"createdAt"`
}

// Module describes the module with the actions its pages call: "list" reads
// the projects, "create" adds one with an optional note.
func Module() service.Module {
	return service.Module{Extension: New(), Actions: []service.Action{
		{Name: "list", Run: func(_ context.Context, s *service.InvoiceService, _ json.RawMessage) (any, error) {
			return List(s.Store().DB())
		}},
		{Name: "create", Write: true, Run: func(_ context.Context, s *service.InvoiceService, payload json.RawMessage) (any, error) {
			var in struct {
				Project
				Note string `json:"note"`
			}
			if err := json.Unmarshal(payload, &in); err != nil {
				return nil, errors.New("Die Angaben zum Projekt lassen sich nicht lesen.")
			}
			return Create(s.Store(), in.Project, in.Note)
		}},
	}}
}

// List reads the projects, ordered by ID.
func List(q extension.Querier) ([]Project, error) {
	rows, err := q.Query(`SELECT id,name,customer_id,COALESCE(note_id,''),created_at FROM ext_projects_project ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err = rows.Scan(&p.ID, &p.Name, &p.CustomerID, &p.NoteID, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func today() string { return time.Now().Format(time.DateOnly) }

// Create adds a project and, with a text, its note in the notes module: one
// transaction, one log entry for each module's record.
func Create(st *store.Store, p Project, note string) (Project, error) {
	if p.ID == "" || strings.TrimSpace(p.Name) == "" {
		return p, errors.New("Ein Projekt braucht eine Kennung und einen Namen.")
	}
	err := st.ExtensionTx(ID, func(tx extension.Tx) error {
		if p.CustomerID != "" {
			if _, err := store.Records(tx).Customer(p.CustomerID); err != nil {
				return fmt.Errorf("Der Kunde des Projekts fehlt: %w", err)
			}
		}
		p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
		if note != "" {
			n, err := notes.Put(tx, notes.Note{ID: "project-" + p.ID, Day: today(), Text: note})
			if err != nil {
				return err
			}
			p.NoteID = n.ID
		}
		if _, err := tx.Exec(`INSERT INTO ext_projects_project(id,name,customer_id,note_id,created_at) VALUES(?,?,?,?,?)`, p.ID, p.Name, p.CustomerID, nullable(p.NoteID), p.CreatedAt); err != nil {
			return err
		}
		return tx.Log(extension.Change{Action: "created", Object: "project", ID: p.ID, Label: "Projekt " + p.Name})
	})
	return p, err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Assign adds a receipt, a received document or an invoice to a project.
func Assign(st *store.Store, projectID, kind, ref string) error {
	return st.ExtensionTx(ID, func(tx extension.Tx) error { return assign(tx, projectID, kind, ref) })
}

func assign(tx extension.Tx, projectID, kind, ref string) error {
	r := store.Records(tx)
	var err error
	switch kind {
	case KindExpense:
		_, err = r.Expense(ref)
	case KindReceived:
		_, err = r.ReceivedInvoice(ref)
	case KindInvoice:
		_, err = r.Invoice(ref)
	default:
		err = errors.New("unknown kind")
	}
	if err != nil {
		return fmt.Errorf("Der Datensatz %s %s fehlt: %w", kind, ref, err)
	}
	id := projectID + ":" + kind + ":" + ref
	if _, err = tx.Exec(`INSERT INTO ext_projects_item(id,project_id,kind,ref,day) VALUES(?,?,?,?,?)`, id, projectID, kind, ref, today()); err != nil {
		return err
	}
	return tx.Log(extension.Change{Action: "created", Object: "item", ID: id, Label: "Zuordnung zu Projekt " + projectID})
}

// RecordCost records a receipt through the core and assigns it to the
// project, in one transaction: without the project there is no receipt.
func RecordCost(st *store.Store, projectID string, e store.Expense) (store.Expense, error) {
	err := st.ExtensionTx(ID, func(tx extension.Tx) error {
		core, err := store.Core(tx)
		if err != nil {
			return err
		}
		if e, err = core.SaveExpense(e); err != nil {
			return err
		}
		return assign(tx, projectID, KindExpense, e.ID)
	})
	return e, err
}

// CancelCost cancels a receipt of the project through the core.
func CancelCost(st *store.Store, expenseID, reason string) error {
	return st.ExtensionTx(ID, func(tx extension.Tx) error {
		core, err := store.Core(tx)
		if err != nil {
			return err
		}
		_, err = core.CancelExpense(expenseID, reason)
		return err
	})
}

// LinkKind is the kind of the links to a project (model.Link).
var LinkKind = extension.ObjectKind(ID, "project")

// Bill creates an invoice draft for the project's customer with the lines
// and assigns it to the project. The invoice and each of its lines link to
// the project; a correction of the invoice keeps the links.
func Bill(st *store.Store, projectID, issueDate string, lines []model.InvoiceLine) (model.InvoiceDraft, error) {
	var d model.InvoiceDraft
	err := st.ExtensionTx(ID, func(tx extension.Tx) error {
		core, err := store.Core(tx)
		if err != nil {
			return err
		}
		var customerID, name string
		if err = tx.QueryRow(`SELECT customer_id,name FROM ext_projects_project WHERE id=?`, projectID).Scan(&customerID, &name); err != nil {
			return err
		}
		customer, err := core.Customer(customerID)
		if err != nil {
			return fmt.Errorf("Das Projekt hat keinen Kunden: %w", err)
		}
		link := model.Link{Kind: LinkKind, ID: projectID, Label: "Projekt " + name}
		lines = append([]model.InvoiceLine(nil), lines...)
		for i := range lines {
			lines[i].Links = append(append([]model.Link(nil), lines[i].Links...), link)
		}
		d = model.NewDraft()
		d.CustomerID, d.Customer, d.IssueDate, d.Lines = customer.ID, customer, issueDate, lines
		d.Links = []model.Link{link}
		if d, err = core.SaveDraft(d); err != nil {
			return err
		}
		return assign(tx, projectID, KindInvoice, d.ID)
	})
	return d, err
}

// Invoices lists the invoices that link to the project, drafts and issued
// ones, corrections included.
func Invoices(q extension.Querier, projectID string) ([]model.LinkingInvoice, error) {
	return store.Records(q).InvoicesLinkingTo(LinkKind, projectID)
}

// Settle records a payment of a project's invoice through the core; Unsettle
// takes it back.
func Settle(st *store.Store, invoiceID, amount, date string) (store.Payment, error) {
	var p store.Payment
	err := st.ExtensionTx(ID, func(tx extension.Tx) error {
		core, err := store.Core(tx)
		if err != nil {
			return err
		}
		p, err = core.RecordPayment(store.Payment{InvoiceID: invoiceID, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: date, Source: "manual", Reason: "Projektzahlung"})
		return err
	})
	return p, err
}

// Unsettle takes back a payment recorded with Settle.
func Unsettle(st *store.Store, paymentID, reason string) error {
	return st.ExtensionTx(ID, func(tx extension.Tx) error {
		core, err := store.Core(tx)
		if err != nil {
			return err
		}
		return core.RevokePayment(paymentID, reason)
	})
}

// Capture makes the module record every received document of supplier as a
// receipt of the project when it is imported.
func Capture(st *store.Store, projectID, supplier, category, taxRate, paidWith string) error {
	return st.ExtensionTx(ID, func(tx extension.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_projects_rule(supplier,project_id,category,tax_rate,paid_with) VALUES(?,?,?,?,?)`, supplier, projectID, category, taxRate, paidWith)
		return err
	})
}

// received follows received documents and records those of a captured
// supplier as receipts, inside the import's transaction.
func received(tx extension.Tx, ev extension.Event) error {
	if err := event(tx, "received", ev); err != nil || ev.Action != extension.EventCreated {
		return err
	}
	doc, err := store.Records(tx).ReceivedInvoice(ev.ID)
	if err != nil {
		return err
	}
	var projectID, category, rate, paidWith string
	err = tx.QueryRow(`SELECT project_id,category,tax_rate,paid_with FROM ext_projects_rule WHERE supplier=?`, doc.Inspection.SellerName).Scan(&projectID, &category, &rate, &paidWith)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	core, err := store.Core(tx)
	if err != nil {
		return err
	}
	e, err := core.SaveExpense(store.Expense{Date: doc.Inspection.IssueDate, Supplier: doc.Inspection.SellerName, Category: category, Gross: doc.Inspection.Totals.Gross,
		TaxRate: rate, PaidWith: paidWith, ReceivedID: doc.ID, DocumentNumber: doc.Inspection.InvoiceNumber})
	if err != nil {
		return err
	}
	return assign(tx, projectID, KindExpense, e.ID)
}

func event(tx extension.Tx, record string, ev extension.Event) error {
	_, err := tx.Exec(`INSERT INTO ext_projects_event(record,action,ref) VALUES(?,?,?)`, record, ev.Action, ev.ID)
	return err
}

// usedBy names the projects that still collect a record.
func usedBy(q extension.Querier, ref extension.Reference) []string {
	query, text := `SELECT DISTINCT p.name FROM ext_projects_item i JOIN ext_projects_project p ON p.id=i.project_id WHERE i.kind=? AND i.ref=? ORDER BY p.name`, "Das Projekt „%s“ enthält diesen Beleg."
	args := []any{ref.Kind, ref.ID}
	if ref.Kind == extension.RefCustomer {
		query, text, args = `SELECT name FROM ext_projects_project WHERE customer_id=? ORDER BY name`, "Das Projekt „%s“ gehört zu diesem Kunden.", []any{ref.ID}
	}
	rows, err := q.Query(query, args...)
	if err != nil {
		return []string{"Die Projekte ließen sich nicht prüfen."}
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			out = append(out, fmt.Sprintf(text, name))
		}
	}
	return out
}

// costRows computes the gross of the project's receipts dated in the period,
// cancelled ones left out. It reads the receipts through the core.
func costRows(q extension.Querier, from, to string) ([][]string, error) {
	expenses, err := store.Records(q).Expenses()
	if err != nil {
		return nil, err
	}
	byID := map[string]store.Expense{}
	for _, e := range expenses {
		byID[e.ID] = e
	}
	rows, err := q.Query(`SELECT p.id,p.name,i.ref FROM ext_projects_item i JOIN ext_projects_project p ON p.id=i.project_id WHERE i.kind=? ORDER BY p.id`, KindExpense)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type total struct {
		name  string
		count int
		gross decimal.Decimal
	}
	totals := map[string]*total{}
	for rows.Next() {
		var id, name, ref string
		if err = rows.Scan(&id, &name, &ref); err != nil {
			return nil, err
		}
		e, ok := byID[ref]
		if !ok || e.CancelledAt != "" || e.Date < from || e.Date > to {
			continue
		}
		if totals[id] == nil {
			totals[id] = &total{name: name}
		}
		totals[id].count++
		totals[id].gross = totals[id].gross.Add(decimal.RequireFromString(e.Gross))
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(totals))
	for id := range totals {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := [][]string{}
	for _, id := range ids {
		t := totals[id]
		out = append(out, []string{id, t.name, fmt.Sprint(t.count), t.gross.StringFixed(2)})
	}
	return out, nil
}

// Margins computes the margin of each position of a project's draft under
// the Differenzbesteuerung, as the invoice will count it.
func Margins(q extension.Querier, invoiceID string) ([]service.LineMargin, map[string]service.Margin, error) {
	r := store.Records(q)
	d, err := r.Invoice(invoiceID)
	if err != nil {
		return nil, nil, err
	}
	company, err := r.Company()
	if err != nil {
		return nil, nil, err
	}
	return service.DraftMargins(d, company)
}

// Events lists what the module followed as "record action id".
func Events(q extension.Querier) ([]string, error) {
	rows, err := q.Query(`SELECT record,action,ref FROM ext_projects_event ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var record, action, ref string
		if err = rows.Scan(&record, &action, &ref); err != nil {
			return nil, err
		}
		out = append(out, record+" "+action+" "+ref)
	}
	return out, rows.Err()
}

// Overview sets a summary of the project as a PDF through the core's
// document builder, in the look of the company's invoices: the customer as
// recipient, the project's details, its receipts with their total and a
// field for the customer to sign. Draft marks it as not yet final.
func Overview(q extension.Querier, projectID string, date time.Time, draft bool) ([]byte, error) {
	r := store.Records(q)
	company, err := r.Company()
	if err != nil {
		return nil, err
	}
	var name, customerID, created string
	if err = q.QueryRow(`SELECT name,customer_id,created_at FROM ext_projects_project WHERE id=?`, projectID).Scan(&name, &customerID, &created); err != nil {
		return nil, fmt.Errorf("Das Projekt fehlt: %w", err)
	}
	doc := pdfinvoice.Document{Title: "Projektübersicht", Number: projectID, Date: date, Draft: draft}
	fields := pdfinvoice.Fields{{Label: "Projekt", Value: name}}
	if t, err := time.Parse(time.RFC3339, created); err == nil {
		fields = append(fields, pdfinvoice.Field{Label: "Angelegt am", Value: t.Format("02.01.2006")})
	}
	if customerID != "" {
		c, err := r.Customer(customerID)
		if err != nil {
			return nil, err
		}
		doc.Recipient = &pdfinvoice.Recipient{Name: c.Name, Contact: c.ContactName, Address: c.Address}
		fields = append(fields, pdfinvoice.Field{Label: "Kunde", Value: c.Name})
	}
	invoices, err := Invoices(q, projectID)
	if err != nil {
		return nil, err
	}
	var numbers []string
	for _, inv := range invoices {
		if inv.Number != "" {
			numbers = append(numbers, inv.Number)
		}
	}
	if len(numbers) > 0 {
		fields = append(fields, pdfinvoice.Field{Label: "Rechnungen", Value: strings.Join(numbers, ", ")})
	}
	rows, err := q.Query(`SELECT ref FROM ext_projects_item WHERE project_id=? AND kind=? ORDER BY day,id`, projectID, KindExpense)
	if err != nil {
		return nil, err
	}
	var refs []string
	for rows.Next() {
		var ref string
		if err = rows.Scan(&ref); err != nil {
			rows.Close()
			return nil, err
		}
		refs = append(refs, ref)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	costs := pdfinvoice.Table{Columns: []pdfinvoice.Column{{Title: "Datum", Width: 2}, {Title: "Beleg", Width: 2}, {Title: "Lieferant", Width: 5}, {Title: "Brutto", Numeric: true, Width: 2}}}
	total := decimal.Zero
	for _, ref := range refs {
		e, err := r.Expense(ref)
		if err != nil {
			return nil, err
		}
		if e.CancelledAt != "" {
			continue
		}
		gross := decimal.RequireFromString(e.Gross)
		total = total.Add(gross)
		day, _ := time.Parse(time.DateOnly, e.Date)
		costs.Rows = append(costs.Rows, []string{day.Format("02.01.2006"), e.Number, e.Supplier, euro(gross)})
	}
	costs.Total = []string{"", "", "Summe", euro(total)}
	doc.Blocks = []pdfinvoice.Block{
		pdfinvoice.Paragraph{Text: pdfinvoice.Text{{Text: "Diese Übersicht fasst das Projekt "}, pdfinvoice.Bold(name), {Text: " zusammen."}}},
		pdfinvoice.Heading{Text: "Angaben"},
		fields,
		pdfinvoice.Heading{Text: "Kosten"},
	}
	if len(costs.Rows) == 0 {
		doc.Blocks = append(doc.Blocks, pdfinvoice.Paragraph{Text: pdfinvoice.Plain("Dem Projekt sind keine Kosten zugeordnet.")})
	} else {
		doc.Blocks = append(doc.Blocks, costs)
	}
	doc.Blocks = append(doc.Blocks,
		pdfinvoice.Checkbox{Text: pdfinvoice.Plain("Die Übersicht ist vollständig.")},
		pdfinvoice.Signatures{{Label: "Kunde"}},
	)
	return pdfinvoice.RenderDocument(&company, doc)
}

func euro(v decimal.Decimal) string {
	return strings.ReplaceAll(v.StringFixed(2), ".", ",") + " €"
}
