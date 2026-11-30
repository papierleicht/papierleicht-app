package extension

import (
	"database/sql"
	"strings"
	"testing"

	"papierleicht.de/core/gdpdu"
)

func TestNamesSplitIntoModuleAndObject(t *testing.T) {
	for table, want := range map[string][2]string{
		"ext_notes_note":                        {"notes", "note"},
		"ext_notes_note_day":                    {"notes", "note_day"},
		"ext_a1_x":                              {"a1", "x"},
		"ext_notes_":                            {},
		"ext_Notes_note":                        {},
		"ext_notes_note;DROP":                   {},
		"notes_note":                            {},
		`ext_notes_note" --`:                    {},
		"ext_notes_" + string(make([]byte, 49)): {},
	} {
		id, name, ok := SplitTable(table)
		if ok != (want[0] != "") || id != want[0] || name != want[1] {
			t.Errorf("%q: %q %q %v", table, id, name, ok)
		}
	}
	if id, object, ok := SplitKind(ObjectKind("notes", "note")); !ok || id != "notes" || object != "note" {
		t.Error("kind does not split")
	}
	if _, _, ok := SplitKind("invoice"); ok {
		t.Error("core kind taken for a module")
	}
}

func TestADescriptionIsCheckedBeforeUse(t *testing.T) {
	up := func(*sql.Tx) error { return nil }
	good := Extension{ID: "notes", Migrations: []Migration{{1, up}, {2, up}}, Tracked: []string{"note"}}
	if err := good.Validate(); err != nil || good.Version() != 2 {
		t.Fatalf("%v %d", err, good.Version())
	}
	for name, e := range map[string]Extension{
		"no migrations":    {ID: "notes"},
		"gap":              {ID: "notes", Migrations: []Migration{{1, up}, {3, up}}},
		"missing func":     {ID: "notes", Migrations: []Migration{{1, nil}}},
		"tracked twice":    {ID: "notes", Migrations: []Migration{{1, up}}, Tracked: []string{"note", "note"}},
		"tracked name":     {ID: "notes", Migrations: []Migration{{1, up}}, Tracked: []string{"Note"}},
		"audit column":     {ID: "notes", Migrations: []Migration{{1, up}}, AuditTables: []AuditTable{{Table: "note", Name: "N", Columns: []AuditColumn{{Source: "a b"}}}}},
		"audit date":       {ID: "notes", Migrations: []Migration{{1, up}}, AuditTables: []AuditTable{{Table: "note", Name: "N", DateColumn: "x;", Columns: []AuditColumn{{Source: "id"}}}}},
		"underscore in ID": {ID: "no_tes", Migrations: []Migration{{1, up}}},
	} {
		if err := e.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestModulesFollowTheModulesTheyRequire(t *testing.T) {
	up := func(*sql.Tx) error { return nil }
	m := func(id string, requires ...string) Extension {
		return Extension{ID: id, Requires: requires, Migrations: []Migration{{1, up}}}
	}
	ordered, err := Order([]Extension{m("cc", "bb"), m("aa"), m("bb", "aa"), m("dd")})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range ordered {
		ids = append(ids, e.ID)
	}
	if strings.Join(ids, " ") != "aa bb cc dd" {
		t.Fatalf("order %v", ids)
	}
	if _, err = Order([]Extension{m("aa", "bb")}); err == nil {
		t.Fatal("missing module accepted")
	}
	if _, err = Order([]Extension{m("aa", "cc"), m("bb", "aa"), m("cc", "bb")}); err == nil || !strings.Contains(err.Error(), "require each other") {
		t.Fatalf("circle: %v", err)
	}
	for name, e := range map[string]Extension{
		"itself":   m("aa", "aa"),
		"twice":    m("aa", "bb", "bb"),
		"bad name": m("aa", "B_b"),
	} {
		if err := e.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if m("aa").Title() != "aa" || (Extension{ID: "aa", Name: "Notizen"}).Title() != "Notizen" {
		t.Fatal("title")
	}
}

func TestAComputedAuditTableNamesNoSourceColumns(t *testing.T) {
	up := func(*sql.Tx) error { return nil }
	rows := func(Querier, string, string) ([][]string, error) { return nil, nil }
	good := Extension{ID: "aa", Migrations: []Migration{{1, up}}, AuditTables: []AuditTable{{Table: "sum", Name: "Summen", Columns: []AuditColumn{{Column: gdpdu.Column{Name: "Summe"}}}, Rows: rows}}}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	withSource := good
	withSource.AuditTables = []AuditTable{{Table: "sum", Name: "Summen", Columns: []AuditColumn{{Source: "x", Column: gdpdu.Column{Name: "Summe"}}}, Rows: rows}}
	withDate := good
	withDate.AuditTables = []AuditTable{{Table: "sum", Name: "Summen", DateColumn: "day", Columns: []AuditColumn{{Column: gdpdu.Column{Name: "Summe"}}}, Rows: rows}}
	for name, e := range map[string]Extension{"source": withSource, "date column": withDate} {
		if err := e.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
