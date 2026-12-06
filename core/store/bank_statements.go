package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"papierleicht.de/core/model"
)

// Bank statements are the PDFs the bank issued, filed per account. Like the
// legacy archive they never change or disappear, and a restore only adds to
// them. A wrongly filed statement can be taken back with a reason; the file
// and the reason both stay.

const bankStatementTables = `
CREATE TABLE IF NOT EXISTS bank_statements (id TEXT PRIMARY KEY, account TEXT NOT NULL, period_from TEXT NOT NULL, period_to TEXT NOT NULL, bank_year INTEGER NOT NULL DEFAULT 0, bank_number INTEGER NOT NULL DEFAULT 0, data BLOB NOT NULL, file BLOB NOT NULL, added_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS bank_statements_account ON bank_statements(account,period_from);
CREATE TABLE IF NOT EXISTS bank_statement_withdrawals (id TEXT PRIMARY KEY REFERENCES bank_statements(id), at TEXT NOT NULL, reason TEXT NOT NULL);
CREATE TRIGGER IF NOT EXISTS bank_statements_immutable_update BEFORE UPDATE ON bank_statements BEGIN SELECT RAISE(ABORT, 'Kontoauszüge sind unveränderlich.'); END;
CREATE TRIGGER IF NOT EXISTS bank_statements_immutable_delete BEFORE DELETE ON bank_statements BEGIN SELECT RAISE(ABORT, 'Kontoauszüge sind unveränderlich.'); END;
CREATE TRIGGER IF NOT EXISTS bank_statement_withdrawals_immutable_update BEFORE UPDATE ON bank_statement_withdrawals BEGIN SELECT RAISE(ABORT, 'Kontoauszüge sind unveränderlich.'); END;
CREATE TRIGGER IF NOT EXISTS bank_statement_withdrawals_immutable_delete BEFORE DELETE ON bank_statement_withdrawals BEGIN SELECT RAISE(ABORT, 'Kontoauszüge sind unveränderlich.'); END;`

// AuditBankStatement is the change-log kind of a filed bank statement.
const AuditBankStatement = "bank-statement"

const sourceBankStatement = "statement:"

// ErrBankStatementKnown reports a file that is already filed.
var ErrBankStatementKnown = errors.New("Dieser Kontoauszug ist schon abgelegt.")

func bankStatementLabel(st model.BankStatement) string {
	return "Kontoauszug " + st.Account + " " + st.From + " bis " + st.To
}

// bankStatementSum covers the stored data, the file and a withdrawal.
func bankStatementSum(raw []byte, fileSum string, w *model.BankStatementWithdrawal) string {
	state := jsonSum(raw) + fileSum
	if w != nil {
		state += stateJSON(w)
	}
	return sumOf([]byte(state))
}

// AddBankStatement files a statement. Its ID is the SHA-256 of the file, so
// the same file is never filed twice (ErrBankStatementKnown).
func (s *Store) AddBankStatement(st model.BankStatement, file []byte) (model.BankStatement, error) {
	if st.Account == "" || st.From == "" || st.To == "" || len(file) == 0 {
		return st, errors.New("Zum Kontoauszug fehlen Konto, Zeitraum oder Datei.")
	}
	st.ID, st.Size, st.Withdrawn = sumOf(file), len(file), nil
	if st.AddedAt == "" {
		st.AddedAt = now()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return st, err
	}
	defer tx.Rollback()
	var n int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM bank_statements WHERE id=?`, st.ID).Scan(&n); err != nil {
		return st, err
	}
	if n > 0 {
		return st, ErrBankStatementKnown
	}
	raw, err := encode(st)
	if err != nil {
		return st, err
	}
	if _, err = tx.Exec(`INSERT INTO bank_statements(id,account,period_from,period_to,bank_year,bank_number,data,file,added_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		st.ID, st.Account, st.From, st.To, st.BankYear, st.BankNumber, raw, file, st.AddedAt); err != nil {
		return st, err
	}
	reason := "Von Hand abgelegt"
	if st.Source == model.BankStatementFinTS {
		reason = "Per FinTS von der Bank abgerufen"
	}
	if err = s.logChange(tx, AuditEntry{Action: AuditCreated, Object: AuditBankStatement, ObjectID: st.ID, Label: bankStatementLabel(st), Reason: reason, After: stateJSON(st), Sum: bankStatementSum(raw, st.ID, nil)}); err != nil {
		return st, err
	}
	return st, tx.Commit()
}

