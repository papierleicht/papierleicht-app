package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"papierleicht.de/core/extension"
)

// Modules (see package extension) keep their data in tables of their own in
// this database. schema_versions records each module's schema version and the
// tables the change log follows. A module this program does not know keeps
// its tables untouched. When a restore brings data of an unknown module, the
// rows wait in extension_parked, with their files in extension_blobs, until a
// program with the module opens the database and moves them into its tables.

const extensionTables = `
CREATE TABLE IF NOT EXISTS schema_versions (module TEXT PRIMARY KEY, version INTEGER NOT NULL, tracked TEXT NOT NULL DEFAULT '[]', parked INTEGER NOT NULL DEFAULT 0, at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS extension_parked (module TEXT NOT NULL, table_name TEXT NOT NULL, row INTEGER NOT NULL, data TEXT NOT NULL, PRIMARY KEY(table_name,row));
CREATE TABLE IF NOT EXISTS extension_blobs (module TEXT NOT NULL, sum TEXT NOT NULL, data BLOB NOT NULL, PRIMARY KEY(module,sum));`

// Sources of module files in a snapshot: "ext:<table>:<column>:<rowid>" for a
// live table, "extblob:<module>:<sum>" for parked data.
const (
	sourceExtension = "ext:"
	sourceParked    = "extblob:"
)

// registry holds the modules this program brings, each after the modules it
// requires. Views from As share it.
type registry struct {
	list []extension.Extension
	// rules are the checks of the service that store.Core applies.
	rules Rules
}

func newRegistry(list []extension.Extension) (*registry, error) {
	seen := map[string]bool{}
	for _, e := range list {
		if err := e.Validate(); err != nil {
			return nil, err
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("extension %s: registered twice", e.ID)
		}
		seen[e.ID] = true
	}
	ordered, err := extension.Order(list)
	if err != nil {
		return nil, err
	}
	return &registry{list: ordered}, nil
}

// requires reports whether module id may change the tables of module other:
// its own and those of the modules it requires, directly or not.
func (r *registry) requires(id, other string) bool {
	if id == other {
		return true
	}
	e, ok := r.find(id)
	if !ok {
		return false
	}
	for _, dep := range e.Requires {
		if r.requires(dep, other) {
			return true
		}
	}
	return false
}

func (r *registry) find(id string) (extension.Extension, bool) {
	if r == nil {
		return extension.Extension{}, false
	}
	for _, e := range r.list {
		if e.ID == id {
			return e, true
		}
	}
	return extension.Extension{}, false
}

// Extensions lists the modules this program brings, each after the modules
// it requires and otherwise in the order given to Open.
func (s *Store) Extensions() []extension.Extension {
	if s.ext == nil {
		return nil
	}
	return append([]extension.Extension(nil), s.ext.list...)
}

// trackedTable is a table whose rows the change log follows, with its key.
type trackedTable struct {
	Table string `json:"table"`
	Key   string `json:"key"`
}

// moduleState is a row of schema_versions.
type moduleState struct {
	Module  string
	Version int
	Tracked []trackedTable
	// Parked: the tables do not exist here; the rows wait in extension_parked.
	Parked bool
}

