package notes_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func open(t *testing.T, path string, extensions ...extension.Extension) *store.Store {
	t.Helper()
	st, err := store.Open(path, extensions...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func fresh(t *testing.T, extensions ...extension.Extension) *store.Store {
	t.Helper()
	return open(t, filepath.Join(t.TempDir(), "test.db"), extensions...)
}

func save(t *testing.T, st *store.Store, n notes.Note) {
	t.Helper()
	if _, err := notes.Save(st, n); err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, st *store.Store) []notes.Note {
	t.Helper()
	out, err := notes.List(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func journal(t *testing.T, st *store.Store) []string {
	t.Helper()
	out, err := notes.Journal(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func verifyOK(t *testing.T, st *store.Store) store.AuditReport {
	t.Helper()
	report, err := st.VerifyAudit(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		t.Fatalf("log check failed: %+v", report.Problems)
	}
	return report
}

func issue(t *testing.T, st *store.Store, number string, edit func(*model.InvoiceDraft)) model.InvoiceDraft {
	t.Helper()
	d := model.NewDraft()
	d.Number, d.IssueDate = number, "2026-03-10"
	d.Customer.Name = "Kundin"
	if edit != nil {
		edit(&d)
	}
	saved, err := st.SaveInvoice(d, "119.00")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := st.Issue(saved.ID, saved, "119.00", func(model.InvoiceDraft) ([]byte, []byte, error) {
		return []byte("<xml/>"), []byte("%PDF-1.7 " + number), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return issued
}

// seed writes notes with and without files, an issued invoice and a payment.
func seed(t *testing.T, st *store.Store) {
	t.Helper()
	save(t, st, notes.Note{ID: "n1", Day: "2026-03-10", Text: "Anruf wegen Lieferung", File: bytes.Repeat([]byte("Anhang "), 20000)})
	save(t, st, notes.Note{ID: "n2", Day: "2026-03-11", Text: "Ohne Datei"})
	save(t, st, notes.Note{ID: "n3", Day: "2026-03-12", Text: "Leere Datei", File: []byte{}})
	save(t, st, notes.Note{ID: "n1", Day: "2026-03-10", Text: "Anruf wegen Lieferung, erledigt", File: bytes.Repeat([]byte("Anhang "), 20000)})
	d := issue(t, st, "RE-1", func(d *model.InvoiceDraft) { d.PaymentMeansCode = extension.MeansCash })
	if err := st.SetPaid(d.ID, true); err != nil {
		t.Fatal(err)
	}
}

// snapshot copies a state the way the backups do: a document plus its files.
func snapshot(t *testing.T, st *store.Store) ([]byte, map[string][]byte) {
	t.Helper()
	snap, err := st.ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, b := range snap.Blobs {
		data, err := st.ReadBlob(b)
		if err != nil {
			t.Fatal(err)
		}
		files[b.Sum] = data
	}
	return snap.Document, files
}

func opener(files map[string][]byte) store.BlobOpener {
	return func(sum string) ([]byte, error) {
		data, ok := files[sum]
		if !ok {
			return nil, errors.New("missing file")
		}
		return data, nil
	}
}

func restore(t *testing.T, st *store.Store, doc []byte, files map[string][]byte) {
	t.Helper()
	if err := st.RestoreSnapshot(doc, opener(files), store.BackupEvent{Kind: store.BackupEventRestore, OK: true, Summary: "Test"}); err != nil {
		t.Fatal(err)
	}
}

func schemaOf(t *testing.T, st *store.Store) []string {
	t.Helper()
	rows, err := st.DB().Query(`SELECT type||' '||name||' '||COALESCE(sql,'') FROM sqlite_master ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err = rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func counted(t *testing.T, migrations *[2]int) extension.Extension {
	e := notes.New()
	e.Migrations = nil
	for i, m := range notes.Migrations {
		up := m.Up
		e.Migrations = append(e.Migrations, extension.Migration{Version: m.Version, Up: func(tx *sql.Tx) error {
			migrations[i]++
			return up(tx)
		}})
	}
	return e
}

func TestMigrationsRunExactlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	var runs [2]int
	first := counted(t, &runs)
	first.Migrations = first.Migrations[:1]
	st, err := store.Open(path, first)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	for range 2 {
		if st, err = store.Open(path, counted(t, &runs)); err != nil {
			t.Fatal(err)
		}
		st.Close()
	}
	if runs != [2]int{1, 1} {
		t.Fatalf("migrations ran %v times", runs)
	}
	st = open(t, path)
	var version int
	if err = st.DB().QueryRow(`SELECT version FROM schema_versions WHERE module='notes'`).Scan(&version); err != nil || version != 2 {
		t.Fatalf("version %d %v", version, err)
	}
}

func TestMigrationsKeepToTheirOwnNames(t *testing.T) {
	cases := map[string]string{
		"table without prefix":      `CREATE TABLE bad_x (id TEXT)`,
		"table of another module":   `CREATE TABLE ext_other_x (id TEXT)`,
		"index on a core table":     `CREATE INDEX ext_bad_number ON invoices(number)`,
		"trigger on a core table":   `CREATE TRIGGER ext_bad_t AFTER INSERT ON counters BEGIN SELECT 1; END`,
		"dropped core table":        `CREATE TABLE ext_bad_x (id TEXT); DROP TABLE counters`,
		"changed core table":        `ALTER TABLE counters ADD COLUMN extra TEXT`,
		"without rowid":             `CREATE TABLE ext_bad_x (id TEXT PRIMARY KEY) WITHOUT ROWID`,
		"quoted column name":        `CREATE TABLE ext_bad_x ("a b" TEXT)`,
		"rowid column":              `CREATE TABLE ext_bad_x (rowid TEXT)`,
		"name of a schema object":   `CREATE TABLE ext_bad_x (id TEXT); CREATE INDEX "ext_bad_x i" ON ext_bad_x(id)`,
		"virtual table":             `CREATE VIRTUAL TABLE ext_bad_x USING fts5(text)`,
		"tracked table without key": `CREATE TABLE ext_bad_note (text TEXT)`,
	}
	for name, statement := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.db")
			bad := extension.Extension{ID: "bad", Migrations: []extension.Migration{{Version: 1, Up: func(tx *sql.Tx) error {
				_, err := tx.Exec(statement)
				return err
			}}}}
			if name == "tracked table without key" {
				bad.Tracked = []string{"note"}
			}
			if st, err := store.Open(path, bad); err == nil {
				st.Close()
				t.Fatal("migration accepted")
			}
			st := open(t, path)
			var leftovers int
			if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name LIKE '%bad%' OR name LIKE 'ext_other%'`).Scan(&leftovers); err != nil || leftovers != 0 {
				t.Fatalf("leftovers %d %v", leftovers, err)
			}
			var columns int
			if err := st.DB().QueryRow(`SELECT COUNT(*) FROM pragma_table_info('counters')`).Scan(&columns); err != nil || columns != 2 {
				t.Fatalf("counters changed: %d %v", columns, err)
			}
			var modules int
			if err := st.DB().QueryRow(`SELECT COUNT(*) FROM schema_versions`).Scan(&modules); err != nil || modules != 0 {
				t.Fatalf("modules %d %v", modules, err)
			}
		})
	}
	for _, id := range []string{"", "a", "Notes", "no_tes", "1notes", "averyveryverylongid"} {
		if _, err := store.Open(filepath.Join(t.TempDir(), "test.db"), extension.Extension{ID: id, Migrations: notes.Migrations}); err == nil {
			t.Errorf("ID %q accepted", id)
		}
	}
	if _, err := store.Open(filepath.Join(t.TempDir(), "test.db"), notes.New(), notes.New()); err == nil {
		t.Error("module registered twice")
	}
}

func TestBackupAndRestoreWithTheModule(t *testing.T) {
	a := fresh(t, notes.New())
	seed(t, a)
	want, wantJournal := list(t, a), journal(t, a)
	if len(want) != 3 || len(wantJournal) != 2 {
		t.Fatalf("seed: %v %v", want, wantJournal)
	}
	doc, files := snapshot(t, a)
	var head struct {
		Version    int `json:"version"`
		Extensions []struct {
			Module string `json:"module"`
		} `json:"extensions"`
	}
	// Version 12, not 11: the seeded payment records its method as well.
	if err := json.Unmarshal(doc, &head); err != nil || head.Version != 12 || len(head.Extensions) != 1 {
		t.Fatalf("document %+v %v", head, err)
	}
	if !bytes.Contains(doc, []byte(`"blob"`)) || bytes.Contains(doc, []byte("QW5oYW5n")) {
		t.Fatal("the file of a note is not kept beside the document")
	}
	b := fresh(t, notes.New())
	save(t, b, notes.Note{ID: "other", Day: "2026-01-01", Text: "verschwindet"})
	restore(t, b, doc, files)
	if got := list(t, b); !reflect.DeepEqual(got, want) {
		t.Fatalf("notes %+v", got)
	}
	if got := journal(t, b); !reflect.DeepEqual(got, wantJournal) {
		t.Fatalf("journal %v", got)
	}
	verifyOK(t, b)

	inline, err := a.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	c := fresh(t, notes.New())
	if err = c.RestoreBackup(inline); err != nil {
		t.Fatal(err)
	}
	if got := list(t, c); !reflect.DeepEqual(got, want) {
		t.Fatalf("notes from the inline backup %+v", got)
	}
	verifyOK(t, c)
}

func TestAProgramWithoutTheModuleKeepsItsData(t *testing.T) {
	a := fresh(t, notes.New())
	seed(t, a)
	want, wantJournal := list(t, a), journal(t, a)
	doc, files := snapshot(t, a)

	// A program without the module restores, checks and backs up the data.
	path := filepath.Join(t.TempDir(), "without.db")
	without, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	restore(t, without, doc, files)
	verifyOK(t, without)
	again, againFiles := snapshot(t, without)
	inline, err := without.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	if len(againFiles) != len(files) {
		t.Fatalf("files %d, want %d", len(againFiles), len(files))
	}
	without.Close()

	// A program with the module gets everything back from that backup ...
	c := fresh(t, notes.New())
	restore(t, c, again, againFiles)
	if got := list(t, c); !reflect.DeepEqual(got, want) {
		t.Fatalf("notes %+v", got)
	}
	if got := journal(t, c); !reflect.DeepEqual(got, wantJournal) {
		t.Fatalf("journal %v", got)
	}
	verifyOK(t, c)
	d := fresh(t, notes.New())
	if err = d.RestoreBackup(inline); err != nil {
		t.Fatal(err)
	}
	if got := list(t, d); !reflect.DeepEqual(got, want) {
		t.Fatalf("notes from the inline backup %+v", got)
	}

	// ... and from the database the program without it left behind.
	reopened := open(t, path, notes.New())
	if got := list(t, reopened); !reflect.DeepEqual(got, want) {
		t.Fatalf("notes after opening %+v", got)
	}
	if got := journal(t, reopened); !reflect.DeepEqual(got, wantJournal) {
		t.Fatalf("journal after opening %v", got)
	}
	verifyOK(t, reopened)
	var parked int
	if err = reopened.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM extension_parked)+(SELECT COUNT(*) FROM extension_blobs)`).Scan(&parked); err != nil || parked != 0 {
		t.Fatalf("parked rows left: %d %v", parked, err)
	}
	// The same restored state, backed up again, matches the first backup.
	third, thirdFiles := snapshot(t, reopened)
	if !reflect.DeepEqual(moduleSection(t, third), moduleSection(t, doc)) || !reflect.DeepEqual(thirdFiles, files) {
		t.Fatalf("module data differs:\n%s\n%s", moduleSection(t, third), moduleSection(t, doc))
	}
}

func moduleSection(t *testing.T, doc []byte) string {
	t.Helper()
	var v struct {
		Extensions json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(doc, &v); err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, v.Extensions); err != nil {
		t.Fatal(err)
	}
	return compact.String()
}

func TestADatabaseOfTheModuleWorksInAProgramWithoutIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	a, err := store.Open(path, notes.New())
	if err != nil {
		t.Fatal(err)
	}
	seed(t, a)
	want := list(t, a)
	a.Close()
	without := open(t, path)
	verifyOK(t, without)
	// Its own work goes on and stays checkable.
	issue(t, without, "RE-2", nil)
	verifyOK(t, without)
	doc, files := snapshot(t, without)
	c := fresh(t, notes.New())
	restore(t, c, doc, files)
	if got := list(t, c); !reflect.DeepEqual(got, want) {
		t.Fatalf("notes %+v", got)
	}
	verifyOK(t, c)
}

func TestAnOlderBackupMeetsTheNewerSchema(t *testing.T) {
	old := fresh(t, notes.At(1))
	save(t, old, notes.Note{ID: "n1", Day: "2026-03-10", Text: "alt", File: []byte("Datei")})
	doc, files := snapshot(t, old)

	current := fresh(t, notes.New())
	restore(t, current, doc, files)
	got := list(t, current)
	if len(got) != 1 || got[0].Text != "alt" || string(got[0].File) != "Datei" {
		t.Fatalf("notes %+v", got)
	}
	var pinned int
	if err := current.DB().QueryRow(`SELECT pinned FROM ext_notes_note`).Scan(&pinned); err != nil || pinned != 0 {
		t.Fatalf("pinned %d %v", pinned, err)
	}
	verifyOK(t, current)

	// A program that knows only the older schema refuses newer data and keeps its own.
	newer, newerFiles := snapshot(t, current)
	older := fresh(t, notes.At(1))
	save(t, older, notes.Note{ID: "mine", Day: "2026-01-01", Text: "bleibt"})
	err := older.RestoreSnapshot(newer, opener(newerFiles), store.BackupEvent{Kind: store.BackupEventRestore, OK: true})
	if err == nil || !strings.Contains(err.Error(), "neueren Programmversion") {
		t.Fatalf("newer data accepted: %v", err)
	}
	if got := list(t, older); len(got) != 1 || got[0].ID != "mine" {
		t.Fatalf("own data changed: %+v", got)
	}
}

func TestOpeningNewerDataIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path, notes.New())
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err = store.Open(path, notes.At(1)); !errors.Is(err, extension.ErrNewer) {
		t.Fatalf("open: %v", err)
	}
}

func TestOpeningWithAnOlderModuleVersionMigratesAndLogs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path, notes.At(1))
	if err != nil {
		t.Fatal(err)
	}
	save(t, st, notes.Note{ID: "n1", Day: "2026-03-10", Text: "alt"})
	st.Close()
	st = open(t, path, notes.New())
	verifyOK(t, st)
	entries, err := st.AuditEntries(store.AuditFilter{Object: extension.ObjectKind(notes.ID, "note")})
	if err != nil || len(entries) != 2 || !strings.Contains(entries[0].Reason, "Stand 2") {
		t.Fatalf("entries %+v %v", entries, err)
	}
}

func TestTheLogChecksModuleDataWithAndWithoutTheModule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path, notes.New())
	if err != nil {
		t.Fatal(err)
	}
	anna := st.As("anna")
	save(t, anna, notes.Note{ID: "n1", Day: "2026-03-10", Text: "erst"})
	save(t, st, notes.Note{ID: "n1", Day: "2026-03-10", Text: "dann"})
	save(t, st, notes.Note{ID: "n2", Day: "2026-03-11", Text: "weg"})
	if err = notes.Delete(st, "n2", "doppelt"); err != nil {
		t.Fatal(err)
	}
	entries, err := st.AuditEntries(store.AuditFilter{Object: "ext:notes:note"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 || entries[3].Actor != "anna" || entries[3].Action != "created" || entries[0].Action != "deleted" || entries[0].Reason != "doppelt" || entries[0].Before == "" || entries[2].Before != entries[3].After {
		t.Fatalf("entries %+v", entries)
	}
	for _, e := range entries {
		if e.Sum == "" {
			t.Fatalf("entry without content hash: %+v", e)
		}
	}
	verifyOK(t, st)
	st.Close()
	for _, extensions := range [][]extension.Extension{nil, {notes.New()}} {
		st = open(t, path, extensions...)
		verifyOK(t, st)
		st.Close()
	}
	// An edit outside the program shows, with and without the module.
	st = open(t, path)
	if _, err = st.DB().Exec(`UPDATE ext_notes_note SET text='heimlich' WHERE id='n1'`); err != nil {
		t.Fatal(err)
	}
	if _, err = st.DB().Exec(`INSERT INTO ext_notes_note(id,day,text,created_at) VALUES('n9','2026-03-01','ohne Protokoll','2026-03-01')`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	for _, extensions := range [][]extension.Extension{nil, {notes.New()}} {
		st = open(t, path, extensions...)
		report, err := st.VerifyAudit(nil)
		if err != nil {
			t.Fatal(err)
		}
		messages := fmt.Sprint(report.Problems)
		if report.OK || !strings.Contains(messages, "weicht vom Protokoll ab") || !strings.Contains(messages, "fehlt ein Protokolleintrag") {
			t.Fatalf("problems %v", report.Problems)
		}
		st.Close()
	}
}

func TestAClosedPeriodProtectsNotes(t *testing.T) {
	st := fresh(t, notes.New())
	save(t, st, notes.Note{ID: "n1", Day: "2026-01-10", Text: "vorher"})
	if _, err := st.LockPeriod("", "2026-01-31"); err != nil {
		t.Fatal(err)
	}
	if _, err := notes.Save(st, notes.Note{ID: "n1", Day: "2026-01-10", Text: "nachher"}); err == nil || !strings.Contains(err.Error(), "festgeschrieben") {
		t.Fatalf("change in a closed period: %v", err)
	}
	if _, err := notes.Save(st, notes.Note{ID: "n1", Day: "2026-02-10", Text: "verschoben"}); err == nil {
		t.Fatal("moved out of a closed period")
	}
	if err := notes.Delete(st, "n1", "weg"); err == nil {
		t.Fatal("deleted in a closed period")
	}
	if got := list(t, st); len(got) != 1 || got[0].Text != "vorher" || got[0].Day != "2026-01-10" {
		t.Fatalf("notes %+v", got)
	}
	verifyOK(t, st)
}

func TestHooksFollowInvoicesAndPayments(t *testing.T) {
	st := fresh(t, notes.New())
	inv := issue(t, st, "RE-1", func(d *model.InvoiceDraft) { d.PaymentMeansCode = extension.MeansCash })
	if err := st.SetPaid(inv.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPaid(inv.ID, false); err != nil {
		t.Fatal(err)
	}
	credit := issue(t, st, "GS-1", func(d *model.InvoiceDraft) {
		d.Kind, d.CorrectsInvoiceID, d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate = "credit-note", inv.ID, "RE-1", "2026-03-10"
	})
	other := issue(t, st, "RE-2", nil)
	if _, _, err := st.DeleteIssuedInvoice(other.ID, "Tippfehler", func(model.InvoiceDraft, store.InvoiceLinks) error { return nil }); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"issued " + inv.ID + "  10",
		"paid " + inv.ID + " 119.00 10 bar",
		"revoked " + inv.ID + " 119.00 10 bar",
		"issued " + credit.ID + "  ",
		"corrected " + credit.ID + " " + inv.ID + " ",
		"issued " + other.ID + "  ",
		"deleted " + other.ID + " RE-2 ",
	}
	if got := journal(t, st); !reflect.DeepEqual(got, want) {
		t.Fatalf("journal\n%q\nwant\n%q", got, want)
	}
	verifyOK(t, st)
}

func TestAFailingHookRollsTheChangeBack(t *testing.T) {
	e := notes.New()
	e.Hooks.InvoiceIssued = func(extension.Tx, model.InvoiceDraft) error { return errors.New("Das Modul konnte nichts speichern.") }
	st := fresh(t, e)
	d := model.NewDraft()
	d.Number, d.IssueDate, d.Customer.Name = "RE-1", "2026-03-10", "Kundin"
	saved, err := st.SaveInvoice(d, "119.00")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.Issue(saved.ID, saved, "119.00", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("<xml/>"), []byte("%PDF"), nil }); err == nil {
		t.Fatal("issued despite the module")
	}
	if got, err := st.Invoice(saved.ID); err != nil || got.Status != "draft" {
		t.Fatalf("invoice %s %v", got.Status, err)
	}
	if entries, _ := st.AuditEntries(store.AuditFilter{Object: store.AuditInvoice}); len(entries) != 0 {
		t.Fatalf("log %+v", entries)
	}
}

func TestStoresWithoutModulesWriteFormat10(t *testing.T) {
	st := fresh(t)
	issue(t, st, "RE-1", nil)
	raw, err := st.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, `"version": 10`) || strings.Contains(raw, `"extensions"`) {
		t.Fatal("a backup without module data must stay readable for older programs")
	}
	// Module tables without rows add nothing either.
	empty := fresh(t, notes.New())
	if raw, err = empty.ExportBackup(); err != nil || !strings.Contains(raw, `"version": 10`) {
		t.Fatalf("empty module: %v", err)
	}
}

// tamper returns a copy of a backup whose module section edit changed.
func tamper(t *testing.T, doc string, edit func(module map[string]any)) string {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	modules := v["extensions"].([]any)
	edit(modules[0].(map[string]any))
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func table(module map[string]any) map[string]any {
	for _, raw := range module["tables"].([]any) {
		if tbl := raw.(map[string]any); tbl["name"] == "ext_notes_note" {
			return tbl
		}
	}
	panic("no note table")
}

func TestAManipulatedBackupDoesNoHarm(t *testing.T) {
	a := fresh(t, notes.New())
	seed(t, a)
	doc, err := a.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	injection := `x"; DROP TABLE invoices; --`
	cases := map[string]func(map[string]any){
		"invalid module":        func(m map[string]any) { m["module"] = "../Notes" },
		"injected table name":   func(m map[string]any) { table(m)["name"] = "ext_notes_note" + injection },
		"core table":            func(m map[string]any) { table(m)["name"] = "invoices" },
		"table of other module": func(m map[string]any) { table(m)["name"] = "ext_other_note" },
		"injected column":       func(m map[string]any) { table(m)["columns"].([]any)[2] = injection },
		"unknown column":        func(m map[string]any) { table(m)["columns"].([]any)[2] = "evil" },
		"duplicate column":      func(m map[string]any) { table(m)["columns"].([]any)[2] = "ID" },
		"injected key":          func(m map[string]any) { m["tracked"].([]any)[0].(map[string]any)["key"] = injection },
		"tracked foreign table": func(m map[string]any) { m["tracked"].([]any)[0].(map[string]any)["table"] = "audit_log" },
		"short row": func(m map[string]any) {
			rows := table(m)["rows"].([]any)
			rows[0] = rows[0].([]any)[:2]
		},
		"unknown value": func(m map[string]any) {
			table(m)["rows"].([]any)[0].([]any)[2] = map[string]any{"sql": "DROP TABLE invoices"}
		},
		"loose integer": func(m map[string]any) { table(m)["rows"].([]any)[0].([]any)[2] = map[string]any{"i": "1e3"} },
		"bad file": func(m map[string]any) {
			table(m)["rows"].([]any)[0].([]any)[4] = map[string]any{"blob": "../../etc/passwd"}
		},
		"missing file": func(m map[string]any) {
			table(m)["rows"].([]any)[0].([]any)[4] = map[string]any{"blob": strings.Repeat("ab", 32)}
		},
		"duplicate key": func(m map[string]any) {
			rows := table(m)["rows"].([]any)
			rows[1].([]any)[0] = rows[0].([]any)[0]
		},
		"newer version": func(m map[string]any) { m["version"] = 99 },
	}
	target := fresh(t, notes.New())
	save(t, target, notes.Note{ID: "mine", Day: "2026-01-01", Text: "bleibt"})
	issue(t, target, "EIGEN-1", nil)
	before, beforeSchema := list(t, target), schemaOf(t, target)
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			err := target.RestoreBackup(tamper(t, doc, edit))
			if err == nil {
				t.Fatal("restored")
			}
			t.Log(err)
			if got := list(t, target); !reflect.DeepEqual(got, before) {
				t.Fatalf("data changed: %+v", got)
			}
			if got := schemaOf(t, target); !reflect.DeepEqual(got, beforeSchema) {
				t.Fatal("schema changed")
			}
			verifyOK(t, target)
		})
	}
}

func TestDataOfAnUnknownModuleIsOnlyKept(t *testing.T) {
	a := fresh(t, notes.New())
	seed(t, a)
	doc, err := a.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	// Harmless names, hostile content: nothing of it may run.
	hostile := tamper(t, doc, func(m map[string]any) {
		table(m)["rows"].([]any)[0].([]any)[2] = `'); DROP TABLE invoices; --`
	})
	without := fresh(t)
	issue(t, without, "EIGEN-1", nil)
	beforeSchema := schemaOf(t, without)
	if err = without.RestoreBackup(hostile); err != nil {
		t.Fatal(err)
	}
	afterSchema := schemaOf(t, without)
	if !reflect.DeepEqual(afterSchema, beforeSchema) {
		t.Fatalf("schema changed:\n%v\n%v", afterSchema, beforeSchema)
	}
	verifyOK(t, without)
	again, err := without.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(again, `DROP TABLE invoices; --`) {
		t.Fatal("the kept text was lost")
	}

	// Rows that do not fit the module once it arrives stop it with a clear
	// message; the program without the module still opens the file.
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = st.RestoreBackup(tamper(t, doc, func(m map[string]any) { table(m)["columns"].([]any)[2] = "evil" })); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err = store.Open(path, notes.New()); err == nil || !strings.Contains(err.Error(), "notes") {
		t.Fatalf("open: %v", err)
	}
	verifyOK(t, open(t, path))
}

func TestABackupWithoutModuleDataEmptiesTheModule(t *testing.T) {
	plain := fresh(t)
	issue(t, plain, "RE-1", nil)
	doc, err := plain.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	st := fresh(t, notes.New())
	seed(t, st)
	if err = st.RestoreBackup(doc); err != nil {
		t.Fatal(err)
	}
	if got := list(t, st); len(got) != 0 {
		t.Fatalf("notes %+v", got)
	}
	// The tables are back at the current schema, ready for new notes.
	save(t, st, notes.Note{ID: "neu", Day: "2026-04-01", Text: "danach"})
	verifyOK(t, st)
	entries, err := st.AuditEntries(store.AuditFilter{Object: extension.ObjectKind(notes.ID, "note")})
	if err != nil || len(entries) == 0 || entries[0].ObjectID != "neu" {
		t.Fatalf("entries %+v %v", entries, err)
	}
}

// The payment event carries a payment settled by offset as such: its method,
// and never cash, even on an invoice that asks for cash.
func TestHooksSeeAnOffsetPayment(t *testing.T) {
	st := fresh(t, notes.New())
	inv := issue(t, st, "RE-1", func(d *model.InvoiceDraft) { d.PaymentMeansCode = extension.MeansCash })
	if _, err := st.AddPayment(store.Payment{InvoiceID: inv.ID, Direction: "outgoing", Amount: "119.00", Currency: "EUR", Date: "2026-03-12", Source: "manual", Method: model.PaymentOffset, Reason: "Gegenrechnung"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"issued " + inv.ID + "  10", "paid " + inv.ID + " 119.00 10 verrechnet"}
	if got := journal(t, st); !reflect.DeepEqual(got, want) {
		t.Fatalf("journal\n%q\nwant\n%q", got, want)
	}
}
