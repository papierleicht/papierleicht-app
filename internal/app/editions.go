package app

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/pdfinvoice"
	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/account"
	"papierleicht.de/e-rechnung-studio/internal/updatesign"
)

// Package shell exports what follows for programs that build the app with
// modules of their own. EXPERIMENTAL, like package extension: it may still
// change in any version.

// Options configure Run. Empty fields keep the app's own behaviour.
type Options struct {
	// Assets is the built frontend (frontend/dist).
	Assets fs.FS
	// Version is the product version, as in version.txt.
	Version string
	// ReleaseNotes holds the German release notes, <version>.md.
	ReleaseNotes fs.FS
	// DataDir holds the company data. Empty is the app's folder in the
	// user's configuration directory, or E_RECHNUNG_STUDIO_DATA_DIR.
	DataDir string
	// Updates is where updates come from.
	Updates Updates
	// Editions are the sets of modules the program brings.
	Editions []Edition
	// Access decides once at start, before the data is opened, which
	// editions run and how, by edition ID. An edition it leaves out does
	// not run; IDs of editions the program does not bring are ignored.
	// Without Access every edition runs in full. Access cannot change while
	// the app runs: a change takes effect at the next start.
	Access func(AccessRequest) map[string]EditionAccess
}

// Updates name the source of updates. Empty fields are this app's own: its
// GitHub repository and the key its releases are signed with. Either way the
// app asks its account server first, when one is set, and GitHub only when
// that fails.
type Updates struct {
	// Repository is the GitHub repository "owner/name" of the releases.
	Repository string
	// PublicKey is the base64 Ed25519 key that signs the packages.
	PublicKey string
	// Accept, when set, decides whether the app offers a release it found:
	// its version and the day it was published. A release it refuses counts
	// as no update, and the app stays at the version it runs. A program
	// whose license covers updates up to a day passes them here, so the
	// updater never installs a version that program would not run.
	Accept func(version string, published time.Time) bool
}

// acceptedOnly hides the releases accept refuses: for the updater the
// source then has no update.
type acceptedOnly struct {
	updater.Provider
	accept func(version string, published time.Time) bool
}

func (p acceptedOnly) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	r, err := p.Provider.Check(ctx, req)
	if err != nil || r == nil || p.accept(r.Version, r.PublishedAt) {
		return r, err
	}
	return nil, nil
}

func (p acceptedOnly) Download(ctx context.Context, r *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return p.Provider.Download(ctx, r, dst, onProgress)
}

// accepting wraps the providers with accept; nil leaves them as they are.
func accepting(providers []updater.Provider, accept func(string, time.Time) bool) []updater.Provider {
	if accept == nil {
		return providers
	}
	out := make([]updater.Provider, len(providers))
	for i, p := range providers {
		out[i] = acceptedOnly{Provider: p, accept: accept}
	}
	return out
}

// Edition is a set of modules a program brings. A module that several
// editions bring is registered once; the first edition's description of it
// counts.
type Edition struct {
	// ID follows the rules of a module ID (see package extension).
	ID   string
	Name string
	// Modules are the edition's modules with their actions. An edition
	// must bring every module its modules require (Requires), even one
	// that another edition brings as well.
	Modules []service.Module
	// DocumentColors are the colors of the documents (invoices, letters,
	// the edition's own) while the edition runs; empty fields keep the
	// app's. If several running editions set colors, the first one's count.
	DocumentColors pdfinvoice.Colors
	// FileDrops are the places on the edition's pages that take files the
	// user drops.
	FileDrops []FileDrop
}

// AccessRequest is what Access decides on. Fields may be added.
type AccessRequest struct {
	// DataDir is the folder of the company data.
	DataDir string
	// Version is the product version.
	Version string
	// Account is the user's account at the account server. Run always sets
	// it, also when no account server is set up: DeviceID works, SignedIn
	// is false and Call fails. Open leaves it nil, so tests never touch
	// the keychain. The program may keep it and use it later, in an action
	// of a module, say. Access itself should not wait for the network: the
	// app does not start until it returns.
	Account Account
}

