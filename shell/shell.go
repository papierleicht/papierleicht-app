// Package shell is the desktop app as a library: Run opens the window of
// papierleicht with the options of a program. The app itself runs it without
// editions; another program can add editions, sets of modules with tables of
// their own (see package papierleicht.de/core/extension) and actions their
// pages call (see service.Module and InvoiceService.CallModule).
//
// Each edition must bring every module its modules require; Run and Open
// check that, and the modules themselves, before access is decided, so an
// edition's access never makes the start fail.
//
// The window lists the running editions through EditionService.Editions.
// Which editions run, and whether they may change data, Options.Access
// decides once at start; a change takes effect at the next start.
//
// AccessRequest.Account gives the program the user's account at the account
// server: the device ID, the server's public key and requests of its own as
// the signed-in user (Account.Call). The program may keep it beyond Access.
//
// Edition.FileDrops names the places of an edition's pages that take files
// the user drops from the file manager.
//
// EXPERIMENTAL, like package extension: the interface may still change in
// any version.
package shell

import (
	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/app"
)

// The types live in the app, so its bindings and build settings stay where
// they are; shell only exports them.
type (
	Options       = app.Options
	Updates       = app.Updates
	Edition       = app.Edition
	FileDrop      = app.FileDrop
	AccessRequest = app.AccessRequest
	AccessMode    = app.AccessMode
	EditionAccess = app.EditionAccess
	EditionInfo   = app.EditionInfo
	Account       = app.Account
	AccountError  = app.AccountError
)

// Modes of an edition's access.
const (
	AccessOff      = app.AccessOff
	AccessFull     = app.AccessFull
	AccessReadOnly = app.AccessReadOnly
)

// Run starts the app and returns when its last window closed. Errors at
// start end the process.
func Run(o Options) { app.Run(o) }

// Open decides which editions run and opens the company data in
// o.DataDir as Run does, without a window, so a program can test its
// editions. It needs o.DataDir and never opens the user's own data. The
// caller closes the service.
func Open(o Options) (*service.InvoiceService, []EditionInfo, error) { return app.Open(o) }
