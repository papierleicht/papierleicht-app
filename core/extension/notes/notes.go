// Package notes is a module for the core's tests of package
// extension: dated notes with an optional file, and a journal of what
// happened to invoices, payments, receipts and received documents. Other
// modules build on it (see package projects). No program uses it.
package notes

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/gdpdu"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// ID is the module's ID.
const ID = "notes"

// Migrations of the module. The second one adds a column to tracked rows and a
// table that refers to the first, so tests can restore data of version 1.
var Migrations = []extension.Migration{
	{Version: 1, Up: func(tx *sql.Tx) error {
		_, err := tx.Exec(`
CREATE TABLE ext_notes_note (id TEXT PRIMARY KEY, day TEXT NOT NULL, text TEXT NOT NULL, created_at TEXT NOT NULL, file BLOB);
CREATE INDEX ext_notes_note_day ON ext_notes_note(day);`)
		return err
	}},
	{Version: 2, Up: func(tx *sql.Tx) error {
		_, err := tx.Exec(`
ALTER TABLE ext_notes_note ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;
CREATE TABLE ext_notes_journal (seq INTEGER PRIMARY KEY, event TEXT NOT NULL, ref TEXT NOT NULL, amount TEXT NOT NULL DEFAULT '', means TEXT NOT NULL DEFAULT '', note_id TEXT REFERENCES ext_notes_note(id));`)
		return err
	}},
}

// New describes the module with all its migrations.
func New() extension.Extension { return At(len(Migrations)) }

// At describes the module as it was at schema version n.
func At(n int) extension.Extension {
	e := extension.Extension{
		ID:         ID,
		Name:       "Notizen",
		Migrations: Migrations[:n],
		Tracked:    []string{"note"},
		Hooks: extension.Hooks{
			InvoiceHints: hints,
		},
		AuditTables: []extension.AuditTable{{
			Table: "note", Name: "Notizen", Description: "Notizen zu Geschäftsvorfällen", DateColumn: "day", Keys: 1,
			Columns: []extension.AuditColumn{
				{Source: "id", Column: gdpdu.Column{Name: "Notiz_ID", Kind: gdpdu.Text}},
				{Source: "day", Column: gdpdu.Column{Name: "Datum", Kind: gdpdu.Date}},
				{Source: "text", Column: gdpdu.Column{Name: "Text", Kind: gdpdu.Text}},
				{Source: "file", Column: gdpdu.Column{Name: "Datei_SHA256", Kind: gdpdu.Text}},
			},
		}},
		Procedure: []extension.Section{{Title: "Notizen", Text: "Notizen ergänzen Geschäftsvorfälle.\n\nJede Änderung steht im Änderungsprotokoll."}},
	}
	if n >= 2 {
		e.Hooks.InvoiceIssued = func(tx extension.Tx, d model.InvoiceDraft) error {
			return journal(tx, "issued", d.ID, "", d.PaymentMeansCode)
		}
		e.Hooks.InvoiceCorrected = func(tx extension.Tx, d model.InvoiceDraft) error {
			return journal(tx, "corrected", d.ID, d.CorrectsInvoiceID, "")
		}
		e.Hooks.InvoiceDeleted = func(tx extension.Tx, id, number, reason string) error {
			return journal(tx, "deleted", id, number, "")
		}
		e.Hooks.PaymentRecorded = func(tx extension.Tx, p extension.Payment) error {
			return journal(tx, "paid", p.InvoiceID, p.Amount, paidWith(p))
		}
		e.Hooks.PaymentRevoked = func(tx extension.Tx, p extension.Payment) error {
			return journal(tx, "revoked", p.InvoiceID, p.Amount, paidWith(p))
		}
		e.Hooks.Expense = func(tx extension.Tx, ev extension.Event) error {
			return journal(tx, "expense-"+ev.Action, ev.ID, ev.Number, "")
		}
		e.Hooks.Received = func(tx extension.Tx, ev extension.Event) error {
			return journal(tx, "received-"+ev.Action, ev.ID, ev.Number, ev.To)
		}
	}
	return e
}

