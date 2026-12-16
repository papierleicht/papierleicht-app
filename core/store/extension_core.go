package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/model"
)

// Modules read the core's records through Records instead of the core's
// tables, whose layout may change in any version. Core runs the core's own
// operations inside a module's transaction: the same checks, change-log
// entries, period locks and hooks as the service's way, on the same database
// transaction. EXPERIMENTAL, like package extension.

// Rules are the checks the service makes before it calls the store and that
// the store cannot make itself. The service sets them when it opens the
// store; Core applies them as the service does.
type Rules struct {
	// ExpenseCategory accepts the category of a receipt; AssetCategory is the
	// one that needs a useful life.
	ExpenseCategory func(string) bool
	AssetCategory   string
	// DraftGross is the gross total of a draft for the list of invoices, ""
	// while the draft cannot be built yet.
	DraftGross func(model.InvoiceDraft, model.Company) (string, error)
}

// SetRules hands the store the service's checks for Core. Views from As
// share them.
func (s *Store) SetRules(r Rules) { s.ext.rules = r }

// CoreReader reads the core's records, with the model's types. It reads
// everything, unlike the service's lists: the period of an open audit view
// does not limit it.
type CoreReader struct {
	q rowQuerier
}

// Records reads the core's records in q: the transaction a module received,
// or the database.
func Records(q extension.Querier) CoreReader { return CoreReader{q: q} }

// Company reads the company's own details.
func (r CoreReader) Company() (model.Company, error) { return readCompany(r.q) }

// Customers lists the customers by name.
func (r CoreReader) Customers() ([]model.Customer, error) { return readCustomers(r.q) }

// Customer reads one customer; sql.ErrNoRows if there is none.
func (r CoreReader) Customer(id string) (model.Customer, error) {
	var raw []byte
	var c model.Customer
	if err := r.q.QueryRow(`SELECT data FROM customers WHERE id=?`, id).Scan(&raw); err != nil {
		return c, err
	}
	err := json.Unmarshal(raw, &c)
	return c, err
}

// Expenses lists the receipts captured by hand, cancelled ones included,
// newest first, each with why it is locked.
func (r CoreReader) Expenses() ([]Expense, error) {
	list, err := readExpenses(r.q)
	if err != nil {
		return nil, err
	}
	rules, err := lockRules(r.q)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].CancelledAt == "" {
			list[i].Locked = lockedBy(rules, list[i].CreatedAt, list[i].Date, list[i].PaidDate)
		}
	}
	sortExpenses(list)
	return list, nil
}

// Expense reads one receipt without its file; sql.ErrNoRows if there is none.
func (r CoreReader) Expense(id string) (Expense, error) {
	var raw []byte
	var e Expense
	if err := r.q.QueryRow(`SELECT value FROM settings WHERE key=?`, "expense:"+id).Scan(&raw); err != nil {
		return e, err
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, err
	}
	if e.CancelledAt == "" {
		rules, err := lockRules(r.q)
		if err != nil {
			return e, err
		}
		e.Locked = lockedBy(rules, e.CreatedAt, e.Date, e.PaidDate)
	}
	return e, nil
}

// Incomes lists the incomes without an invoice, cancelled ones included,
// newest first, without their files: payments of invoices from another
// program, other business income, sales of assets and money back from
// suppliers (Kind tells them apart, Way how the money came).
func (r CoreReader) Incomes() ([]Income, error) { return readIncomes(r.q) }

// Income reads one income without an invoice, without its file;
// sql.ErrNoRows if there is none.
func (r CoreReader) Income(id string) (Income, error) {
	var raw []byte
	var x Income
	if err := r.q.QueryRow(`SELECT value FROM settings WHERE key=?`, incomePrefix+id).Scan(&raw); err != nil {
		return x, err
	}
	return x, json.Unmarshal(raw, &x)
}

// ReceivedInvoices lists the received documents, newest first, without
// their files.
func (r CoreReader) ReceivedInvoices() ([]model.ReceivedInvoice, error) {
	return readReceived(r.q, func(model.ReceivedInvoice) bool { return true })
}

// ReceivedInvoice reads one received document without its file;
// sql.ErrNoRows if there is none.
func (r CoreReader) ReceivedInvoice(id string) (model.ReceivedInvoice, error) {
	list, err := readReceived(r.q, func(v model.ReceivedInvoice) bool { return v.ID == id })
	if err != nil {
		return model.ReceivedInvoice{}, err
	}
	if len(list) == 0 {
		return model.ReceivedInvoice{}, sql.ErrNoRows
	}
	return list[0], nil
}

