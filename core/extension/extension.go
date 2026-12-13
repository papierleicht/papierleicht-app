// Package extension lets modules outside this repository build on the core:
// they bring their own tables, write to the change log in the transaction of
// their change and follow what happens to invoices, payments, receipts and
// received documents. A module may build on other modules and change their
// tables in its own transaction. The store (see store.Records and
// store.Core) gives modules read access to the core's records and the
// core's own operations inside a module's transaction.
//
// EXPERIMENTAL: the interface may still change in any core version.
//
// The store owns the data of every module, known or not. A program without a
// module keeps its data, backs it up and restores it, so a user can move
// between programs with and without the module and lose nothing. That works
// without the module's code because of a few rules the store enforces:
//
//   - A module has an ID: two to sixteen lowercase letters or digits,
//     beginning with a letter.
//   - Each of its schema objects (tables, indexes, views, triggers) is named
//     ext_<id>_<name> and belongs to one of its own tables. Migrations that
//     create anything else, or touch other objects, are rolled back.
//   - Migrations are numbered from 1 and run exactly once each. They must
//     not depend on data that a fresh database lacks: a restore replays
//     them on an empty schema to load a backup of an older version.
//   - A table whose rows the change log follows ("tracked") has a single
//     primary-key column. The store computes the content hash of each row
//     itself, so a program without the module can still check the log.
//   - A module that requires others runs its migrations after theirs, and
//     the program must bring every module it requires. Its tables may refer
//     to theirs; their log entries and hashes stay with the module that owns
//     the table.
//
// A module is trusted code compiled into the program. The rules keep modules
// and backups apart; they are not a sandbox.
package extension

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"papierleicht.de/core/gdpdu"
	"papierleicht.de/core/model"
)

// Extension describes a module. Only ID and Migrations are required.
type Extension struct {
	ID string
	// Name is shown to the user, for example before a restore; it defaults
	// to the ID.
	Name string
	// Requires names the modules this one builds on. The store runs their
	// migrations and hooks first, whatever the order given to it, and a
	// transaction of this module may change their tables as well.
	Requires []string
	// Migrations build the schema; Migrations[i].Version must be i+1.
	Migrations []Migration
	// Tracked names the tables whose rows the change log follows, without
	// the prefix: "note" stands for ext_<id>_note. Once a table is tracked
	// it stays tracked in the database.
	Tracked []string
	Hooks   Hooks
	// AuditTables join the export for a tax audit and the data view.
	AuditTables []AuditTable
	// Procedure adds sections to the Verfahrensdokumentation.
	Procedure []Section
}

// Migration changes the schema from Version-1 to Version.
type Migration struct {
	Version int
	Up      func(*sql.Tx) error
}

// Querier reads within the store's connection or transaction.
type Querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Tx is the transaction of a change. Hooks receive the transaction of the
// change they follow; Store.ExtensionTx opens one for the module's own work.
// Within it a module changes its own tables and those of the modules it
// requires; store.Core runs the core's operations in it.
type Tx interface {
	Querier
	Exec(query string, args ...any) (sql.Result, error)
	// Log appends an entry to the change log. When Change.Object names a
	// tracked table, the store reads the row with the key Change.ID and
	// records its content hash, or that it is gone.
	Log(Change) error
	// Locked names why a record with these dates may no longer change
	// (closed period or transmitted return), or returns "". createdAt is
	// when the record was made (RFC 3339): a closing only covers what
	// existed before it.
	Locked(createdAt string, dates ...string) (string, error)
}

// Change is a change-log entry of a module. Its object kind in the log is
// "ext:<module>:<Object>".
type Change struct {
	// Module owns the record: empty for the module of the transaction, or
	// the ID of a module it requires when it changed a table of that one.
	Module string
	// Action is a lowercase word such as "created", "changed",
	// "cancelled" or "deleted".
	Action string
	// Object is the kind of record: lowercase letters, digits and "_".
	Object string
	ID     string
	// Label is shown to the user and the auditor.
	Label  string
	Reason string
	// After describes the new state as JSON. For a tracked row it defaults
	// to the row itself.
	After string
}