// paidWith notes the means the invoice asked for and how the payment was made.
func paidWith(p extension.Payment) string {
	way := "unbar"
	switch {
	case p.Cash:
		way = "bar"
	case p.Method == model.PaymentOffset:
		way = "verrechnet"
	}
	return p.MeansCode + " " + way
}

func journal(tx extension.Tx, event, ref, amount, means string) error {
	_, err := tx.Exec(`INSERT INTO ext_notes_journal(event,ref,amount,means) VALUES(?,?,?,?)`, event, ref, amount, means)
	return err
}

func hints(q extension.Querier, d model.InvoiceDraft) []string {
	var text string
	if err := q.QueryRow(`SELECT text FROM ext_notes_note WHERE day=? ORDER BY id LIMIT 1`, d.IssueDate).Scan(&text); err != nil {
		return nil
	}
	return []string{"Notiz zum Rechnungsdatum: " + text}
}

// Note is a dated note.
type Note struct {
	ID        string
	Day       string
	Text      string
	CreatedAt string
	File      []byte
}

// Save adds or changes a note in one transaction with its log entry. A note
// made before its period was closed stays as it is.
func Save(st *store.Store, n Note) (Note, error) {
	err := st.ExtensionTx(ID, func(tx extension.Tx) error {
		var err error
		n, err = Put(tx, n)
		return err
	})
	return n, err
}

// Put adds or changes a note inside tx: a transaction of this module or of a
// module that requires it. The log entry stays with this module.
func Put(tx extension.Tx, n Note) (Note, error) {
	if _, err := time.Parse(time.DateOnly, n.Day); err != nil || strings.TrimSpace(n.Text) == "" || n.ID == "" {
		return n, errors.New("Eine Notiz braucht eine Kennung, ein Datum und einen Text.")
	}
	var created, day string
	err := tx.QueryRow(`SELECT created_at,day FROM ext_notes_note WHERE id=?`, n.ID).Scan(&created, &day)
	action := "changed"
	if errors.Is(err, sql.ErrNoRows) {
		action, created, err = "created", time.Now().UTC().Format(time.RFC3339), nil
	}
	if err != nil {
		return n, err
	}
	// A closing covers what existed before it, under its old and new date.
	why, err := tx.Locked(created, n.Day, day)
	if err != nil {
		return n, err
	}
	if why != "" {
		return n, errors.New(why)
	}
	n.CreatedAt = created
	if _, err = tx.Exec(`INSERT INTO ext_notes_note(id,day,text,created_at,file) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET day=excluded.day,text=excluded.text,file=excluded.file`,
		n.ID, n.Day, n.Text, n.CreatedAt, n.File); err != nil {
		return n, err
	}
	return n, tx.Log(extension.Change{Module: ID, Action: action, Object: "note", ID: n.ID, Label: "Notiz vom " + n.Day})
}

// Delete removes a note, unless its period is closed.
func Delete(st *store.Store, id, reason string) error {
	return st.ExtensionTx(ID, func(tx extension.Tx) error {
		var day, created string
		if err := tx.QueryRow(`SELECT day,created_at FROM ext_notes_note WHERE id=?`, id).Scan(&day, &created); err != nil {
			return err
		}
		why, err := tx.Locked(created, day)
		if err != nil {
			return err
		}
		if why != "" {
			return errors.New(why)
		}
		if _, err = tx.Exec(`DELETE FROM ext_notes_note WHERE id=?`, id); err != nil {
			return err
		}
		return tx.Log(extension.Change{Action: "deleted", Object: "note", ID: id, Label: "Notiz vom " + day, Reason: reason})
	})
}

// List reads the notes, ordered by ID.
func List(q extension.Querier) ([]Note, error) {
	rows, err := q.Query(`SELECT id,day,text,created_at,file FROM ext_notes_note ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		if err = rows.Scan(&n.ID, &n.Day, &n.Text, &n.CreatedAt, &n.File); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Journal lists the recorded events as "event ref amount means".
func Journal(q extension.Querier) ([]string, error) {
	rows, err := q.Query(`SELECT event,ref,amount,means FROM ext_notes_journal ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var event, ref, amount, means string
		if err = rows.Scan(&event, &ref, &amount, &means); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("%s %s %s %s", event, ref, amount, means))
	}
	return out, rows.Err()
}
