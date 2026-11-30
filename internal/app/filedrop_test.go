package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/service"
)

func dropEditions() []Edition {
	place := FileDrop{ID: "bilder", Extensions: []string{".png", ".pdf"}, MaxFiles: 3, MaxBytes: 10}
	return []Edition{
		{ID: "basis", Modules: []service.Module{{Extension: notes.New()}}, FileDrops: []FileDrop{place}},
		{ID: "zweite", Modules: []service.Module{{Extension: notes.New()}}, FileDrops: []FileDrop{place}},
	}
}

func dropFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFilesDroppedOnAnEditionsPlaceAreReadOnce(t *testing.T) {
	dir := t.TempDir()
	d := newFileDrops(dropEditions(), []EditionInfo{{ID: "basis"}})
	a, b := dropFile(t, dir, "a.PNG", "bild"), dropFile(t, dir, "b.pdf", "papier")
	event, ok := d.take("edition-drop-basis-bilder", []string{a, b})
	if !ok || event.Edition != "basis" || event.Target != "bilder" || event.More != 0 || len(event.Files) != 2 {
		t.Fatalf("%+v %v", event, ok)
	}
	for i, want := range []string{"bild", "papier"} {
		f := event.Files[i]
		if f.Problem != "" || f.Size != int64(len(want)) || len(f.Token) < 20 || strings.Contains(f.Name, "/") {
			t.Errorf("%+v", f)
		}
		data, err := d.read(f.Token)
		if err != nil || string(data) != want {
			t.Errorf("%q %v", data, err)
		}
		if _, err = d.read(f.Token); !errors.Is(err, errDropGone) {
			t.Errorf("a second time: %v", err)
		}
	}
	if event.Files[0].Token == event.Files[1].Token {
		t.Error("one token for two files")
	}
}

func TestOnlyPlacesOfRunningEditionsTakeFiles(t *testing.T) {
	dir := t.TempDir()
	a := dropFile(t, dir, "a.png", "bild")
	d := newFileDrops(dropEditions(), []EditionInfo{{ID: "basis"}})
	for _, element := range []string{"", "received-file-drop", "edition-drop-zweite-bilder", "edition-drop-basis-papiere", "edition-drop-basis", "edition-drop--"} {
		if event, ok := d.take(element, []string{a}); ok {
			t.Errorf("%q took %+v", element, event)
		}
	}
	if len(d.waiting) != 0 {
		t.Error("a file waits to be read")
	}
	for _, token := range []string{"", "x", a} {
		if _, err := d.read(token); !errors.Is(err, errDropGone) {
			t.Errorf("%q: %v", token, err)
		}
	}
	if _, ok := newFileDrops(dropEditions(), nil).take("edition-drop-basis-bilder", []string{a}); ok {
		t.Error("an edition that does not run")
	}
	// Without editions nothing changes.
	if _, ok := newFileDrops(nil, nil).take("edition-drop-basis-bilder", []string{a}); ok {
		t.Error("without editions")
	}
	if _, err := (&EditionService{}).DroppedFile("x"); !errors.Is(err, errDropGone) {
		t.Errorf("without places: %v", err)
	}
}

