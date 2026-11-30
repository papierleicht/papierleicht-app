package store

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"papierleicht.de/core/extension"
)

// Format 11 adds the data of modules to a backup. Each module lists its schema
// version, the tables the change log follows and every row of every table.
// The store writes and reads it without module code:
//
//	"extensions": [{
//	  "module": "notes", "version": 2,
//	  "tracked": [{"table": "ext_notes_note", "key": "id"}],
//	  "tables": [{"name": "ext_notes_note", "columns": ["id", "text", "n", "file"],
//	              "rows": [["n1", "Hallo", {"i": "3"}, {"blob": "<sha256>"}]]}]
//	}]
//
// A text value is a JSON string; null is NULL; {"i": "…"} is an integer,
// {"r": "…"} a real, {"t": "<base64>"} text that is no valid UTF-8,
// {"b": "<base64>"} a file inline and {"blob": "<sha256>"} a file kept beside
// the document, like the other documents of a snapshot.
//
// A backup file is not trusted: names must pass the checks of package
// extension and must belong to their module, values must decode exactly, and
// names only reach SQL after they matched a column of an existing table.

type backupModule struct {
	Module  string         `json:"module"`
	Version int            `json:"version"`
	Tracked []trackedTable `json:"tracked,omitempty"`
	Tables  []backupTable  `json:"tables"`
}

type backupTable struct {
	Name    string              `json:"name"`
	Columns []string            `json:"columns"`
	Rows    [][]json.RawMessage `json:"rows"`
}

// Kinds of cells.
const (
	kindNull = 0
	kindInt  = 'i'
	kindReal = 'r'
	kindText = 't'
	kindBlob = 'b'
)

// cell is one value of a module table. A file carries its SHA-256 and its
// bytes or size, whatever is at hand.
type cell struct {
	Kind byte
	// Text is the integer or real in canonical form, or the text.
	Text string
	Sum  string
	Size int64
	Data []byte
}

func cellOf(typ string, v any) (cell, error) {
	switch typ {
	case "null":
		return cell{}, nil
	case "integer":
		if n, ok := v.(int64); ok {
			return cell{Kind: kindInt, Text: strconv.FormatInt(n, 10)}, nil
		}
	case "real":
		if f, ok := v.(float64); ok {
			return cell{Kind: kindReal, Text: strconv.FormatFloat(f, 'g', -1, 64)}, nil
		}
	case "text":
		switch t := v.(type) {
		case string:
			return cell{Kind: kindText, Text: t}, nil
		case []byte:
			return cell{Kind: kindText, Text: string(t)}, nil
		}
	case "blob":
		if n, ok := v.(int64); ok {
			return cell{Kind: kindBlob, Size: n}, nil
		}
	}
	return cell{}, fmt.Errorf("unexpected value of type %s", typ)
}

// arg is the value to bind when the cell is written.
func (c cell) arg(resolve func(string) ([]byte, error)) (any, error) {
	switch c.Kind {
	case kindNull:
		return nil, nil
	case kindInt:
		return strconv.ParseInt(c.Text, 10, 64)
	case kindReal:
		return strconv.ParseFloat(c.Text, 64)
	case kindText:
		return c.Text, nil
	case kindBlob:
		if c.Data != nil {
			return c.Data, nil
		}
		if c.Sum == "" {
			return []byte{}, nil
		}
		data, err := resolve(c.Sum)
		if err != nil {
			return nil, err
		}
		if sumOf(data) != c.Sum {
			return nil, errors.New("Ein Dokument der Sicherung ist beschädigt oder wurde verändert.")
		}
		return data, nil
	}
	return nil, errors.New("unknown cell")
}

var kindNames = map[byte]string{kindInt: "integer", kindReal: "real", kindText: "text", kindBlob: "blob"}

// rowSum is the content hash of a tracked row. It depends on the values and
// their column names only, not on the column order, and NULL columns do not
// count, so adding a nullable column leaves every hash as it was. Files count
// by their SHA-256, so parked rows hash without their files.
func rowSum(names []string, row []cell) string {
	entries := [][]string{}
	for i, c := range row {
		if c.Kind == kindNull {
			continue
		}
		value := c.Text
		if c.Kind == kindBlob {
			value = c.Sum
			if value == "" {
				value = sumOf(nil)
			}
		}
		entries = append(entries, []string{strings.ToLower(names[i]), kindNames[c.Kind], value})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i][0] < entries[j][0] })
	return sumOf([]byte(stateJSON(entries)))
}