// HasFinTSStatement tells whether the statement a bank lists under this year
// and number is already filed for the account.
func (s *Store) HasFinTSStatement(account string, year, number int) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM bank_statements WHERE account=? AND bank_year=? AND bank_number=?`, account, year, number).Scan(&n)
	return n > 0, err
}

// BankStatements lists all filed statements without their files, by account
// and newest period first.
func (s *Store) BankStatements() ([]model.BankStatement, error) {
	rows, err := s.db.Query(`SELECT s.data,w.at,w.reason FROM bank_statements s LEFT JOIN bank_statement_withdrawals w ON w.id=s.id ORDER BY s.account,s.period_from DESC,s.added_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BankStatement{}
	for rows.Next() {
		var raw []byte
		var at, reason sql.NullString
		if err = rows.Scan(&raw, &at, &reason); err != nil {
			return nil, err
		}
		var st model.BankStatement
		if err = json.Unmarshal(raw, &st); err != nil {
			return nil, err
		}
		if at.Valid {
			st.Withdrawn = &model.BankStatementWithdrawal{At: at.String, Reason: reason.String}
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// BankStatementFile returns a statement with its file.
func (s *Store) BankStatementFile(id string) (model.BankStatement, []byte, error) {
	var raw, file []byte
	var st model.BankStatement
	err := s.db.QueryRow(`SELECT data,file FROM bank_statements WHERE id=?`, id).Scan(&raw, &file)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil, errors.New("Der Kontoauszug wurde nicht gefunden.")
	}
	if err != nil {
		return st, nil, err
	}
	return st, file, json.Unmarshal(raw, &st)
}

// WithdrawBankStatement takes a wrongly filed statement back. The file stays
// and can still be opened; it no longer counts for its months.
func (s *Store) WithdrawBankStatement(id, reason string) error {
	reason = strings.Join(strings.Fields(reason), " ")
	if reason == "" {
		return errors.New("Gib einen Grund an.")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	if err = tx.QueryRow(`SELECT data FROM bank_statements WHERE id=?`, id).Scan(&raw); errors.Is(err, sql.ErrNoRows) {
		return errors.New("Der Kontoauszug wurde nicht gefunden.")
	} else if err != nil {
		return err
	}
	var n int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM bank_statement_withdrawals WHERE id=?`, id).Scan(&n); err != nil || n > 0 {
		if n > 0 {
			return errors.New("Dieser Kontoauszug ist schon zurückgezogen.")
		}
		return err
	}
	var st model.BankStatement
	if err = json.Unmarshal(raw, &st); err != nil {
		return err
	}
	w := &model.BankStatementWithdrawal{At: now(), Reason: reason}
	if _, err = tx.Exec(`INSERT INTO bank_statement_withdrawals(id,at,reason) VALUES(?,?,?)`, id, w.At, w.Reason); err != nil {
		return err
	}
	after := st
	after.Withdrawn = w
	if err = s.logChange(tx, AuditEntry{Action: AuditChanged, Object: AuditBankStatement, ObjectID: id, Label: bankStatementLabel(st), Reason: reason, Before: stateJSON(st), After: stateJSON(after), Sum: bankStatementSum(raw, id, w)}); err != nil {
		return err
	}
	return tx.Commit()
}

// bankStatementObjects lists the statements for the change log check.
func bankStatementObjects(q sqlRunner) ([]auditObject, error) {
	rows, err := q.Query(`SELECT s.id,s.data,w.at,w.reason FROM bank_statements s LEFT JOIN bank_statement_withdrawals w ON w.id=s.id ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auditObject
	for rows.Next() {
		var id string
		var raw []byte
		var at, reason sql.NullString
		if err = rows.Scan(&id, &raw, &at, &reason); err != nil {
			return nil, err
		}
		var st model.BankStatement
		if err = json.Unmarshal(raw, &st); err != nil {
			return nil, err
		}
		var w *model.BankStatementWithdrawal
		if at.Valid {
			w = &model.BankStatementWithdrawal{At: at.String, Reason: reason.String}
		}
		out = append(out, auditObject{AuditBankStatement, id, bankStatementLabel(st), bankStatementSum(raw, id, w)})
	}
	return out, rows.Err()
}

// verifyBankStatementFiles checks that every statement still has its bytes.
func verifyBankStatementFiles(q sqlRunner) (fileCheck, error) {
	var result fileCheck
	rows, err := q.Query(`SELECT id FROM bank_statements ORDER BY id`)
	if err != nil {
		return result, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return result, err
		}
		ids = append(ids, id)
	}
	if err = rows.Close(); err != nil {
		return result, err
	}
	for _, id := range ids {
		var file []byte
		if err = q.QueryRow(`SELECT file FROM bank_statements WHERE id=?`, id).Scan(&file); err != nil {
			return result, err
		}
		result.Count++
		if sumOf(file) != id {
			result.Problems = append(result.Problems, AuditProblem{ProblemFile, AuditBankStatement, id, "Kontoauszug", "Die Datei wurde verändert."})
		}
	}
	return result, nil
}

type backupBankStatement struct {
	ID         string          `json:"id"`
	Account    string          `json:"account"`
	From       string          `json:"from"`
	To         string          `json:"to"`
	BankYear   int             `json:"bankYear,omitempty"`
	BankNumber int             `json:"bankNumber,omitempty"`
	Data       json.RawMessage `json:"data"`
	AddedAt    string          `json:"addedAt"`
	File       []byte          `json:"file,omitempty"`
	Blob       string          `json:"blob,omitempty"`
	// Withdrawn is the withdrawal, if any.
	Withdrawn *model.BankStatementWithdrawal `json:"withdrawn,omitempty"`
}

func backupBankStatements(q sqlRunner, c *blobCollector) ([]backupBankStatement, error) {
	rows, err := q.Query(`SELECT s.id,s.account,s.period_from,s.period_to,s.bank_year,s.bank_number,s.data,s.added_at,length(s.file),w.at,w.reason FROM bank_statements s LEFT JOIN bank_statement_withdrawals w ON w.id=s.id ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	var out []backupBankStatement
	var sizes []int64
	for rows.Next() {
		var v backupBankStatement
		var raw []byte
		var size int64
		var at, reason sql.NullString
		if err = rows.Scan(&v.ID, &v.Account, &v.From, &v.To, &v.BankYear, &v.BankNumber, &raw, &v.AddedAt, &size, &at, &reason); err != nil {
			rows.Close()
			return nil, err
		}
		v.Data = raw
		if at.Valid {
			v.Withdrawn = &model.BankStatementWithdrawal{At: at.String, Reason: reason.String}
		}
		out, sizes = append(out, v), append(sizes, size)
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	for i := range out {
		source := sourceBankStatement + out[i].ID
		if c == nil {
			if out[i].File, err = readBlob(q, source); err != nil {
				return nil, err
			}
			continue
		}
		c.known[source] = out[i].ID
		if out[i].Blob, err = c.reference(source, sizes[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// restoreBankStatements only adds: statements already filed stay as they are.
func restoreBankStatements(tx sqlRunner, statements []backupBankStatement, open BlobOpener) error {
	for _, v := range statements {
		file := v.File
		if v.Blob != "" {
			var err error
			if file, err = openBlob(open, v.Blob); err != nil {
				return err
			}
		}
		if sumOf(file) != v.ID {
			return errors.New("Ein Kontoauszug in der Sicherung ist beschädigt.")
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO bank_statements(id,account,period_from,period_to,bank_year,bank_number,data,file,added_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			v.ID, v.Account, v.From, v.To, v.BankYear, v.BankNumber, []byte(v.Data), file, v.AddedAt); err != nil {
			return err
		}
		if v.Withdrawn != nil {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO bank_statement_withdrawals(id,at,reason) VALUES(?,?,?)`, v.ID, v.Withdrawn.At, v.Withdrawn.Reason); err != nil {
				return err
			}
		}
	}
	return nil
}