// Hooks follow the core's work. Every hook is optional. Hooks that receive a
// Tx run inside the transaction of the change: an error rolls back the whole
// change, so a module must only fail when its own data could not be kept.
type Hooks struct {
	// InvoiceHints runs while the user checks an invoice before issuing
	// it. Hints are shown and never block the invoice.
	InvoiceHints func(Querier, model.InvoiceDraft) []string
	// InvoiceIssued runs for every issued document, after it is numbered
	// and logged.
	InvoiceIssued func(Tx, model.InvoiceDraft) error
	// InvoiceCorrected runs in addition to InvoiceIssued when the document
	// is a credit note or corrects an earlier invoice (CorrectsInvoiceID,
	// PrecedingInvoiceNumber).
	InvoiceCorrected func(Tx, model.InvoiceDraft) error
	// InvoiceDeleted runs when an issued invoice that never reached anyone
	// is deleted.
	InvoiceDeleted func(tx Tx, id, number, reason string) error
	// PaymentRecorded and PaymentRevoked follow the payment ledger.
	PaymentRecorded func(Tx, Payment) error
	PaymentRevoked  func(Tx, Payment) error
	// Expense follows the receipts captured by hand (store.Expense):
	// EventCreated, EventChanged and EventCancelled. Receipts are never
	// deleted.
	Expense func(Tx, Event) error
	// Received follows the received documents: EventCreated when one is
	// imported, EventChanged when it is checked again, EventStatus and
	// EventDeleted.
	Received func(Tx, Event) error
	// UsedBy runs before the user cancels or deletes a core record and
	// names how the module still refers to it. The texts warn in the
	// confirmation; they never block, the core's own rules decide.
	UsedBy func(Querier, Reference) []string
	// Liquidity names money the module keeps outside the bank accounts, such
	// as a cash box, for the overview "Reicht das Geld?". It reports balances
	// only, never single movements. It runs whenever the overview is
	// computed; an error leaves the module's balances out and shows an
	// issue instead, the rest of the overview stays.
	Liquidity func(Querier) ([]CashHolding, error)
	// MarginChanges names later changes of the purchase price of items sold
	// under the Differenzbesteuerung (§ 25a UStG), such as a Skonto on the
	// purchase that came after the sale. The core corrects the margin of the
	// issued invoice in the Voranmeldung and the Anlage EÜR on the day of the
	// change (§ 17 Abs. 1 UStG), never by rewriting the invoice. It runs
	// whenever the finances are computed; an error leaves the module's
	// changes out and shows an issue instead.
	MarginChanges func(Querier) ([]MarginChange, error)
}

// MarginChange is a change of the purchase price of one position of an
// issued invoice under the Differenzbesteuerung, as of a day.
type MarginChange struct {
	// ID identifies the change within the module, for example the ID of the
	// Skonto entry.
	ID string
	// InvoiceID and LineID name the issued invoice and its position.
	InvoiceID, LineID string
	// Date is the day of the change (YYYY-MM-DD).
	Date string
	// PurchaseCut is how much the purchase price of the whole position
	// fell, with a decimal point, such as "120.00". A negative amount is a
	// rise. The purchase price never falls below zero.
	PurchaseCut string
	// Label names the change for the user, for example "Skonto beim Ankauf".
	Label string
}

// CashHolding is a balance of money outside the bank accounts, as of a day.
type CashHolding struct {
	// Label names the holding for the user, for example "Kasse".
	Label string
	// Amount is the balance with a decimal point and two decimals, such as
	// "1250.00". It must not be negative.
	Amount string
	// Currency is empty or "EUR". Balances in other currencies are left out.
	Currency string
	// Date is the day of the balance (YYYY-MM-DD).
	Date string
	// Counted is the day the money was last counted, if the module knows it.
	Counted string
	// Note is a short remark shown with the balance.
	Note string
}

