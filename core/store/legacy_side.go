package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"papierleicht.de/core/model"
)

// The archive itself never changes, but a plain PDF from another program does
// not say whether it proves an income or an expense. The user sorts such
// documents; the decision is stored beside the archive and logged.

// Sides of a legacy document.
const (
	LegacyIncome  = "outgoing"
	LegacyExpense = "incoming"
)

const legacySidePrefix = "legacy-side:"

type legacySide struct {
	DocumentID string `json:"documentId"`
	Direction  string `json:"direction"`
	At         string `json:"at"`
}

func readLegacySides(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) (map[string]string, error) {
	out := map[string]string{}
	rows, err := q.Query("SELECT value FROM settings WHERE key LIKE 'legacy-side:%'")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v legacySide
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return out, err
		}
		out[v.DocumentID] = v.Direction
	}
	return out, rows.Err()
}

func validLegacySide(direction string) bool {
	return direction == LegacyIncome || direction == LegacyExpense
}

// SetLegacySide sorts documents whose files do not say what they belong to.
func (s *Store) SetLegacySide(ids []string, direction string) error {
	if !validLegacySide(direction) {
		return errors.New("Wähle aus, ob die Belege zu Einnahmen oder zu Ausgaben gehören.")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if err = s.setLegacySide(tx, id, direction); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) setLegacySide(q sqlRunner, id, direction string) error {
	d, current, err := legacyWithSide(q, id)
	if err != nil {
		return err
	}
	if current == direction {
		return nil
	}
	if d.Direction != "" && d.DirectionBy == "" {
		return errors.New("Bei diesem Beleg steht in den Rechnungsdaten, wozu er gehört.")
	}
	used, err := legacyInUse(q, id)
	if err != nil {
		return err
	}
	if used != "" {
		return errors.New("Dieser Beleg gehört schon zu " + used + ". Storniere sie zuerst.")
	}
	raw, err := json.Marshal(legacySide{DocumentID: id, Direction: direction, At: now()})
	if err != nil {
		return err
	}
	if _, err = q.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", legacySidePrefix+id, raw); err != nil {
		return err
	}
	before := ""
	if current != "" {
		before = stateJSON(map[string]string{"direction": current})
	}
	return s.logChange(q, AuditEntry{Action: AuditChanged, Object: AuditLegacySide, ObjectID: id, Label: legacyLabel(d) + ": Einnahme oder Ausgabe", Before: before, After: string(raw), Sum: jsonSum(raw)})
}

// legacyWithSide reads a document and what it belongs to.
func legacyWithSide(q sqlRunner, id string) (model.LegacyDocument, string, error) {
	var d model.LegacyDocument
	var raw []byte
	err := q.QueryRow(`SELECT data FROM legacy_documents WHERE id=?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return d, "", errors.New("Diesen Beleg gibt es im Altbestand nicht.")
	}
	if err != nil {
		return d, "", err
	}
	if err = json.Unmarshal(raw, &d); err != nil {
		return d, "", err
	}
	var side []byte
	err = q.QueryRow("SELECT value FROM settings WHERE key=?", legacySidePrefix+id).Scan(&side)
	if errors.Is(err, sql.ErrNoRows) {
		return d, d.Direction, nil
	}
	if err != nil {
		return d, "", err
	}
	var v legacySide
	if err = json.Unmarshal(side, &v); err != nil {
		return d, "", err
	}
	return d, v.Direction, nil
}

// legacyInUse names the active record a document proves, if any.
func legacyInUse(q sqlRunner, id string) (string, error) {
	incomes, err := readIncomes(q)
	if err != nil {
		return "", err
	}
	for _, x := range incomes {
		if x.LegacyID == id && x.CancelledAt == "" {
			return "Einnahme " + x.Number, nil
		}
	}
	expenses, err := readExpenses(q)
	if err != nil {
		return "", err
	}
	for _, e := range expenses {
		if e.LegacyID == id && e.CancelledAt == "" {
			return "Ausgabe " + e.Number, nil
		}
	}
	return "", nil
}

// useLegacy checks that a document can prove an income or expense. An unsorted
// one is sorted by being used.
func (s *Store) useLegacy(q sqlRunner, id, direction string) error {
	_, current, err := legacyWithSide(q, id)
	if err != nil {
		return err
	}
	switch {
	case current == "":
		return s.setLegacySide(q, id, direction)
	case current != direction && direction == LegacyIncome:
		return errors.New("Dieser Beleg gehört zu deinen Ausgaben und kann keine Einnahme nachweisen.")
	case current != direction:
		return errors.New("Dieser Beleg gehört zu deinen Einnahmen und kann keine Ausgabe nachweisen.")
	}
	return nil
}