// Invoices lists the issued invoices and the drafts, newest first.
func (r CoreReader) Invoices() ([]model.InvoiceSummary, error) { return readInvoiceSummaries(r.q) }

// Invoice reads an issued invoice or a draft; sql.ErrNoRows if there is none.
func (r CoreReader) Invoice(id string) (model.InvoiceDraft, error) { return readInvoice(r.q, id) }

// FinanceSettings reads the finance settings, among them whether the
// company pays VAT on agreed (soll) or received (ist) amounts.
func (r CoreReader) FinanceSettings() (FinanceSettings, error) { return readFinanceSettings(r.q) }

// Payments lists the payment ledger, revoked entries included, in the order
// of recording.
func (r CoreReader) Payments() ([]Payment, error) {
	payments, err := readPayments(r.q)
	if err != nil {
		return nil, err
	}
	return settlingPayments(r.q, payments)
}

// CoreTx runs the core's operations in a module's transaction. Each one
// checks, logs and locks as on the service's way and tells the modules'
// hooks; an error leaves the transaction to be rolled back by the module's
// caller. It never opens a transaction of its own.
type CoreTx struct {
	CoreReader
	tx *sql.Tx
	s  *Store
}

// maxDepth bounds how deeply core operations and hooks may call each other.
const maxDepth = 4

// Core gives a module the core's operations inside tx, the transaction that
// Store.ExtensionTx opened or a hook received.
func Core(tx extension.Tx) (*CoreTx, error) {
	t, ok := tx.(*extensionTx)
	if !ok || t.tx == nil {
		return nil, errors.New("store.Core needs a transaction of the store")
	}
	if t.s.depth >= maxDepth {
		return nil, fmt.Errorf("extension %s: core operations and hooks call each other too deeply", t.id)
	}
	// Hooks that this operation calls see the next depth.
	view := *t.s
	view.depth++
	return &CoreTx{CoreReader: CoreReader{q: t.tx}, tx: t.tx, s: &view}, nil
}

// SaveExpense records or changes a receipt captured by hand, as
// InvoiceService.SaveExpense does; an Attachment is stored as its file.
func (c *CoreTx) SaveExpense(e Expense) (Expense, error) {
	rules := c.s.ext.rules
	if rules.ExpenseCategory == nil {
		return e, errors.New("the service has not set the store's rules")
	}
	saved, err := c.s.saveExpense(c.tx, e, rules.ExpenseCategory, rules.AssetCategory)
	saved.Attachment = nil
	return saved, err
}

// CancelExpense takes a receipt out of all figures with a reason. Receipts
// are never deleted.
func (c *CoreTx) CancelExpense(id, reason string) (Expense, error) {
	return c.s.cancelExpense(c.tx, id, reason)
}

// SaveDraft creates or changes an invoice draft, as InvoiceService.SaveInvoice
// does: the number follows the series, the gross total the draft. Issuing
// stays with the service, which renders and validates the documents.
func (c *CoreTx) SaveDraft(d model.InvoiceDraft) (model.InvoiceDraft, error) {
	rules := c.s.ext.rules
	if rules.DraftGross == nil {
		return d, errors.New("the service has not set the store's rules")
	}
	d.IssuerSnapshot = nil
	d.CorrectionPurpose, d.CorrectionGround = model.NormalizeCorrectionPurpose(d)
	d.SetOffPreceding = model.SetsOffPreceding(d)
	d.CorrectionReason = model.NormalizeCorrectionReason(d)
	d, err := refreshDraftNumber(c.tx, d)
	if err != nil {
		return d, err
	}
	company, err := readCompany(c.tx)
	if err != nil {
		return d, err
	}
	gross, err := rules.DraftGross(d, company)
	if err != nil {
		return d, err
	}
	return saveInvoice(c.tx, d, gross)
}

// RecordPayment adds an entry to the payment ledger of an issued invoice
// ("outgoing") or a received document ("incoming"), as
// InvoiceService.RecordPayment does for a payment without a bank booking:
// Source must be "manual".
func (c *CoreTx) RecordPayment(p Payment) (Payment, error) {
	if p.Source != "manual" {
		return p, errors.New("Module können nur Zahlungen ohne Bankumsatz erfassen.")
	}
	p.BookingID, p.Booking = "", nil
	return c.s.addPayment(c.tx, p)
}

// RevokePayment takes a ledger entry back with a reason; the entry stays.
func (c *CoreTx) RevokePayment(id, reason string) error {
	return c.s.revokePayment(c.tx, id, reason)
}
