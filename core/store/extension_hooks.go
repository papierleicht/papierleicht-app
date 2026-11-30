package store

import (
	"database/sql"
	"strings"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/model"
)

// Hooks of modules run inside the transaction of the change they follow, so
// a module's record and the change stand or fall together. Without modules
// nothing here runs. Modules that require others hear of a change after them.

// emit runs a hook of every module that has one, inside the transaction tx.
func (s *Store) emit(tx *sql.Tx, call func(extension.Hooks, extension.Tx) error) error {
	if s.ext == nil {
		return nil
	}
	for _, e := range s.ext.list {
		if err := call(e.Hooks, &extensionTx{sqlRunner: tx, tx: tx, s: s, id: e.ID}); err != nil {
			return err
		}
	}
	return nil
}

// emitExpense tells the modules about a change of a receipt.
func (s *Store) emitExpense(tx *sql.Tx, ev extension.Event) error {
	return s.emit(tx, func(h extension.Hooks, etx extension.Tx) error {
		if h.Expense == nil {
			return nil
		}
		return h.Expense(etx, ev)
	})
}

// emitReceived tells the modules about a change of a received document.
func (s *Store) emitReceived(tx *sql.Tx, ev extension.Event) error {
	return s.emit(tx, func(h extension.Hooks, etx extension.Tx) error {
		if h.Received == nil {
			return nil
		}
		return h.Received(etx, ev)
	})
}

// UsedBy asks the modules how they still refer to a core record before the
// user cancels or deletes it. The answers only warn: whether the record may
// go is decided by the core's own rules.
func (s *Store) UsedBy(ref extension.Reference) []string {
	if s.ext == nil {
		return nil
	}
	var out []string
	for _, e := range s.ext.list {
		if e.Hooks.UsedBy == nil {
			continue
		}
		for _, text := range e.Hooks.UsedBy(s.db, ref) {
			if text = strings.TrimSpace(text); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}

func (s *Store) hasHook(has func(extension.Hooks) bool) bool {
	if s.ext == nil {
		return false
	}
	for _, e := range s.ext.list {
		if has(e.Hooks) {
			return true
		}
	}
	return false
}

// emitIssued tells the modules about an issued document.
func (s *Store) emitIssued(tx *sql.Tx, d model.InvoiceDraft) error {
	return s.emit(tx, func(h extension.Hooks, tx extension.Tx) error {
		if h.InvoiceIssued != nil {
			if err := h.InvoiceIssued(tx, d); err != nil {
				return err
			}
		}
		if h.InvoiceCorrected != nil && (d.Kind == "credit-note" || d.Kind == "corrected-invoice" || d.CorrectsInvoiceID != "" || d.PrecedingInvoiceNumber != "") {
			return h.InvoiceCorrected(tx, d)
		}
		return nil
	})
}

// emitPayments tells the modules about new and revoked ledger entries.
func (s *Store) emitPayments(tx *sql.Tx, recorded, revoked []Payment) error {
	if len(recorded)+len(revoked) == 0 || !s.hasHook(func(h extension.Hooks) bool { return h.PaymentRecorded != nil || h.PaymentRevoked != nil }) {
		return nil
	}
	event := func(p Payment) (extension.Payment, error) {
		means, err := invoiceMeans(tx, p.Direction, p.InvoiceID)
		if err != nil {
			return extension.Payment{}, err
		}
		cash, _ := PaymentCash(p, means)
		return extension.Payment{ID: p.ID, InvoiceID: p.InvoiceID, Direction: p.Direction, Amount: p.Amount, Currency: p.Currency, Date: p.Date, Source: p.Source,
			MeansCode: means, Method: p.Method, Cash: cash, Reason: p.Reason, RevokedAt: p.RevokedAt, RevocationReason: p.RevocationReason}, nil
	}
	for _, list := range []struct {
		payments []Payment
		hook     func(extension.Hooks) func(extension.Tx, extension.Payment) error
	}{
		{recorded, func(h extension.Hooks) func(extension.Tx, extension.Payment) error { return h.PaymentRecorded }},
		{revoked, func(h extension.Hooks) func(extension.Tx, extension.Payment) error { return h.PaymentRevoked }},
	} {
		for _, p := range list.payments {
			ev, err := event(p)
			if err != nil {
				return err
			}
			if err = s.emit(tx, func(h extension.Hooks, etx extension.Tx) error {
				if hook := list.hook(h); hook != nil {
					return hook(etx, ev)
				}
				return nil
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