// rowState describes a row for the change log.
func rowState(names []string, row []cell) string {
	state := map[string]any{}
	for i, c := range row {
		switch c.Kind {
		case kindInt:
			n, _ := strconv.ParseInt(c.Text, 10, 64)
			state[names[i]] = n
		case kindReal:
			f, _ := strconv.ParseFloat(c.Text, 64)
			if math.IsInf(f, 0) || math.IsNaN(f) {
				state[names[i]] = c.Text
			} else {
				state[names[i]] = f
			}
		case kindText:
			state[names[i]] = c.Text
		case kindBlob:
			sum := c.Sum
			if sum == "" {
				sum = sumOf(nil)
			}
			state[names[i]] = map[string]string{"sha256": sum}
		}
	}
	return stateJSON(state)
}

// encodeCell writes a cell for a backup; blob is the reference of a file kept
// beside the document, or "" to put the file inline.
func encodeCell(c cell, blob string) json.RawMessage {
	var v any
	switch c.Kind {
	case kindNull:
		v = nil
	case kindInt:
		v = map[string]string{"i": c.Text}
	case kindReal:
		v = map[string]string{"r": c.Text}
	case kindText:
		if utf8.ValidString(c.Text) {
			v = c.Text
		} else {
			v = map[string]string{"t": base64.StdEncoding.EncodeToString([]byte(c.Text))}
		}
	case kindBlob:
		if blob != "" {
			v = map[string]string{"blob": blob}
		} else {
			v = map[string]string{"b": base64.StdEncoding.EncodeToString(c.Data)}
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

// decodeCell reads a cell of a backup and accepts nothing but the forms
// encodeCell writes.
func decodeCell(raw json.RawMessage) (cell, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return cell{}, nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return cell{}, err
		}
		return cell{Kind: kindText, Text: s}, nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil || len(m) != 1 {
		return cell{}, errors.New("unknown value")
	}
	for k, v := range m {
		switch k {
		case "i":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || strconv.FormatInt(n, 10) != v {
				return cell{}, errors.New("invalid integer")
			}
			return cell{Kind: kindInt, Text: v}, nil
		case "r":
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) {
				return cell{}, errors.New("invalid real")
			}
			return cell{Kind: kindReal, Text: strconv.FormatFloat(f, 'g', -1, 64)}, nil
		case "t":
			data, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				return cell{}, errors.New("invalid text")
			}
			return cell{Kind: kindText, Text: string(data)}, nil
		case "b":
			data, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				return cell{}, errors.New("invalid file")
			}
			if data == nil {
				data = []byte{}
			}
			return cell{Kind: kindBlob, Data: data, Sum: sumOf(data), Size: int64(len(data))}, nil
		case "blob":
			if !validSum(v) {
				return cell{}, errors.New("invalid file reference")
			}
			return cell{Kind: kindBlob, Sum: v}, nil
		}
	}
	return cell{}, errors.New("unknown value")
}