// Account is the user's account at the account server, for a program's own
// requests. It is safe for concurrent use.
type Account interface {
	// DeviceID is the stable, non-secret ID of this installation.
	DeviceID() string
	// DeviceName names this device in the account's device list.
	DeviceName() string
	// PublicKey is the key the account server signs with; nil when none is
	// set up.
	PublicKey() ed25519.PublicKey
	// SignedIn reports whether this device holds a session, so Call can
	// send requests. It never touches the network.
	SignedIn() bool
	// Call sends a JSON request to path on the account server as the
	// signed-in user and decodes the JSON answer into out (nil: ignore it).
	// path begins with "/" and may carry a query; it never names another
	// host. The request ends after 30 seconds at the latest. Without a
	// session Call fails without network access. An answer that is not a
	// success is an *AccountError with the HTTP status and the German
	// message the app shows; a rejected session (401) reads as an expired
	// sign-in. When the server cannot be reached or fails (5xx), the error
	// is not an *AccountError.
	Call(ctx context.Context, method, path string, in, out any) error
}

// AccountError is an answer of the account server that is not a success:
// Status is the HTTP status and Message the server's German text, which
// Error returns; without one, Error names the status in German.
type AccountError = account.APIError

// AccessMode says whether an edition runs and whether it may change data.
type AccessMode int

const (
	// AccessOff: the edition does not run. Its modules are not registered;
	// the tables an earlier start created stay untouched and are backed up
	// with the rest of the data.
	AccessOff AccessMode = iota
	// AccessFull: the edition runs.
	AccessFull
	// AccessReadOnly: the edition runs, but the writing actions of its
	// modules are refused. Their hooks still follow the core's work.
	AccessReadOnly
)

// EditionAccess is the access of one edition.
type EditionAccess struct {
	Mode AccessMode
	// Info goes unchanged to the edition's pages (see EditionService).
	Info map[string]any
}

// EditionInfo describes a running edition for its pages.
type EditionInfo struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	ReadOnly bool           `json:"readOnly"`
	Info     map[string]any `json:"info"`
	// Modules are the IDs of the edition's modules.
	Modules []string `json:"modules"`
}

// EditionService tells the window which editions run and reads the files
// dropped on their pages.
type EditionService struct {
	editions []EditionInfo
	drops    *fileDrops
}

// Editions lists the running editions; the app itself has none.
func (s *EditionService) Editions() []EditionInfo {
	if s == nil || s.editions == nil {
		return []EditionInfo{}
	}
	return s.editions
}

// DroppedFile reads a file the user just dropped on a place of a running
// edition, once. The event of the drop brought the token.
func (s *EditionService) DroppedFile(token string) ([]byte, error) {
	if s == nil || s.drops == nil {
		return nil, errDropGone
	}
	return s.drops.read(token)
}

// editionPlan is what runs: the modules to register, those of them that are
// read-only, and the running editions.
type editionPlan struct {
	modules  []service.Module
	readOnly []string
	editions []EditionInfo
	// colors are the document colors of the first running edition with any.
	colors pdfinvoice.Colors
}

