package service

import (
	"papierleicht.de/core/gdpdu"
	"papierleicht.de/core/store"
)

// What follows is for the program around the services (the desktop's audit,
// backup and reset), not for its user interface.

// Store is the store the services write to.
//
//wails:ignore
func (s *InvoiceService) Store() *store.Store { return s.store }

// AuditRecords are the records of a period, as the audit tools read them.
type AuditRecords = auditRecords

// AuditView is a table prepared for filtering and sorting.
type AuditView = auditView

// Tables lists the tables of the records for the tax office.
func (r auditRecords) Tables() []gdpdu.Table { return r.tables(fileNames{}) }

// AuditViewOf prepares a table for the audit view.
func AuditViewOf(t gdpdu.Table) AuditView { return viewOf(t) }

// AuditRecords collects the records of a period.
//
//wails:ignore
func (s *InvoiceService) AuditRecords(from, to string) (AuditRecords, error) {
	return s.auditRecords(from, to)
}

// WriteAuditPackage writes the package for the tax office.
//
//wails:ignore
func (s *InvoiceService) WriteAuditPackage(target, from, to string, procedure, report []byte) (AuditExportResult, error) {
	return s.writeAuditPackage(target, from, to, procedure, report)
}

// InRange reports whether a date lies in a period; an empty date never does.
func InRange(date, from, to string) bool { return inRange(date, from, to) }

// SetMailReadOnly keeps mail from changing anything while an auditor looks
// at the data.
//
//wails:ignore
func (s *InvoiceService) SetMailReadOnly(on bool) error {
	if s.mail == nil {
		return nil
	}
	return s.mail.SetReadOnly(on)
}

// SetMail lets the invoice service send through the mail service.
//
//wails:ignore
func (s *InvoiceService) SetMail(m *MailService) { s.mail = m.mail }

// AnchorTable is the table of the receipts for the change log.
func (r auditRecords) AnchorTable(anchors []store.AuditAnchor) gdpdu.Table {
	return r.anchorTable(anchors)
}

// ReadReceivedDrop reads the files dropped on the window for the inbox.
func ReadReceivedDrop(paths []string) any { return readReceivedDrop(paths) }

// ReadCSVDrop reads the bank statements dropped on the window.
func ReadCSVDrop(paths []string) any { return readCSVDrop(paths) }