func validSum(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// backupExtensions reads the data of every module, live or parked. A nil
// collector puts files inline.
func backupExtensions(q sqlRunner, c *blobCollector) ([]backupModule, error) {
	modules, err := readModules(q)
	if err != nil {
		return nil, err
	}
	var out []backupModule
	for _, m := range modules {
		b := backupModule{Module: m.Module, Version: m.Version, Tracked: m.Tracked}
		if m.Parked {
			tables, err := parkedTables(q, m.Module)
			if err != nil {
				return nil, err
			}
			for _, t := range tables {
				bt := backupTable{Name: t.Name, Columns: t.Columns}
				for _, row := range t.Rows {
					encoded := make([]json.RawMessage, len(row))
					for i, v := range row {
						if v.Kind == kindBlob && v.Data == nil && v.Sum != "" {
							source := sourceParked + m.Module + ":" + v.Sum
							if c != nil {
								var size int64
								if err = q.QueryRow(`SELECT length(data) FROM extension_blobs WHERE module=? AND sum=?`, m.Module, v.Sum).Scan(&size); err != nil {
									return nil, fmt.Errorf("%s: %w", source, err)
								}
								c.known[source] = v.Sum
								ref, err := c.reference(source, size)
								if err != nil {
									return nil, err
								}
								encoded[i] = encodeCell(v, ref)
								continue
							}
							if v.Data, err = parkedBlob(q, m.Module, v.Sum); err != nil {
								return nil, err
							}
						}
						encoded[i] = encodeCell(v, "")
					}
					bt.Rows = append(bt.Rows, encoded)
				}
				if len(bt.Rows) > 0 {
					b.Tables = append(b.Tables, bt)
				}
			}
		} else {
			names, err := moduleTables(q, m.Module)
			if err != nil {
				return nil, err
			}
			for _, name := range names {
				columns, err := tableColumns(q, name)
				if err != nil {
					return nil, err
				}
				bt := backupTable{Name: name}
				for _, col := range columns {
					if !extension.ValidColumn(col.Name) {
						return nil, fmt.Errorf("%s: invalid column name %q", name, col.Name)
					}
					bt.Columns = append(bt.Columns, col.Name)
				}
				ids, rows, err := readRows(q, name, columns, "")
				if err != nil {
					return nil, err
				}
				for r, row := range rows {
					encoded := make([]json.RawMessage, len(row))
					for i, v := range row {
						if v.Kind == kindBlob && v.Size > 0 {
							source := sourceExtension + name + ":" + columns[i].Name + ":" + strconv.FormatInt(ids[r], 10)
							if c != nil {
								ref, err := c.reference(source, v.Size)
								if err != nil {
									return nil, err
								}
								encoded[i] = encodeCell(v, ref)
								continue
							}
							if v.Data, err = readCellBlob(q, name, columns[i].Name, ids[r]); err != nil {
								return nil, err
							}
						}
						if v.Kind == kindBlob && v.Data == nil {
							v.Data = []byte{}
						}
						encoded[i] = encodeCell(v, "")
					}
					bt.Rows = append(bt.Rows, encoded)
				}
				if len(bt.Rows) > 0 {
					b.Tables = append(b.Tables, bt)
				}
			}
		}
		if len(b.Tables) > 0 {
			out = append(out, b)
		}
	}
	return out, nil
}

// readExtensionBlob reads a file of a live module table for a snapshot.
func readExtensionBlob(q sqlRunner, source string) ([]byte, error) {
	parts := strings.Split(source, ":")
	if len(parts) != 3 {
		return nil, errors.New("Unbekannte Dokumentquelle.")
	}
	table, name := parts[0], parts[1]
	rowid, err := strconv.ParseInt(parts[2], 10, 64)
	if _, _, ok := extension.SplitTable(table); !ok || err != nil {
		return nil, errors.New("Unbekannte Dokumentquelle.")
	}
	columns, err := tableColumns(q, table)
	if err != nil {
		return nil, err
	}
	for _, c := range columns {
		if c.Name == name && extension.ValidColumn(c.Name) {
			return readCellBlob(q, table, c.Name, rowid)
		}
	}
	return nil, errors.New("Unbekannte Dokumentquelle.")
}

// moduleData is the checked data of one module from a backup.
type moduleData struct {
	State  moduleState
	Tables []moduleTable
}

// parseModules checks the module data of a backup before anything changes.
func (s *Store) parseModules(list []backupModule) ([]moduleData, error) {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("Die Sicherung enthält ungültige Daten eines Moduls: "+format, args...)
	}
	seen := map[string]bool{}
	var out []moduleData
	for _, b := range list {
		if !extension.ValidID(b.Module) || seen[b.Module] {
			return nil, bad("Kennung %q", b.Module)
		}
		seen[b.Module] = true
		if b.Version < 1 || b.Version > 1_000_000 {
			return nil, bad("Stand %d von „%s“", b.Version, b.Module)
		}
		if e, ok := s.ext.find(b.Module); ok && b.Version > e.Version() {
			return nil, newerError(b.Module, b.Version, e.Version())
		}
		m := moduleData{State: moduleState{Module: b.Module, Version: b.Version}}
		tracked := map[string]string{}
		for _, t := range b.Tracked {
			id, _, ok := extension.SplitTable(t.Table)
			if !ok || id != b.Module || !extension.ValidColumn(t.Key) || tracked[t.Table] != "" {
				return nil, bad("Tabelle %q", t.Table)
			}
			tracked[t.Table] = t.Key
			m.State.Tracked = append(m.State.Tracked, t)
		}
		tables := map[string]bool{}
		for _, bt := range b.Tables {
			id, _, ok := extension.SplitTable(bt.Name)
			if !ok || id != b.Module || tables[bt.Name] {
				return nil, bad("Tabelle %q", bt.Name)
			}
			tables[bt.Name] = true
			if len(bt.Columns) == 0 || len(bt.Columns) > 2000 {
				return nil, bad("Spalten von %s", bt.Name)
			}
			columns := map[string]int{}
			for i, c := range bt.Columns {
				lower := strings.ToLower(c)
				if _, dup := columns[lower]; dup || !extension.ValidColumn(c) {
					return nil, bad("Spalte %q in %s", c, bt.Name)
				}
				columns[lower] = i
			}
			key := -1
			if k := tracked[bt.Name]; k != "" {
				i, ok := columns[strings.ToLower(k)]
				if !ok {
					return nil, bad("Schlüssel von %s", bt.Name)
				}
				key = i
			}
			t := moduleTable{Name: bt.Name, Columns: bt.Columns}
			keys := map[string]bool{}
			for _, raw := range bt.Rows {
				if len(raw) != len(bt.Columns) {
					return nil, bad("Zeile in %s", bt.Name)
				}
				row := make([]cell, len(raw))
				for i, v := range raw {
					c, err := decodeCell(v)
					if err != nil {
						return nil, bad("Wert in %s.%s: %v", bt.Name, bt.Columns[i], err)
					}
					row[i] = c
				}
				if key >= 0 {
					k := row[key]
					if k.Kind == kindNull || k.Kind == kindBlob || keys[k.Text] {
						return nil, bad("Schlüssel in %s", bt.Name)
					}
					keys[k.Text] = true
				}
				t.Rows = append(t.Rows, row)
			}
			m.Tables = append(m.Tables, t)
		}
		out = append(out, m)
	}
	return out, nil
}

