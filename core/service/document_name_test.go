package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

// A Stornorechnung is exported, mailed and titled as one, not as "Gutschrift".
func TestCorrectionCarriesItsNameIntoFiles(t *testing.T) {
	s := newTestService(t)
	t.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", t.TempDir())
	original := issueNumbered(t, s, "RE-2026-12-0001")
	draft, err := s.CorrectInvoice(original.Draft.ID, model.PurposeCancel, "")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := s.IssueInvoice(draft.Draft)
	if err != nil {
		t.Fatal(err)
	}
	export, err := s.store.InvoiceExport(issued.Draft.ID)
	if err != nil || !strings.Contains(export.PDFPath, "Stornorechnung-") {
		t.Fatalf("export %q %v", export.PDFPath, err)
	}
	html, err := s.InvoiceDocumentHTML(issued.Draft)
	if err != nil || !strings.Contains(html, "Stornorechnung") || strings.Contains(html, ">Gutschrift<") {
		t.Fatalf("sheet title wrong: %v", err)
	}
	if got := sheetTitle(model.InvoiceDraft{Kind: "credit-note"}); got != "" {
		t.Fatalf("a credit note issued before purposes keeps its title, got %q", got)
	}
}
