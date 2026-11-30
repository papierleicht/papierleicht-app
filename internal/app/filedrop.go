package app

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"papierleicht.de/core/extension"
)

// FileDrop is a place on an edition's pages where the user may drop files
// from the system's file manager. The window names the files of a drop to the
// page (fileDrop in @papierleicht/app); it reads a file's content only when
// the page asks for it, and only of files the user just dropped on a place of
// a running edition.
type FileDrop struct {
	// ID follows the rules of a module ID (see package extension).
	ID string
	// Extensions are the file name endings the place takes, such as ".pdf",
	// in lower case. Files with others are named to the page, never read.
	Extensions []string
	// MaxFiles bounds the files of one drop, MaxBytes the size of each.
	MaxFiles int
	MaxBytes int64
}

// Limits of what an edition may ask for.
const (
	maxDropFiles = 100
	maxDropBytes = 64 << 20
)

var dropExtension = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

func (d FileDrop) validate() error {
	if !extension.ValidID(d.ID) {
		return fmt.Errorf("file drop %q: the ID must be 2 to 16 lowercase letters or digits, beginning with a letter", d.ID)
	}
	if len(d.Extensions) == 0 {
		return fmt.Errorf("file drop %s: no file name endings", d.ID)
	}
	for _, e := range d.Extensions {
		if !dropExtension.MatchString(e) {
			return fmt.Errorf("file drop %s: file name ending %q", d.ID, e)
		}
	}
	if d.MaxFiles < 1 || d.MaxFiles > maxDropFiles || d.MaxBytes < 1 || d.MaxBytes > maxDropBytes {
		return fmt.Errorf("file drop %s: at most %d files of %d bytes", d.ID, maxDropFiles, maxDropBytes)
	}
	return nil
}

// dropElement is the ID of the element that takes a drop.
func dropElement(edition, drop string) string { return "edition-drop-" + edition + "-" + drop }

// Problems of a dropped file, for the page to word.
const (
	dropNoFile     = "folder"
	dropType       = "type"
	dropSize       = "size"
	dropUnreadable = "unreadable"
)

// droppedFile names a file of a drop to the page: without a problem it can be
// read once with its token.
type droppedFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Token   string `json:"token"`
	Problem string `json:"problem"`
}

// editionDrop is the event of a drop. More counts the files beyond the limit
// of the place.
type editionDrop struct {
	Edition string        `json:"edition"`
	Target  string        `json:"target"`
	Files   []droppedFile `json:"files"`
	More    int           `json:"more"`
}

const editionDropEvent = "edition:file-drop"

// offered is a file the user dropped, waiting to be read.
type offered struct {
	token string
	path  string
	info  os.FileInfo
	max   int64
	until time.Time
}

// How long and how many dropped files wait to be read.
const (
	dropWait    = 15 * time.Minute
	dropWaiting = 3 * maxDropFiles
)

// fileDrops takes drops on the places of the running editions.
type fileDrops struct {
	places map[string]dropPlace
	now    func() time.Time

	mu      sync.Mutex
	waiting []offered
}

type dropPlace struct {
	edition string
	FileDrop
}

// newFileDrops collects the places of the running editions.
func newFileDrops(editions []Edition, running []EditionInfo) *fileDrops {
	d := &fileDrops{places: map[string]dropPlace{}, now: time.Now}
	for _, e := range editions {
		if !slices.ContainsFunc(running, func(r EditionInfo) bool { return r.ID == e.ID }) {
			continue
		}
		for _, drop := range e.FileDrops {
			d.places[dropElement(e.ID, drop.ID)] = dropPlace{edition: e.ID, FileDrop: drop}
		}
	}
	return d
}

// take answers with the event of a drop on an element; ok is false for an
// element that is no place of a running edition. It looks at the files, but
// reads none.
func (d *fileDrops) take(element string, paths []string) (editionDrop, bool) {
	place, ok := d.places[element]
	if !ok {
		return editionDrop{}, false
	}
	event := editionDrop{Edition: place.edition, Target: place.ID, Files: []droppedFile{}}
	if len(paths) > place.MaxFiles {
		event.More = len(paths) - place.MaxFiles
		paths = paths[:place.MaxFiles]
	}
	for _, path := range paths {
		event.Files = append(event.Files, d.offer(place, path))
	}
	return event, true
}

func (d *fileDrops) offer(place dropPlace, path string) droppedFile {
	f := droppedFile{Name: filepath.Base(path)}
	// Lstat: a link is no file the user dropped, it may lead anywhere.
	info, err := os.Lstat(path)
	switch {
	case err != nil || !filepath.IsAbs(path):
		f.Problem = dropUnreadable
	case !info.Mode().IsRegular():
		f.Problem = dropNoFile
	case !slices.Contains(place.Extensions, strings.ToLower(filepath.Ext(path))):
		f.Size, f.Problem = info.Size(), dropType
	case info.Size() == 0 || info.Size() > place.MaxBytes:
		f.Size, f.Problem = info.Size(), dropSize
	default:
		f.Size, f.Token = info.Size(), rand.Text()
		d.mu.Lock()
		defer d.mu.Unlock()
		d.waiting = append(d.waiting, offered{token: f.Token, path: path, info: info, max: place.MaxBytes, until: d.now().Add(dropWait)})
		d.waiting = slices.DeleteFunc(d.waiting, func(o offered) bool { return d.now().After(o.until) })
		if n := len(d.waiting) - dropWaiting; n > 0 {
			d.waiting = slices.Delete(d.waiting, 0, n)
		}
	}
	return f
}

var (
	errDropGone       = errors.New("Diese Datei wurde nicht gerade abgelegt. Zieh sie noch einmal hierher.")
	errDropUnreadable = errors.New("Die Datei lässt sich nicht lesen. Prüfe, ob es sie noch gibt und ob du sie öffnen darfst.")
)

// read answers with the content of a dropped file, once: the file it was when
// dropped, not larger than its place takes.
func (d *fileDrops) read(token string) ([]byte, error) {
	d.mu.Lock()
	at := slices.IndexFunc(d.waiting, func(o offered) bool { return o.token == token && !d.now().After(o.until) })
	if at < 0 {
		d.mu.Unlock()
		return nil, errDropGone
	}
	o := d.waiting[at]
	d.waiting = slices.Delete(d.waiting, at, at+1)
	d.mu.Unlock()
	if info, err := os.Lstat(o.path); err != nil || !os.SameFile(info, o.info) {
		return nil, errDropUnreadable
	}
	file, err := os.Open(o.path)
	if err != nil {
		return nil, errDropUnreadable
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || !os.SameFile(info, o.info) {
		return nil, errDropUnreadable
	}
	data, err := io.ReadAll(io.LimitReader(file, o.max+1))
	if err != nil || len(data) == 0 || int64(len(data)) > o.max {
		return nil, errDropUnreadable
	}
	return data, nil
}