// planEditions checks the editions, asks access once and collects the
// modules of the running editions. The checks do not depend on access: an
// error is always one of the program. A module is read-only only when every
// running edition that brings it is.
func planEditions(editions []Edition, access func(AccessRequest) map[string]EditionAccess, req AccessRequest) (editionPlan, error) {
	ids := map[string]bool{}
	for _, e := range editions {
		if !extension.ValidID(e.ID) {
			return editionPlan{}, fmt.Errorf("edition %q: the ID must be 2 to 16 lowercase letters or digits, beginning with a letter", e.ID)
		}
		if ids[e.ID] {
			return editionPlan{}, fmt.Errorf("edition %s: named twice", e.ID)
		}
		ids[e.ID] = true
		modules := map[string]bool{}
		if err := e.DocumentColors.Check(); err != nil {
			return editionPlan{}, fmt.Errorf("edition %s: %w", e.ID, err)
		}
		drops := map[string]bool{}
		for _, d := range e.FileDrops {
			if err := d.validate(); err != nil {
				return editionPlan{}, fmt.Errorf("edition %s: %w", e.ID, err)
			}
			if drops[d.ID] {
				return editionPlan{}, fmt.Errorf("edition %s: file drop %s named twice", e.ID, d.ID)
			}
			drops[d.ID] = true
		}
		exts := make([]extension.Extension, 0, len(e.Modules))
		for _, m := range e.Modules {
			if err := m.Validate(); err != nil {
				return editionPlan{}, fmt.Errorf("edition %s: %w", e.ID, err)
			}
			exts = append(exts, m.Extension)
			if modules[m.ID] {
				return editionPlan{}, fmt.Errorf("edition %s: module %s named twice", e.ID, m.ID)
			}
			modules[m.ID] = true
		}
		// Each edition brings what its modules require, so no choice of
		// access can leave a running module without one it builds on.
		for _, m := range e.Modules {
			for _, r := range m.Requires {
				if !modules[r] {
					return editionPlan{}, fmt.Errorf("edition %s: module %s requires module %s, which the edition does not bring", e.ID, m.ID, r)
				}
			}
		}
		if _, err := extension.Order(exts); err != nil {
			return editionPlan{}, fmt.Errorf("edition %s: %w", e.ID, err)
		}
	}
	var grants map[string]EditionAccess
	if access != nil && len(editions) > 0 {
		grants = access(req)
	}
	var plan editionPlan
	registered := map[string]bool{}
	writable := map[string]bool{}
	for _, e := range editions {
		mode := AccessFull
		var info map[string]any
		if access != nil {
			mode, info = grants[e.ID].Mode, grants[e.ID].Info
		}
		if mode != AccessFull && mode != AccessReadOnly {
			continue
		}
		if info == nil {
			info = map[string]any{}
		}
		name := strings.TrimSpace(e.Name)
		if name == "" {
			name = e.ID
		}
		running := EditionInfo{ID: e.ID, Name: name, ReadOnly: mode == AccessReadOnly, Info: info, Modules: []string{}}
		for _, m := range e.Modules {
			running.Modules = append(running.Modules, m.ID)
			if !registered[m.ID] {
				registered[m.ID] = true
				plan.modules = append(plan.modules, m)
			}
			writable[m.ID] = writable[m.ID] || mode == AccessFull
		}
		plan.editions = append(plan.editions, running)
		if plan.colors == (pdfinvoice.Colors{}) {
			plan.colors = e.DocumentColors
		}
	}
	for _, m := range plan.modules {
		if !writable[m.ID] {
			plan.readOnly = append(plan.readOnly, m.ID)
		}
	}
	return plan, nil
}

// openData decides which editions run, with acct in the request, and opens
// the company data in dataDir with their modules.
func openData(dataDir string, o Options, acct Account) (*InvoiceService, []EditionInfo, error) {
	plan, err := planEditions(o.Editions, o.Access, AccessRequest{DataDir: dataDir, Version: strings.TrimSpace(o.Version), Account: acct})
	if err != nil {
		return nil, nil, err
	}
	// The documents take the colors of the running edition, the app's without one.
	if err := pdfinvoice.SetColors(plan.colors); err != nil {
		return nil, nil, err
	}
	invoices, err := service.NewInvoiceServiceWithModules(dataDir, plan.modules, plan.readOnly...)
	if err != nil {
		return nil, nil, err
	}
	return invoices, plan.editions, nil
}

// Open decides which editions run and opens the company data the way Run
// does, without a window, for tests of an edition. It needs o.DataDir: it
// never opens the user's own data. It creates no account and leaves the
// keychain alone: AccessRequest.Account is nil.
func Open(o Options) (*InvoiceService, []EditionInfo, error) {
	if strings.TrimSpace(o.DataDir) == "" {
		return nil, nil, fmt.Errorf("open: no data directory")
	}
	return openData(o.DataDir, o, nil)
}

// settings are the values Run uses where Options may leave a field empty.
type settings struct {
	dataDir    string
	repository string
	updateKey  ed25519.PublicKey
	accept     func(version string, published time.Time) bool
}

func resolve(o Options) (settings, error) {
	var s settings
	var err error
	if s.dataDir = o.DataDir; s.dataDir == "" {
		if s.dataDir, err = defaultDataDir(); err != nil {
			return s, err
		}
	}
	if s.repository = o.Updates.Repository; s.repository == "" {
		s.repository = releaseRepository
	}
	key := o.Updates.PublicKey
	if key == "" {
		key = updatesign.PublicKey
	}
	if s.updateKey, err = updatesign.ParsePublicKey(key); err != nil {
		return s, err
	}
	s.accept = o.Updates.Accept
	return s, nil
}