// Event is a change of a core record. Hooks read the record itself through
// store.Records in the transaction they receive; after EventDeleted only the
// event is left.
type Event struct {
	Action string
	ID     string
	// Number is the receipt number, so a deleted record can be named.
	Number string
	// From and To are the old and the new status of EventStatus.
	From, To string
	Reason   string
}

// Actions of an Event.
const (
	EventCreated   = "created"
	EventChanged   = "changed"
	EventCancelled = "cancelled"
	EventStatus    = "status"
	EventDeleted   = "deleted"
)

// Reference names a core record for UsedBy.
type Reference struct {
	// Kind is RefExpense, RefReceived or RefCustomer.
	Kind string
	ID   string
}

// Kinds of a Reference.
const (
	RefExpense  = "expense"
	RefReceived = "received"
	RefCustomer = "customer"
)

// Payment is an entry of the payment ledger.
type Payment struct {
	ID string
	// InvoiceID is an issued invoice (Direction "outgoing") or a received
	// one ("incoming").
	InvoiceID string
	Direction string
	Amount    string
	Currency  string
	Date      string
	// Source is where the entry came from: "manual", "bank", "csv" or
	// "shop".
	Source string
	// MeansCode is the payment means of the invoice (UNTDID 4461, BT-81),
	// if it names one; MeansCash marks cash. It says how the invoice asked
	// to be paid, not how this payment was made: see Method and Cash.
	MeansCode string
	// Method is how this payment was made: model.PaymentCash,
	// model.PaymentNonCash or model.PaymentOffset (settled against a claim
	// or a service in return, without money); empty for entries recorded
	// before payments had a method.
	Method string
	// Cash says whether the payment counts as cash: Method if set, else
	// derived from Source and MeansCode (see store.PaymentCash).
	Cash             bool
	Reason           string
	RevokedAt        string
	RevocationReason string
}

// MeansCash is the payment means code for cash.
const MeansCash = model.MeansCash

// AuditTable is a table of a module for the tax audit. It either reads a
// table of the module (Table, Columns with Source, DateColumn) or computes
// its rows for the period (Rows).
type AuditTable struct {
	// Table without the prefix, as in Tracked. For computed rows it only
	// names the file of the export: ext_<id>_<Table>.csv.
	Table       string
	Name        string
	Description string
	// DateColumn limits the rows to the period; empty exports all rows.
	DateColumn string
	// Keys is the number of leading key columns.
	Keys    int
	Columns []AuditColumn
	// Rows computes the rows for the period from and to (inclusive dates),
	// one text per column: dates as YYYY-MM-DD, numbers with a decimal
	// point. The store formats them like the rows of a table.
	Rows func(q Querier, from, to string) ([][]string, error)
}

// AuditColumn is a column of the export and the table column it reads;
// Source stays empty for computed rows.
type AuditColumn struct {
	Source string
	gdpdu.Column
}

// Section is a part of the Verfahrensdokumentation. Text is plain text;
// blank lines separate paragraphs.
type Section struct {
	Title string
	Text  string
}

