package app

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/extension/projects"
	"papierleicht.de/core/pdfinvoice"
	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/account"
	"papierleicht.de/e-rechnung-studio/internal/updatesign"
)

// Two editions share the notes module; the second adds projects on top.
func testEditions() []Edition {
	return []Edition{
		{ID: "basis", Name: "Basis", Modules: []service.Module{{Extension: notes.New()}}},
		{ID: "zweite", Modules: []service.Module{{Extension: notes.New()}, projects.Module()}},
	}
}

func grant(modes map[string]AccessMode) func(AccessRequest) map[string]EditionAccess {
	return func(AccessRequest) map[string]EditionAccess {
		out := map[string]EditionAccess{}
		for id, m := range modes {
			out[id] = EditionAccess{Mode: m}
		}
		return out
	}
}

func moduleTables(t *testing.T, s *InvoiceService) []string {
	t.Helper()
	rows, err := s.Store().DB().Query(`SELECT name FROM sqlite_master WHERE type='table' AND name LIKE 'ext\_%' ESCAPE '\' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

func openTest(t *testing.T, dir string, o Options) (*InvoiceService, []EditionInfo) {
	t.Helper()
	o.DataDir = dir
	s, editions, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, editions
}

func TestWithoutEditionsTheAppOpensAsBefore(t *testing.T) {
	s, editions := openTest(t, t.TempDir(), Options{})
	if editions != nil || len(moduleTables(t, s)) != 0 {
		t.Fatalf("editions %+v, tables %v", editions, moduleTables(t, s))
	}
	if got := (&EditionService{editions: editions}).Editions(); got == nil || len(got) != 0 {
		t.Fatalf("the window must get an empty list: %#v", got)
	}
	if _, err := s.CallModule(context.Background(), "notes", "list", nil); err == nil {
		t.Fatal("a module answered without editions")
	}
	if _, _, err := Open(Options{}); err == nil {
		t.Fatal("Open must not fall back to the user's data")
	}
}

func TestAnEditionWithoutAccessLeavesItsDataAlone(t *testing.T) {
	dir := t.TempDir()
	off := Options{Editions: testEditions(), Access: grant(nil)}
	s, editions := openTest(t, dir, off)
	if len(editions) != 0 || len(moduleTables(t, s)) != 0 {
		t.Fatalf("editions %+v, tables %v", editions, moduleTables(t, s))
	}
	if _, err := s.CallModule(context.Background(), projects.ID, "list", nil); err == nil || !strings.Contains(err.Error(), "gibt es in diesem Programm nicht") {
		t.Fatalf("list without access: %v", err)
	}
	s.Close()

	// Once the edition ran, its data stays while it does not run.
	full, _ := openTest(t, dir, Options{Editions: testEditions()})
	if _, err := full.CallModule(context.Background(), projects.ID, "create", json.RawMessage(`{"id":"p1","name":"Umbau","note":"Start im März"}`)); err != nil {
		t.Fatal(err)
	}
	tables := moduleTables(t, full)
	full.Close()
	s, _ = openTest(t, dir, off)
	if got := moduleTables(t, s); !reflect.DeepEqual(got, tables) || len(got) == 0 {
		t.Fatalf("tables %v, want %v", got, tables)
	}
	var name string
	if err := s.Store().DB().QueryRow(`SELECT name FROM ext_projects_project WHERE id='p1'`).Scan(&name); err != nil || name != "Umbau" {
		t.Fatalf("project %q %v", name, err)
	}
	snap, err := s.Store().ExportSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if doc := string(snap.Document); !strings.Contains(doc, "ext_projects_project") || !strings.Contains(doc, "Umbau") || !strings.Contains(doc, "Start im März") {
		t.Fatal("the backup lacks the data of the edition that does not run")
	}
	report, err := s.Store().VerifyAudit(nil)
	if err != nil || !report.OK {
		t.Fatalf("log %+v %v", report, err)
	}
	s.Close()
	again, _ := openTest(t, dir, Options{Editions: testEditions()})
	out, err := again.CallModule(context.Background(), projects.ID, "list", nil)
	if err != nil || !strings.Contains(string(out), `"name":"Umbau"`) {
		t.Fatalf("list %s %v", out, err)
	}
}

func TestEditionsShareModulesAndAccess(t *testing.T) {
	var asked []AccessRequest
	for _, c := range []struct {
		name     string
		modes    map[string]AccessMode
		modules  []string
		readOnly []string
		running  []string
	}{
		{"all full", map[string]AccessMode{"basis": AccessFull, "zweite": AccessFull}, []string{"notes", "projects"}, nil, []string{"basis", "zweite"}},
		{"one read-only", map[string]AccessMode{"basis": AccessReadOnly, "zweite": AccessFull}, []string{"notes", "projects"}, nil, []string{"basis", "zweite"}},
		{"other read-only", map[string]AccessMode{"basis": AccessFull, "zweite": AccessReadOnly}, []string{"notes", "projects"}, []string{"projects"}, []string{"basis", "zweite"}},
		{"both read-only", map[string]AccessMode{"basis": AccessReadOnly, "zweite": AccessReadOnly}, []string{"notes", "projects"}, []string{"notes", "projects"}, []string{"basis", "zweite"}},
		{"one off", map[string]AccessMode{"basis": AccessReadOnly, "fremd": AccessFull}, []string{"notes"}, []string{"notes"}, []string{"basis"}},
	} {
		access := func(r AccessRequest) map[string]EditionAccess {
			asked = append(asked, r)
			return grant(c.modes)(r)
		}
		plan, err := planEditions(testEditions(), access, AccessRequest{DataDir: "/daten", Version: "1.4.0"})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var modules, running []string
		for _, m := range plan.modules {
			modules = append(modules, m.ID)
		}
		for _, e := range plan.editions {
			running = append(running, e.ID)
			if e.ReadOnly != (c.modes[e.ID] == AccessReadOnly) {
				t.Errorf("%s: edition %s read-only %v", c.name, e.ID, e.ReadOnly)
			}
		}
		if !reflect.DeepEqual(modules, c.modules) || !reflect.DeepEqual(plan.readOnly, c.readOnly) || !reflect.DeepEqual(running, c.running) {
			t.Errorf("%s: modules %v read-only %v running %v", c.name, modules, plan.readOnly, running)
		}
	}
	if len(asked) != 5 || asked[0] != (AccessRequest{DataDir: "/daten", Version: "1.4.0"}) {
		t.Fatalf("access asked %+v", asked)
	}

	// The window gets the info and the modules of every running edition.
	info := map[string]any{"farbe": "blau", "stufe": 2}
	s, editions := openTest(t, t.TempDir(), Options{Editions: testEditions(), Access: func(AccessRequest) map[string]EditionAccess {
		return map[string]EditionAccess{"basis": {Mode: AccessReadOnly, Info: info}, "zweite": {Mode: AccessReadOnly}}
	}})
	want := []EditionInfo{
		{ID: "basis", Name: "Basis", ReadOnly: true, Info: info, Modules: []string{"notes"}},
		{ID: "zweite", Name: "zweite", ReadOnly: true, Info: map[string]any{}, Modules: []string{"notes", "projects"}},
	}
	if got := (&EditionService{editions: editions}).Editions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("editions %+v", got)
	}
	if _, err := s.CallModule(context.Background(), projects.ID, "create", json.RawMessage(`{"id":"p1","name":"Umbau"}`)); !errors.Is(err, service.ErrModuleReadOnly) {
		t.Fatalf("create: %v", err)
	}
	// Without Access every edition runs in full.
	plan, err := planEditions(testEditions(), nil, AccessRequest{})
	if err != nil || len(plan.editions) != 2 || plan.readOnly != nil {
		t.Fatalf("plan %+v %v", plan, err)
	}
}

// circle is a module that requires another.
func circle(id, requires string) service.Module {
	return service.Module{Extension: extension.Extension{ID: id, Requires: []string{requires}, Migrations: notes.Migrations[:1]}}
}

func TestEditionsAreChecked(t *testing.T) {
	onlyProjects := Edition{ID: "projekte", Modules: []service.Module{projects.Module()}}
	for name, c := range map[string]struct {
		editions []Edition
		modes    map[string]AccessMode
		want     string
	}{
		"invalid ID":     {[]Edition{{ID: "Basis"}}, nil, `edition "Basis": the ID must be`},
		"named twice":    {[]Edition{{ID: "basis"}, {ID: "basis"}}, nil, "edition basis: named twice"},
		"module twice":   {[]Edition{{ID: "basis", Modules: []service.Module{{Extension: notes.New()}, {Extension: notes.New()}}}}, nil, "edition basis: module notes named twice"},
		"invalid module": {[]Edition{{ID: "basis", Modules: []service.Module{{Extension: extension.Extension{ID: "notes"}}}}}, nil, "edition basis: extension notes: no migrations"},
		"circle":         {[]Edition{{ID: "basis", Modules: []service.Module{circle("eins", "zwei"), circle("zwei", "eins")}}}, nil, "edition basis: extension eins: modules require each other"},
		"missing module": {[]Edition{onlyProjects}, map[string]AccessMode{"projekte": AccessFull}, "edition projekte: module projects requires module notes, which the edition does not bring"},
		// Another edition's module does not count, whether it runs or not.
		"other edition runs": {append(testEditions()[:1], onlyProjects), map[string]AccessMode{"basis": AccessFull, "projekte": AccessFull}, "edition projekte: module projects requires module notes, which the edition does not bring"},
		"edition off":        {append(testEditions()[:1], onlyProjects), map[string]AccessMode{"basis": AccessFull}, "edition projekte: module projects requires module notes, which the edition does not bring"},
		"document colors":    {[]Edition{{ID: "basis", DocumentColors: pdfinvoice.Colors{Accent: "steelblue"}}}, nil, `edition basis: color Accent "steelblue" is not #rrggbb`},
	} {
		_, err := planEditions(c.editions, grant(c.modes), AccessRequest{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// The check comes before access is asked.
	asked := false
	if _, err := planEditions([]Edition{onlyProjects}, func(AccessRequest) map[string]EditionAccess { asked = true; return nil }, AccessRequest{}); err == nil || asked {
		t.Fatalf("checked after asking for access: %v", err)
	}
}

func TestEmptyOptionsKeepTheAppsSettings(t *testing.T) {
	t.Setenv("E_RECHNUNG_STUDIO_DATA_DIR", "")
	got, err := resolve(Options{})
	if err != nil {
		t.Fatal(err)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	key, _ := updatesign.ParsePublicKey(updatesign.PublicKey)
	if got.dataDir != filepath.Join(base, "ERechnungStudio") || got.repository != "papierleicht/papierleicht-app" || !got.updateKey.Equal(key) {
		t.Fatalf("defaults %+v", got)
	}
	t.Setenv("E_RECHNUNG_STUDIO_DATA_DIR", "/tmp/entwicklung")
	if got, _ = resolve(Options{}); got.dataDir != "/tmp/entwicklung" {
		t.Fatalf("data dir from the environment %q", got.dataDir)
	}

	other := updatesign.EncodePublicKey(make([]byte, 32))
	got, err = resolve(Options{DataDir: "/daten", Updates: Updates{Repository: "beispiel/programm", PublicKey: other}})
	if err != nil || got.dataDir != "/daten" || got.repository != "beispiel/programm" || updatesign.EncodePublicKey(got.updateKey) != other {
		t.Fatalf("set %+v %v", got, err)
	}
	if _, err = resolve(Options{Updates: Updates{PublicKey: "kein Schlüssel"}}); err == nil {
		t.Fatal("an invalid key must stop the start")
	}
}

func TestUpdatesAskTheServerFirstThenGitHub(t *testing.T) {
	server, _ := url.Parse("https://updates.example.org")
	providers, err := updateProviders(server, "beispiel/programm", nil, nil)
	if err != nil || len(providers) != 2 {
		t.Fatalf("providers %v %v", providers, err)
	}
	first, second := providers[0].(*updatesign.Provider), providers[1].(*updatesign.Provider)
	if first.Label != "papierleicht" || first.Repository != "beispiel/programm" || first.BaseURL != "https://updates.example.org/api/updates/files" {
		t.Fatalf("server provider %+v", first)
	}
	if second.Label != "" || second.Repository != "beispiel/programm" || second.BaseURL != updateFilesURL {
		t.Fatalf("GitHub provider %+v", second)
	}
	if providers, err = updateProviders(nil, releaseRepository, nil, nil); err != nil || len(providers) != 1 || providers[0].(*updatesign.Provider).Repository != releaseRepository {
		t.Fatalf("without a server %v %v", providers, err)
	}
}

// The account Run creates before the data reaches Access; the program may
// keep it and call the server later. Open passes none.
func TestAccessGetsTheAccount(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	key, _, _ := ed25519.GenerateKey(nil)
	vault := &memoryVault{m: map[string]string{"session": `{"authToken":"sitzung","email":"kunde@example.com"}`}}
	dir := t.TempDir()
	m, err := account.New(account.Config{ServerURL: srv.URL, PublicKey: key, DeviceName: "Testgerät", DataDir: dir, Vault: vault})
	if err != nil {
		t.Fatal(err)
	}
	var kept Account
	o := Options{Editions: testEditions(), Access: func(r AccessRequest) map[string]EditionAccess {
		kept = r.Account
		return nil
	}}
	s, _, err := openData(dir, o, accountAccess{m})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	raw, _ := os.ReadFile(filepath.Join(dir, "account-device-id"))
	if kept == nil || kept.DeviceID() == "" || kept.DeviceID() != strings.TrimSpace(string(raw)) || kept.DeviceName() != "Testgerät" || !kept.PublicKey().Equal(key) || !kept.SignedIn() {
		t.Fatalf("account: %#v", kept)
	}
	var out struct{ OK bool }
	if err := kept.Call(context.Background(), "GET", "/api/beispiel", nil, &out); err != nil || !out.OK || auth != "sitzung" {
		t.Fatalf("%v %+v %q", err, out, auth)
	}

	// Without an account server the account still names the device.
	unset, err := account.New(account.Config{DataDir: dir, Vault: &memoryVault{m: map[string]string{}}})
	if err != nil {
		t.Fatal(err)
	}
	if s, _, err = openData(dir, o, accountAccess{unset}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if kept.DeviceID() != strings.TrimSpace(string(raw)) || kept.SignedIn() || kept.Call(context.Background(), "GET", "/api/beispiel", nil, nil) == nil {
		t.Fatal("account without server")
	}

	kept = accountAccess{m}
	openTest(t, t.TempDir(), o)
	if kept != nil {
		t.Fatal("Open passed an account")
	}
}

func TestTheRunningEditionColorsTheDocuments(t *testing.T) {
	t.Cleanup(func() { _ = pdfinvoice.SetColors(pdfinvoice.Colors{}) })
	colored := testEditions()
	colored[1].DocumentColors = pdfinvoice.Colors{Accent: "#4a5868", Ink: "#20262c"}
	dir := t.TempDir()
	s, _ := openTest(t, dir, Options{Editions: colored})
	if c := pdfinvoice.CurrentColors(); c.Accent != "#4a5868" || c.Ink != "#20262c" || c.Muted != pdfinvoice.AppColors.Muted {
		t.Fatalf("colors %+v", c)
	}
	s.Close()
	// The edition does not run: the documents look like the app's again.
	s, _ = openTest(t, dir, Options{Editions: colored, Access: grant(nil)})
	if c := pdfinvoice.CurrentColors(); c != pdfinvoice.AppColors {
		t.Fatalf("colors without the edition %+v", c)
	}
	s.Close()
}

// fixedRelease answers every check with one release.
type fixedRelease struct{ r *updater.Release }

func (f fixedRelease) Name() string { return "fest" }
func (f fixedRelease) Check(context.Context, updater.CheckRequest) (*updater.Release, error) {
	return f.r, nil
}
func (f fixedRelease) Download(context.Context, *updater.Release, io.Writer, func(int64, int64)) error {
	return nil
}

// A program that may only update to releases up to a day refuses the later
// ones: the source then has no update, so the updater neither offers nor
// installs it. Without Accept every release counts.
func TestAcceptHidesRefusedReleases(t *testing.T) {
	published := time.Date(2027, 12, 2, 9, 0, 0, 0, time.UTC)
	until := time.Date(2027, 12, 1, 23, 0, 0, 0, time.UTC)
	got, err := resolve(Options{Updates: Updates{Accept: func(version string, at time.Time) bool { return !at.After(until) }}})
	if err != nil || got.accept == nil {
		t.Fatalf("accept %v", err)
	}
	source := []updater.Provider{fixedRelease{&updater.Release{Version: "1.2.0", PublishedAt: published}}}
	if r, err := accepting(source, got.accept)[0].Check(context.Background(), updater.CheckRequest{}); r != nil || err != nil {
		t.Fatalf("a refused release counts as an update: %+v %v", r, err)
	}
	earlier := []updater.Provider{fixedRelease{&updater.Release{Version: "1.1.0", PublishedAt: until.Add(-time.Hour)}}}
	if r, _ := accepting(earlier, got.accept)[0].Check(context.Background(), updater.CheckRequest{}); r == nil || r.Version != "1.1.0" {
		t.Fatalf("an accepted release is missing: %+v", r)
	}
	if p := accepting(source, nil); p[0] != source[0] {
		t.Fatal("without Accept the providers change")
	}
}
