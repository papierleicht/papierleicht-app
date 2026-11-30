package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/store"
)

// notesModule offers the notes module's work as actions: "list" reads,
// "save" writes through the module's transaction, "fail" reports an error.
func notesModule() Module {
	return Module{Extension: notes.New(), Actions: []Action{
		{Name: "list", Run: func(_ context.Context, s *InvoiceService, _ json.RawMessage) (any, error) {
			list, err := notes.List(s.Store().DB())
			out := []string{}
			for _, n := range list {
				out = append(out, n.ID+" "+n.Text)
			}
			return out, err
		}},
		{Name: "save", Write: true, Run: func(_ context.Context, s *InvoiceService, payload json.RawMessage) (any, error) {
			var n notes.Note
			if err := json.Unmarshal(payload, &n); err != nil {
				return nil, err
			}
			var saved notes.Note
			err := s.Store().ExtensionTx(notes.ID, func(tx extension.Tx) error {
				var err error
				saved, err = notes.Put(tx, n)
				return err
			})
			return map[string]string{"id": saved.ID, "createdAt": saved.CreatedAt}, err
		}},
		{Name: "fail", Run: func(context.Context, *InvoiceService, json.RawMessage) (any, error) {
			return nil, errors.New("Die Notizen sind gerade nicht erreichbar.")
		}},
	}}
}

func modularService(t *testing.T, readOnly ...string) *InvoiceService {
	t.Helper()
	s, err := NewInvoiceServiceWithModules(t.TempDir(), []Module{notesModule()}, readOnly...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	return s
}

func call(t *testing.T, s *InvoiceService, module, action, payload string) string {
	t.Helper()
	out, err := s.CallModule(context.Background(), module, action, json.RawMessage(payload))
	if err != nil {
		t.Fatalf("%s/%s: %v", module, action, err)
	}
	return string(out)
}

func noteEntries(t *testing.T, s *InvoiceService) []store.AuditEntry {
	t.Helper()
	entries, err := s.store.AuditEntries(store.AuditFilter{Object: extension.ObjectKind(notes.ID, "note")})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestModuleActionsReadAndWriteForTheirCaller(t *testing.T) {
	s := modularService(t)
	if got := call(t, s, "notes", "list", ""); got != "[]" {
		t.Fatalf("list %s", got)
	}
	view := s.As("anna@example.org")
	saved := call(t, view, "notes", "save", `{"ID":"n1","Day":"2026-03-10","Text":"Rückruf"}`)
	if !strings.Contains(saved, `"id":"n1"`) {
		t.Fatalf("save %s", saved)
	}
	if got := call(t, s, "notes", "list", "null"); got != `["n1 Rückruf"]` {
		t.Fatalf("list %s", got)
	}
	entries := noteEntries(t, s)
	if len(entries) != 1 || entries[0].Action != "created" || entries[0].ObjectID != "n1" || entries[0].Actor != "anna@example.org" {
		t.Fatalf("log %+v", entries)
	}
}

func TestModuleCallsFailClearly(t *testing.T) {
	s := modularService(t)
	for _, c := range []struct{ module, action, payload, want string }{
		{"fremd", "list", "", "Das Modul „fremd“ gibt es in diesem Programm nicht."},
		{"notes", "delete", "", "Das Modul „notes“ kennt die Aktion „delete“ nicht."},
		{"notes", "save", `{"ID":`, "Die Angaben für die Aktion „save“ des Moduls „notes“ sind kein gültiges JSON."},
		{"notes", "fail", "", "Die Notizen sind gerade nicht erreichbar."},
		{"notes", "save", `{"ID":"n1","Day":"kein Datum","Text":"x"}`, "Eine Notiz braucht eine Kennung, ein Datum und einen Text."},
	} {
		_, err := s.CallModule(context.Background(), c.module, c.action, json.RawMessage(c.payload))
		if err == nil || err.Error() != c.want {
			t.Errorf("%s/%s: %v, want %q", c.module, c.action, err, c.want)
		}
	}
	if got := noteEntries(t, s); len(got) != 0 {
		t.Fatalf("failed calls logged %+v", got)
	}
	// A service without modules knows none.
	plain := newTestService(t)
	if _, err := plain.CallModule(context.Background(), "notes", "list", nil); err == nil || !strings.Contains(err.Error(), "gibt es in diesem Programm nicht") {
		t.Fatalf("without modules: %v", err)
	}
}

func TestAReadOnlyModuleRefusesWritesAndFollowsTheCore(t *testing.T) {
	dir := t.TempDir()
	full, err := NewInvoiceServiceWithModules(dir, []Module{notesModule()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = full.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	call(t, full, "notes", "save", `{"ID":"n1","Day":"2026-03-10","Text":"Rückruf"}`)
	full.Close()

	s, err := NewInvoiceServiceWithModules(dir, []Module{notesModule()}, notes.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	_, err = s.CallModule(context.Background(), "notes", "save", json.RawMessage(`{"ID":"n2","Day":"2026-03-11","Text":"neu"}`))
	if !errors.Is(err, ErrModuleReadOnly) {
		t.Fatalf("write in read-only mode: %v", err)
	}
	if got := call(t, s, "notes", "list", ""); got != `["n1 Rückruf"]` {
		t.Fatalf("list %s", got)
	}
	if got := noteEntries(t, s); len(got) != 1 {
		t.Fatalf("log %+v", got)
	}
	// The module still follows an invoice issued in the core.
	inv := issueNumbered(t, s, "RE-1")
	journal, err := notes.Journal(s.store.DB())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"issued " + inv.Draft.ID + "  "}; !reflect.DeepEqual(journal, want) {
		t.Fatalf("journal %q, want %q", journal, want)
	}
}

func TestModulesAndActionsAreCheckedWhenTheServiceOpens(t *testing.T) {
	run := func(context.Context, *InvoiceService, json.RawMessage) (any, error) { return nil, nil }
	with := func(actions ...Action) []Module {
		return []Module{{Extension: notes.New(), Actions: actions}}
	}
	for name, c := range map[string]struct {
		modules  []Module
		readOnly []string
		want     string
	}{
		"empty name":      {with(Action{Run: run}), nil, `invalid action name ""`},
		"invalid name":    {with(Action{Name: "Liste", Run: run}), nil, `invalid action name "Liste"`},
		"named twice":     {with(Action{Name: "list", Run: run}, Action{Name: "list", Write: true, Run: run}), nil, "action list is named twice"},
		"no function":     {with(Action{Name: "list"}), nil, "action list has no function"},
		"module twice":    {append(with(), with()...), nil, "module notes: registered twice"},
		"unknown module":  {with(), []string{"projects"}, "module projects: read-only, but not among the modules"},
		"invalid module":  {[]Module{{Extension: extension.Extension{ID: "X"}}}, nil, "the ID must be"},
		"missing require": {[]Module{{Extension: extension.Extension{ID: "child", Requires: []string{"notes"}, Migrations: notes.Migrations[:1]}}}, nil, "requires module notes"},
	} {
		_, err := NewInvoiceServiceWithModules(t.TempDir(), c.modules, c.readOnly...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestTheAuditorViewRefusesWritesOfModules(t *testing.T) {
	s := modularService(t)
	if err := s.store.OpenAuditView("2026-01-01", "2026-12-31"); err != nil {
		t.Fatal(err)
	}
	_, err := s.CallModule(context.Background(), "notes", "save", json.RawMessage(`{"ID":"n1","Day":"2026-03-10","Text":"x"}`))
	if err == nil || !strings.Contains(err.Error(), "Prüferansicht") {
		t.Fatalf("write in the view: %v", err)
	}
}