func TestDroppedFilesKeepTheLimitsOfTheirPlace(t *testing.T) {
	dir := t.TempDir()
	d := newFileDrops(dropEditions(), []EditionInfo{{ID: "basis"}})
	inside := dropFile(t, dir, "innen.png", "bild")
	if err := os.Mkdir(filepath.Join(dir, "ordner.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(dir, "ordner.png"):             dropNoFile,
		dir:                                          dropNoFile,
		dropFile(t, dir, "film.mov", "film"):         dropType,
		dropFile(t, dir, "ohne", "text"):             dropType,
		dropFile(t, dir, "leer.png", ""):             dropSize,
		dropFile(t, dir, "gross.png", "12345678901"): dropSize,
		filepath.Join(dir, "fehlt.png"):              dropUnreadable,
		"innen.png":                                  dropUnreadable,
	} {
		event, _ := d.take("edition-drop-basis-bilder", []string{path})
		if f := event.Files[0]; f.Problem != want || f.Token != "" || f.Name != filepath.Base(path) {
			t.Errorf("%s: %+v, want %s", path, f, want)
		}
	}
	// A link leads somewhere else than where the user dropped it.
	link := filepath.Join(dir, "link.png")
	if err := os.Symlink(inside, link); err == nil {
		if event, _ := d.take("edition-drop-basis-bilder", []string{link}); event.Files[0].Problem != dropNoFile {
			t.Errorf("link %+v", event.Files[0])
		}
	}
	// More files than the place takes are counted, not offered.
	event, _ := d.take("edition-drop-basis-bilder", []string{inside, inside, inside, inside, inside})
	if len(event.Files) != 3 || event.More != 2 {
		t.Errorf("%d files, %d more", len(event.Files), event.More)
	}
}

func TestADroppedFileMustStayTheSame(t *testing.T) {
	dir := t.TempDir()
	d := newFileDrops(dropEditions(), []EditionInfo{{ID: "basis"}})
	offer := func(name string) (string, string) {
		t.Helper()
		path := dropFile(t, dir, name, "bild")
		event, _ := d.take("edition-drop-basis-bilder", []string{path})
		return path, event.Files[0].Token
	}
	path, token := offer("geloescht.png")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := d.read(token); !errors.Is(err, errDropUnreadable) {
		t.Errorf("deleted: %v", err)
	}
	secret := dropFile(t, dir, "geheim.txt", "geheim")
	path, token = offer("getauscht.png")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, path); err == nil {
		if _, err = d.read(token); !errors.Is(err, errDropUnreadable) {
			t.Errorf("replaced by a link: %v", err)
		}
	}
	path, token = offer("gewachsen.png")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 11)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.read(token); !errors.Is(err, errDropUnreadable) {
		t.Errorf("grown: %v", err)
	}
	// Files wait for a while, and only so many of them.
	at := time.Now()
	d.now = func() time.Time { return at }
	_, token = offer("spaet.png")
	at = at.Add(dropWait + time.Second)
	if _, err := d.read(token); !errors.Is(err, errDropGone) {
		t.Errorf("late: %v", err)
	}
	for range dropWaiting + 5 {
		_, token = offer("viele.png")
	}
	if len(d.waiting) != dropWaiting || d.waiting[dropWaiting-1].token != token {
		t.Errorf("%d waiting", len(d.waiting))
	}
}

func TestFileDropsAreCheckedAtStart(t *testing.T) {
	good := FileDrop{ID: "bilder", Extensions: []string{".png"}, MaxFiles: 1, MaxBytes: 1}
	plan := func(drops ...FileDrop) error {
		e := Edition{ID: "basis", Modules: []service.Module{{Extension: notes.New()}}, FileDrops: drops}
		_, err := planEditions([]Edition{e}, nil, AccessRequest{})
		return err
	}
	if err := plan(good); err != nil {
		t.Fatal(err)
	}
	change := func(fn func(*FileDrop)) FileDrop {
		d := good
		d.Extensions = append([]string{}, good.Extensions...)
		fn(&d)
		return d
	}
	for name, drops := range map[string][]FileDrop{
		"twice":         {good, good},
		"ID":            {change(func(d *FileDrop) { d.ID = "Bilder" })},
		"no endings":    {change(func(d *FileDrop) { d.Extensions = nil })},
		"ending":        {change(func(d *FileDrop) { d.Extensions[0] = "png" })},
		"capitals":      {change(func(d *FileDrop) { d.Extensions[0] = ".PNG" })},
		"no files":      {change(func(d *FileDrop) { d.MaxFiles = 0 })},
		"many files":    {change(func(d *FileDrop) { d.MaxFiles = maxDropFiles + 1 })},
		"no size":       {change(func(d *FileDrop) { d.MaxBytes = 0 })},
		"size too high": {change(func(d *FileDrop) { d.MaxBytes = maxDropBytes + 1 })},
	} {
		if err := plan(drops...); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// The window's description of an edition stays as it was.
	p, err := planEditions([]Edition{{ID: "basis", FileDrops: []FileDrop{good}}}, nil, AccessRequest{})
	if err != nil || !reflect.DeepEqual(p.editions, []EditionInfo{{ID: "basis", Name: "basis", Info: map[string]any{}, Modules: []string{}}}) {
		t.Errorf("%+v %v", p.editions, err)
	}
}