var (
	idPattern     = regexp.MustCompile(`^[a-z][a-z0-9]{1,15}$`)
	objectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,47}$`)
	actionPattern = regexp.MustCompile(`^[a-z][a-z-]{0,31}$`)
	columnPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
)

// ValidID reports whether id can name a module.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// ValidObject reports whether name can follow the prefix of a schema object
// or name an object kind in the log.
func ValidObject(name string) bool { return objectPattern.MatchString(name) }

// ValidAction reports whether action can be a change-log action.
func ValidAction(action string) bool { return actionPattern.MatchString(action) }

// ValidColumn reports whether name is a plain SQL identifier that needs no
// escaping beyond double quotes.
func ValidColumn(name string) bool { return columnPattern.MatchString(name) }

// Prefix is the common start of the names of a module's schema objects.
func Prefix(id string) string { return "ext_" + id + "_" }

// TableName is the full name of a module's table.
func TableName(id, name string) string { return Prefix(id) + name }

// ObjectKind is the object kind of a module's records in the change log.
func ObjectKind(id, object string) string { return "ext:" + id + ":" + object }

// SplitTable reads the module ID and the name of a module's schema object.
func SplitTable(table string) (id, name string, ok bool) {
	rest, found := strings.CutPrefix(table, "ext_")
	if !found {
		return "", "", false
	}
	id, name, found = strings.Cut(rest, "_")
	if !found || !ValidID(id) || !ValidObject(name) {
		return "", "", false
	}
	return id, name, true
}

// SplitKind reads the module ID and object of a change-log object kind.
func SplitKind(kind string) (id, object string, ok bool) {
	rest, found := strings.CutPrefix(kind, "ext:")
	if !found {
		return "", "", false
	}
	id, object, found = strings.Cut(rest, ":")
	if !found || !ValidID(id) || !ValidObject(object) {
		return "", "", false
	}
	return id, object, true
}

// Validate checks a description before the store uses it.
func (e Extension) Validate() error {
	if !ValidID(e.ID) {
		return fmt.Errorf("extension %q: the ID must be 2 to 16 lowercase letters or digits, beginning with a letter", e.ID)
	}
	if len(e.Migrations) == 0 {
		return fmt.Errorf("extension %s: no migrations", e.ID)
	}
	for i, m := range e.Migrations {
		if m.Version != i+1 || m.Up == nil {
			return fmt.Errorf("extension %s: migration %d must have version %d and a function", e.ID, i+1, i+1)
		}
	}
	required := map[string]bool{}
	for _, r := range e.Requires {
		if !ValidID(r) || r == e.ID || required[r] {
			return fmt.Errorf("extension %s: invalid or repeated required module %q", e.ID, r)
		}
		required[r] = true
	}
	seen := map[string]bool{}
	for _, t := range e.Tracked {
		if !ValidObject(t) || seen[t] {
			return fmt.Errorf("extension %s: invalid or repeated tracked table %q", e.ID, t)
		}
		seen[t] = true
	}
	for _, t := range e.AuditTables {
		if !ValidObject(t.Table) || strings.TrimSpace(t.Name) == "" || len(t.Columns) == 0 {
			return fmt.Errorf("extension %s: audit table %q needs a table, a name and columns", e.ID, t.Table)
		}
		if t.DateColumn != "" && (!ValidColumn(t.DateColumn) || t.Rows != nil) {
			return fmt.Errorf("extension %s: audit table %s: invalid date column", e.ID, t.Table)
		}
		for _, c := range t.Columns {
			if c.Name == "" || (t.Rows == nil && !ValidColumn(c.Source)) || (t.Rows != nil && c.Source != "") {
				return fmt.Errorf("extension %s: audit table %s: invalid column %q", e.ID, t.Table, c.Source)
			}
		}
	}
	return nil
}

// Version is the schema version the migrations reach.
func (e Extension) Version() int { return len(e.Migrations) }

// Title is the name shown to the user.
func (e Extension) Title() string {
	if strings.TrimSpace(e.Name) != "" {
		return e.Name
	}
	return e.ID
}

// Order sorts modules so that each follows the modules it requires, keeping
// the given order otherwise. It fails when a required module is missing or
// modules require each other in a circle.
func Order(list []Extension) ([]Extension, error) {
	byID := map[string]Extension{}
	for _, e := range list {
		byID[e.ID] = e
	}
	out := make([]Extension, 0, len(list))
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(e Extension, path []string) error
	visit = func(e Extension, path []string) error {
		switch state[e.ID] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("extension %s: modules require each other: %s", e.ID, strings.Join(append(path, e.ID), " → "))
		}
		state[e.ID] = 1
		for _, r := range e.Requires {
			dep, ok := byID[r]
			if !ok {
				return fmt.Errorf("extension %s: requires module %s, which the program does not bring", e.ID, r)
			}
			if err := visit(dep, append(path, e.ID)); err != nil {
				return err
			}
		}
		state[e.ID] = 2
		out = append(out, e)
		return nil
	}
	for _, e := range list {
		if err := visit(e, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ErrNewer reports data of a module that a newer version of it wrote.
var ErrNewer = errors.New("extension data is newer than the program")
