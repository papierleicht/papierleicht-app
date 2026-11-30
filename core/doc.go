// Package core is the shared business core of papierleicht: e-invoice formats,
// validation, PDF output, the SQLite store with its change log, exports and
// tax forms. The desktop app and other papierleicht programs build on it.
//
// The core knows no user interface and no web framework; each program wraps it
// in its own shell. Its packages live in the subdirectories of this module.
//
// Modules from outside this repository can add tables and follow the core's
// work through package extension (experimental). The store keeps, backs up
// and restores their data even in a program that does not include them.
// service.Module adds the actions their pages call through
// InvoiceService.CallModule, in every program the same way.
// pdfinvoice.RenderDocument (experimental as well) sets their letters and
// forms in the look of the invoices.
package core