// clearModules removes the data of every module before a restore replaces it.
// It runs before the core tables are emptied, which module tables may refer
// to. When modules are involved, foreign keys are checked at the end of the
// restore, since module tables may refer to each other.
func (s *Store) clearModules(tx sqlRunner, incoming bool) error {
	modules, err := readModules(tx)
	if err != nil {
		return err
	}
	if len(modules) == 0 && !incoming && len(s.Extensions()) == 0 {
		return nil
	}
	if _, err = tx.Exec(`PRAGMA defer_foreign_keys=ON`); err != nil {
		return err
	}
	for _, m := range modules {
		if !m.Parked {
			if err = dropModule(tx, m.Module); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec(`DELETE FROM extension_parked; DELETE FROM extension_blobs; DELETE FROM schema_versions;`)
	return err
}

// restoreModules loads the module data of a backup. A registered module gets
// its tables back, even from an older schema version; the data of any other
// module is parked until a program with that module opens the database.
func (s *Store) restoreModules(tx *sql.Tx, modules []moduleData, open BlobOpener) error {
	resolve := func(sum string) ([]byte, error) { return openBlob(open, sum) }
	byID := map[string]moduleData{}
	for _, m := range modules {
		byID[m.State.Module] = m
	}
	if s.ext != nil {
		for _, e := range s.ext.list {
			m := byID[e.ID]
			delete(byID, e.ID)
			if err := rebuildModule(tx, e, m.State.Version, m.Tables, resolve); err != nil {
				return err
			}
			tracked, err := trackedTables(tx, e, m.State.Tracked)
			if err != nil {
				return err
			}
			if err = writeModule(tx, moduleState{Module: e.ID, Version: e.Version(), Tracked: tracked}); err != nil {
				return err
			}
		}
	}
	for _, m := range modules {
		if _, ok := byID[m.State.Module]; ok {
			if err := park(tx, m, resolve); err != nil {
				return err
			}
		}
	}
	return nil
}

// park keeps the rows of a module this program does not know. Files go to
// extension_blobs once each; the rows refer to them by SHA-256.
func park(q sqlRunner, m moduleData, resolve func(string) ([]byte, error)) error {
	for _, t := range m.Tables {
		for r, row := range t.Rows {
			values := map[string]json.RawMessage{}
			for i, c := range row {
				if c.Kind == kindBlob && (c.Data == nil || len(c.Data) > 0) && c.Sum != "" {
					data, err := c.arg(resolve)
					if err != nil {
						return err
					}
					if _, err = q.Exec(`INSERT OR IGNORE INTO extension_blobs(module,sum,data) VALUES(?,?,?)`, m.State.Module, c.Sum, data); err != nil {
						return err
					}
					values[t.Columns[i]] = encodeCell(c, c.Sum)
					continue
				}
				values[t.Columns[i]] = encodeCell(c, "")
			}
			raw, err := json.Marshal(values)
			if err != nil {
				return err
			}
			if _, err = q.Exec(`INSERT INTO extension_parked(module,table_name,row,data) VALUES(?,?,?,?)`, m.State.Module, t.Name, r, string(raw)); err != nil {
				return err
			}
		}
	}
	state := m.State
	state.Parked = true
	return writeModule(q, state)
}

// parkedTables reads the parked rows of a module; files stay references.
func parkedTables(q sqlRunner, id string) ([]moduleTable, error) {
	rows, err := q.Query(`SELECT table_name,data FROM extension_parked WHERE module=? ORDER BY table_name,row`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []moduleTable
	for rows.Next() {
		var name, raw string
		if err = rows.Scan(&name, &raw); err != nil {
			return nil, err
		}
		if owner, _, ok := extension.SplitTable(name); !ok || owner != id {
			return nil, fmt.Errorf("parked data of %s: invalid table %q", id, name)
		}
		var values map[string]json.RawMessage
		if err = json.Unmarshal([]byte(raw), &values); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			columns := make([]string, 0, len(values))
			for c := range values {
				if !extension.ValidColumn(c) {
					return nil, fmt.Errorf("parked data of %s: invalid column %q", name, c)
				}
				columns = append(columns, c)
			}
			sort.Strings(columns)
			out = append(out, moduleTable{Name: name, Columns: columns})
		}
		t := &out[len(out)-1]
		if len(values) != len(t.Columns) {
			return nil, fmt.Errorf("parked data of %s: rows differ in their columns", name)
		}
		row := make([]cell, len(t.Columns))
		for i, c := range t.Columns {
			v, ok := values[c]
			if !ok {
				return nil, fmt.Errorf("parked data of %s: rows differ in their columns", name)
			}
			if row[i], err = decodeCell(v); err != nil {
				return nil, fmt.Errorf("parked data of %s.%s: %w", name, c, err)
			}
		}
		t.Rows = append(t.Rows, row)
	}
	return out, rows.Err()
}

func parkedBlob(q sqlRunner, id, sum string) ([]byte, error) {
	var data []byte
	if err := q.QueryRow(`SELECT data FROM extension_blobs WHERE module=? AND sum=?`, id, sum).Scan(&data); err != nil {
		return nil, fmt.Errorf("Eine Datei des Moduls „%s“ fehlt: %w", id, err)
	}
	if sumOf(data) != sum {
		return nil, fmt.Errorf("Eine Datei des Moduls „%s“ ist beschädigt.", id)
	}
	return data, nil
}

func unpark(q sqlRunner, id string) error {
	if _, err := q.Exec(`DELETE FROM extension_parked WHERE module=?`, id); err != nil {
		return err
	}
	_, err := q.Exec(`DELETE FROM extension_blobs WHERE module=?`, id)
	return err
}

// verifyParkedBlobs checks the files of parked module data against their hashes.
func verifyParkedBlobs(q sqlRunner) (int, []AuditProblem, error) {
	rows, err := q.Query(`SELECT module,sum,data FROM extension_blobs ORDER BY module,sum`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	count, problems := 0, []AuditProblem{}
	for rows.Next() {
		var module, sum string
		var data []byte
		if err = rows.Scan(&module, &sum, &data); err != nil {
			return 0, nil, err
		}
		count++
		if sumOf(data) != sum {
			problems = append(problems, AuditProblem{ProblemFile, "ext:" + module, sum, fmt.Sprintf("Datei des Moduls „%s“", module), "Die Datei weicht von ihrer Prüfsumme ab."})
		}
	}
	return count, problems, rows.Err()
}
