package store

import (
	"encoding/json"
	"errors"

	"papierleicht.de/core/model"
)

// SetSupplied records the day the supply of an issued advance invoice was made,
// or takes it back with an empty day. The document itself stays unchanged.
//
// Like a payment it may be recorded late, also for a closed period: only then
// the figures become right, and the report says so. Once it counts in a closed
// period it stays, because its removal would leave no trace in the figures.
func (s *Store) SetSupplied(id, on string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	var status string
	if err = tx.QueryRow(`SELECT data,status FROM invoices WHERE id=?`, id).Scan(&raw, &status); err != nil {
		return errors.New("Die Rechnung wurde nicht gefunden.")
	}
	var d model.InvoiceDraft
	if err = json.Unmarshal(raw, &d); err != nil {
		return err
	}
	if status == "draft" || !d.AdvancePayment || d.Kind != "invoice" {
		return errors.New("Wann die Leistung ausgeführt ist, trägst du nur bei ausgestellten Anzahlungsrechnungen ein.")
	}
	if d.SuppliedOn == on {
		return nil
	}
	if d.SuppliedOn != "" {
		locks, err := readLocks(tx)
		if err != nil {
			return err
		}
		for _, l := range locks {
			if d.SuppliedOn <= l.To && (l.From == "" || d.SuppliedOn >= l.From) {
				return errors.New("Der Tag der Leistung liegt in einem festgeschriebenen Zeitraum und lässt sich nicht mehr ändern.")
			}
		}
	}
	at := ""
	if on != "" {
		at = now()
	}
	if _, err = tx.Exec(`UPDATE invoices SET data=CAST(json_set(data,'$.suppliedOn',?,'$.suppliedRecordedAt',?) AS BLOB) WHERE id=?`, on, at, id); err != nil {
		return err
	}
	day := func(on string) string { return stateJSON(map[string]string{"suppliedOn": on}) }
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditInvoice, ObjectID: id, Label: "Rechnung " + d.Number + ": Leistung ausgeführt",
		Before: day(d.SuppliedOn), After: day(on)}); err != nil {
		return err
	}
	return tx.Commit()
}