func readModules(q sqlRunner) ([]moduleState, error) {
	rows, err := q.Query(`SELECT module,version,tracked,parked FROM schema_versions ORDER BY module`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []moduleState
	for rows.Next() {
		var m moduleState
		var tracked string
		if err = rows.Scan(&m.Module, &m.Version, &tracked, &m.Parked); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(tracked), &m.Tracked); err != nil {
			return nil, fmt.Errorf("schema_versions %s: %w", m.Module, err)
		}
		// The row is data like any other; never trust its names in SQL.
		if !extension.ValidID(m.Module) {
			return nil, fmt.Errorf("schema_versions: invalid module %q", m.Module)
		}
		for _, t := range m.Tracked {
			if id, _, ok := extension.SplitTable(t.Table); !ok || id != m.Module || !extension.ValidColumn(t.Key) {
				return nil, fmt.Errorf("schema_versions %s: invalid tracked table %q", m.Module, t.Table)
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func readModule(q sqlRunner, id string) (moduleState, bool, error) {
	all, err := readModules(q)
	if err != nil {
		return moduleState{}, false, err
	}
	for _, m := range all {
		if m.Module == id {
			return m, true, nil
		}
	}
	return moduleState{}, false, nil
}

func writeModule(q sqlRunner, m moduleState) error {
	if m.Tracked == nil {
		m.Tracked = []trackedTable{}
	}
	raw, err := json.Marshal(m.Tracked)
	if err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO schema_versions(module,version,tracked,parked,at) VALUES(?,?,?,?,?) ON CONFLICT(module) DO UPDATE SET version=excluded.version,tracked=excluded.tracked,parked=excluded.parked,at=excluded.at`,
		m.Module, m.Version, string(raw), m.Parked, now())
	return err
}

// quote writes a checked identifier for SQL. Callers only pass names that
// passed extension.SplitTable or extension.ValidColumn.
func quote(name string) string { return `"` + name + `"` }

// schemaObject is an entry of sqlite_master.
type schemaObject struct {
	Type, Name, Table, SQL string
}

func schemaObjects(q sqlRunner) (map[string]schemaObject, error) {
	rows, err := q.Query(`SELECT type,name,tbl_name,COALESCE(sql,'') FROM sqlite_master`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]schemaObject{}
	for rows.Next() {
		var o schemaObject
		if err = rows.Scan(&o.Type, &o.Name, &o.Table, &o.SQL); err != nil {
			return nil, err
		}
		out[o.Name] = o
	}
	return out, rows.Err()
}

// owns reports whether a schema object belongs to module id.
func owns(id string, o schemaObject) bool {
	owner, _, ok := extension.SplitTable(o.Table)
	if !ok || owner != id {
		return false
	}
	if strings.HasPrefix(o.Name, "sqlite_autoindex_") {
		return true
	}
	owner, _, ok = extension.SplitTable(o.Name)
	return ok && owner == id
}

// checkSchema accepts a migration only if it created, changed or removed
// nothing but objects of its own module, and if its tables can be read and
// backed up by the generic code below.
func checkSchema(q sqlRunner, id string, before, after map[string]schemaObject) error {
	internal := func(name string) bool {
		return name == "sqlite_sequence" || strings.HasPrefix(name, "sqlite_stat")
	}
	for name, o := range after {
		if old, existed := before[name]; existed && old == o || internal(name) {
			continue
		}
		if !owns(id, o) {
			return fmt.Errorf("extension %s: a migration created or changed %s %q; module objects must be named %s… and belong to its own tables", id, o.Type, name, extension.Prefix(id))
		}
		if o.Type != "table" {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(o.SQL)), "CREATE VIRTUAL") {
			return fmt.Errorf("extension %s: virtual table %s is not supported", id, name)
		}
		var withoutRowid bool
		if err := q.QueryRow(`SELECT wr FROM pragma_table_list WHERE name=?`, name).Scan(&withoutRowid); err != nil {
			return err
		}
		if withoutRowid {
			return fmt.Errorf("extension %s: table %s must not be WITHOUT ROWID", id, name)
		}
		columns, err := tableColumns(q, name)
		if err != nil {
			return err
		}
		for _, c := range columns {
			lower := strings.ToLower(c.Name)
			if !extension.ValidColumn(c.Name) || lower == "rowid" || lower == "oid" || lower == "_rowid_" {
				return fmt.Errorf("extension %s: table %s: column name %q is not allowed", id, name, c.Name)
			}
		}
	}
	for name, o := range before {
		if _, kept := after[name]; !kept && !internal(name) && !owns(id, o) {
			return fmt.Errorf("extension %s: a migration removed %s %q", id, o.Type, name)
		}
	}
	return nil
}

// runMigrations brings module e from schema version from to version to.
func runMigrations(tx *sql.Tx, e extension.Extension, from, to int) error {
	for v := from + 1; v <= to; v++ {
		before, err := schemaObjects(tx)
		if err != nil {
			return err
		}
		if err = e.Migrations[v-1].Up(tx); err != nil {
			return fmt.Errorf("extension %s: migration %d: %w", e.ID, v, err)
		}
		after, err := schemaObjects(tx)
		if err != nil {
			return err
		}
		if err = checkSchema(tx, e.ID, before, after); err != nil {
			return err
		}
	}
	return nil
}

// moduleTables lists the tables of module id, sorted.
func moduleTables(q sqlRunner, id string) ([]string, error) {
	objects, err := schemaObjects(q)
	if err != nil {
		return nil, err
	}
	var out []string
	for name, o := range objects {
		if o.Type == "table" && owns(id, o) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// dropModule removes the schema of module id; its indexes and triggers go
// with its tables.
func dropModule(q sqlRunner, id string) error {
	objects, err := schemaObjects(q)
	if err != nil {
		return err
	}
	var names []string
	for name, o := range objects {
		if (o.Type == "table" || o.Type == "view") && owns(id, o) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		kind := "TABLE"
		if objects[name].Type == "view" {
			kind = "VIEW"
		}
		if _, err = q.Exec("DROP " + kind + " IF EXISTS " + quote(name)); err != nil {
			return err
		}
	}
	return nil
}

// trackedTables checks the tracked tables of e after its migrations and adds
// them to those already tracked.
func trackedTables(q sqlRunner, e extension.Extension, stored []trackedTable) ([]trackedTable, error) {
	out := append([]trackedTable(nil), stored...)
	known := map[string]bool{}
	for _, t := range out {
		known[t.Table] = true
	}
	for _, name := range e.Tracked {
		table := extension.TableName(e.ID, name)
		key, err := primaryKey(q, table)
		if err != nil {
			return nil, err
		}
		if known[table] {
			for i := range out {
				if out[i].Table == table {
					out[i].Key = key
				}
			}
			continue
		}
		out = append(out, trackedTable{Table: table, Key: key})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Table < out[j].Table })
	return out, nil
}

func primaryKey(q sqlRunner, table string) (string, error) {
	columns, err := tableColumns(q, table)
	if err != nil {
		return "", err
	}
	if len(columns) == 0 {
		return "", fmt.Errorf("tracked table %s does not exist", table)
	}
	key := ""
	for _, c := range columns {
		if c.PK > 0 {
			if key != "" {
				return "", fmt.Errorf("tracked table %s needs a primary key of one column", table)
			}
			key = c.Name
		}
	}
	if key == "" {
		return "", fmt.Errorf("tracked table %s needs a primary key of one column", table)
	}
	return key, nil
}

// openExtensions brings every registered module to its schema version: new
// modules get their tables, older ones their remaining migrations, and parked
// data moves into the tables.
func (s *Store) openExtensions() error {
	for _, e := range s.ext.list {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if err = s.openExtension(tx, e); err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			if errors.Is(err, extension.ErrNewer) {
				return err
			}
			return fmt.Errorf("Das Modul „%s“ ließ sich nicht einrichten: %w", e.ID, err)
		}
	}
	return nil
}

// newerData is extension.ErrNewer with a message for the user.
type newerData string

func (e newerData) Error() string        { return string(e) }
func (e newerData) Is(target error) bool { return target == extension.ErrNewer }

func newerError(id string, have, know int) error {
	return newerData(fmt.Sprintf("Die Daten des Moduls „%s“ stammen aus einer neueren Programmversion (Stand %d, dieses Programm kennt Stand %d). Aktualisiere das Programm.", id, have, know))
}

func (s *Store) openExtension(tx *sql.Tx, e extension.Extension) error {
	if _, err := tx.Exec(`PRAGMA defer_foreign_keys=ON`); err != nil {
		return err
	}
	m, found, err := readModule(tx, e.ID)
	if err != nil {
		return err
	}
	target, changed := e.Version(), false
	switch {
	case !found:
		m = moduleState{Module: e.ID}
		if err = runMigrations(tx, e, 0, target); err != nil {
			return err
		}
	case m.Version > target:
		return newerError(e.ID, m.Version, target)
	case m.Parked:
		tables, err := parkedTables(tx, e.ID)
		if err != nil {
			return err
		}
		resolve := func(sum string) ([]byte, error) { return parkedBlob(tx, e.ID, sum) }
		if err = rebuildModule(tx, e, m.Version, tables, resolve); err != nil {
			return err
		}
		if err = unpark(tx, e.ID); err != nil {
			return err
		}
		changed = true
	case m.Version < target:
		if err = runMigrations(tx, e, m.Version, target); err != nil {
			return err
		}
		changed = true
	}
	if m.Tracked, err = trackedTables(tx, e, m.Tracked); err != nil {
		return err
	}
	m.Version, m.Parked = target, false
	if err = writeModule(tx, m); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	// A migration can change tracked rows; the log notes what it changed.
	reason := fmt.Sprintf("Modul „%s“ auf Stand %d gebracht", e.ID, target)
	return s.reconcileWhere(tx, AuditChanged, reason, func(object string) bool {
		id, _, ok := extension.SplitKind(object)
		return ok && id == e.ID
	})
}

// rebuildModule replaces the schema of e: migrations up to version, the rows,
// then the remaining migrations, so rows of an older version take the same
// path as a database that was never backed up.
func rebuildModule(tx *sql.Tx, e extension.Extension, version int, tables []moduleTable, resolve func(string) ([]byte, error)) error {
	if version > e.Version() {
		return newerError(e.ID, version, e.Version())
	}
	if err := dropModule(tx, e.ID); err != nil {
		return err
	}
	if err := runMigrations(tx, e, 0, version); err != nil {
		return err
	}
	for _, t := range tables {
		if err := insertRows(tx, t, resolve); err != nil {
			return err
		}
	}
	return runMigrations(tx, e, version, e.Version())
}

// moduleTable is the content of one module table, from a backup or parked.
type moduleTable struct {
	Name    string
	Columns []string
	Rows    [][]cell
}

// insertRows writes rows into an existing module table. The column names
// come from the table itself; the data only has to name them.
func insertRows(tx *sql.Tx, t moduleTable, resolve func(string) ([]byte, error)) error {
	columns, err := tableColumns(tx, t.Name)
	if err != nil {
		return err
	}
	if len(columns) == 0 {
		return fmt.Errorf("Die Sicherung enthält die Tabelle %s, die das Modul nicht kennt.", t.Name)
	}
	byName := map[string]string{}
	for _, c := range columns {
		byName[strings.ToLower(c.Name)] = c.Name
	}
	names := make([]string, len(t.Columns))
	marks := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		real, ok := byName[strings.ToLower(c)]
		if !ok || !extension.ValidColumn(real) {
			return fmt.Errorf("Die Sicherung enthält die Spalte %s.%s, die das Modul nicht kennt.", t.Name, c)
		}
		names[i], marks[i] = quote(real), "?"
	}
	query := "INSERT INTO " + quote(t.Name) + "(" + strings.Join(names, ",") + ") VALUES(" + strings.Join(marks, ",") + ")"
	for _, row := range t.Rows {
		args := make([]any, len(row))
		for i, c := range row {
			if args[i], err = c.arg(resolve); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(query, args...); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
	}
	return nil
}

// column is a column of a table as SQLite describes it.
type column struct {
	Name string
	PK   int
}

func tableColumns(q sqlRunner, table string) ([]column, error) {
	rows, err := q.Query(`SELECT name,pk FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []column
	for rows.Next() {
		var c column
		if err = rows.Scan(&c.Name, &c.PK); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// readRows reads a module table without loading its files: a blob cell only
// holds its size. where is a condition on checked identifiers, or "".
func readRows(q sqlRunner, table string, columns []column, where string, args ...any) ([]int64, [][]cell, error) {
	if _, _, ok := extension.SplitTable(table); !ok {
		return nil, nil, fmt.Errorf("invalid module table %q", table)
	}
	parts := []string{"rowid"}
	for _, c := range columns {
		if !extension.ValidColumn(c.Name) {
			return nil, nil, fmt.Errorf("%s: invalid column name %q", table, c.Name)
		}
		n := quote(c.Name)
		parts = append(parts, "typeof("+n+")", "CASE WHEN typeof("+n+")='blob' THEN length("+n+") ELSE +"+n+" END")
	}
	query := "SELECT " + strings.Join(parts, ",") + " FROM " + quote(table)
	if where != "" {
		query += " WHERE " + where
	}
	rows, err := q.Query(query+" ORDER BY rowid", args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ids []int64
	var out [][]cell
	for rows.Next() {
		var id int64
		types := make([]string, len(columns))
		values := make([]any, len(columns))
		targets := []any{&id}
		for i := range columns {
			targets = append(targets, &types[i], &values[i])
		}
		if err = rows.Scan(targets...); err != nil {
			return nil, nil, err
		}
		row := make([]cell, len(columns))
		for i := range columns {
			if row[i], err = cellOf(types[i], values[i]); err != nil {
				return nil, nil, fmt.Errorf("%s.%s: %w", table, columns[i].Name, err)
			}
		}
		ids, out = append(ids, id), append(out, row)
	}
	return ids, out, rows.Err()
}

func readCellBlob(q sqlRunner, table, column string, rowid int64) ([]byte, error) {
	if _, _, ok := extension.SplitTable(table); !ok || !extension.ValidColumn(column) {
		return nil, errors.New("Unbekannte Dokumentquelle.")
	}
	var data []byte
	err := q.QueryRow("SELECT "+quote(column)+" FROM "+quote(table)+" WHERE rowid=?", rowid).Scan(&data)
	return data, err
}

// hashBlobs fills in the SHA-256 of each file of the rows, one file at a time.
func hashBlobs(q sqlRunner, table string, columns []column, ids []int64, rows [][]cell) error {
	for r, row := range rows {
		for i := range row {
			if row[i].Kind != kindBlob || row[i].Sum != "" {
				continue
			}
			data, err := readCellBlob(q, table, columns[i].Name, ids[r])
			if err != nil {
				return err
			}
			row[i].Sum = sumOf(data)
		}
	}
	return nil
}

// extensionObjects lists the tracked rows of every module, live or parked,
// for the change log. It needs no module code.
func extensionObjects(q sqlRunner) ([]auditObject, error) {
	modules, err := readModules(q)
	if err != nil {
		return nil, err
	}
	var out []auditObject
	for _, m := range modules {
		var parked map[string]moduleTable
		if m.Parked {
			tables, err := parkedTables(q, m.Module)
			if err != nil {
				return nil, err
			}
			parked = map[string]moduleTable{}
			for _, t := range tables {
				parked[t.Name] = t
			}
		}
		for _, tracked := range m.Tracked {
			_, name, _ := extension.SplitTable(tracked.Table)
			var names []string
			var rows [][]cell
			if m.Parked {
				t := parked[tracked.Table]
				names, rows = t.Columns, t.Rows
			} else {
				columns, err := tableColumns(q, tracked.Table)
				if err != nil {
					return nil, err
				}
				if len(columns) == 0 {
					continue // the log notices the missing rows
				}
				ids, live, err := readRows(q, tracked.Table, columns, "")
				if err != nil {
					return nil, err
				}
				if err = hashBlobs(q, tracked.Table, columns, ids, live); err != nil {
					return nil, err
				}
				for _, c := range columns {
					names = append(names, c.Name)
				}
				rows = live
			}
			key := -1
			for i, n := range names {
				if strings.EqualFold(n, tracked.Key) {
					key = i
				}
			}
			if key < 0 && len(rows) > 0 {
				return nil, fmt.Errorf("%s: key column %s is missing", tracked.Table, tracked.Key)
			}
			for _, row := range rows {
				id := row[key].Text
				out = append(out, auditObject{extension.ObjectKind(m.Module, name), id, extensionLabel(m.Module, name, id), rowSum(names, row)})
			}
		}
	}
	return out, nil
}

func extensionLabel(module, object, id string) string {
	return fmt.Sprintf("Modul „%s“: %s %s", module, object, id)
}

// extensionTx is the transaction a module works in.
type extensionTx struct {
	sqlRunner
	tx *sql.Tx
	s  *Store
	id string
}

func (t *extensionTx) Log(c extension.Change) error {
	if !extension.ValidAction(c.Action) || !extension.ValidObject(c.Object) || c.ID == "" || strings.TrimSpace(c.Label) == "" {
		return fmt.Errorf("extension %s: a change-log entry needs an action, an object kind, an ID and a label", t.id)
	}
	owner := t.id
	if c.Module != "" {
		if !t.s.ext.requires(t.id, c.Module) {
			return fmt.Errorf("extension %s: may only log records of the modules it requires, not of %q", t.id, c.Module)
		}
		owner = c.Module
	}
	// The entry and the hash belong to the module that owns the table.
	e := AuditEntry{Action: c.Action, Object: extension.ObjectKind(owner, c.Object), ObjectID: c.ID, Label: c.Label, Reason: c.Reason, After: c.After}
	m, _, err := readModule(t, owner)
	if err != nil {
		return err
	}
	table := extension.TableName(owner, c.Object)
	for _, tracked := range m.Tracked {
		if tracked.Table != table {
			continue
		}
		columns, err := tableColumns(t, table)
		if err != nil {
			return err
		}
		ids, rows, err := readRows(t, table, columns, quote(tracked.Key)+"=?", c.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			e.Sum = auditGone
			break
		}
		if err = hashBlobs(t, table, columns, ids[:1], rows[:1]); err != nil {
			return err
		}
		names := make([]string, len(columns))
		for i, col := range columns {
			names[i] = col.Name
		}
		e.Sum = rowSum(names, rows[0])
		if e.After == "" {
			e.After = rowState(names, rows[0])
		}
	}
	err = t.QueryRow(`SELECT after_state FROM audit_log WHERE object=? AND object_id=? ORDER BY seq DESC LIMIT 1`, e.Object, e.ObjectID).Scan(&e.Before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return t.s.logChange(t, e)
}

func (t *extensionTx) Locked(createdAt string, dates ...string) (string, error) {
	rules, err := lockRules(t)
	if err != nil {
		return "", err
	}
	return lockedBy(rules, createdAt, dates...), nil
}

// ExtensionTx runs fn in one transaction for module id, the way the store
// runs its own changes: fn's change-log entries name the actor of this view.
// fn may change the tables of the module and of the modules it requires, and
// run the core's operations through Core; if any part fails, nothing stays.
func (s *Store) ExtensionTx(id string, fn func(extension.Tx) error) error {
	if _, ok := s.ext.find(id); !ok {
		return fmt.Errorf("extension %s is not registered", id)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(&extensionTx{sqlRunner: tx, tx: tx, s: s, id: id}); err != nil {
		return err
	}
	return tx.Commit()
}
