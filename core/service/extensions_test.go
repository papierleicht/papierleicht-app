package service

import (
	"crypto/ed25519"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/extension/notes"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func TestModulesAddHintsAuditTablesAndProcedureSections(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir(), notes.New())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	d := testDraft()
	if _, err = notes.Save(s.store, notes.Note{ID: "n1", Day: d.IssueDate, Text: "Lieferung erst nach Zahlung", File: []byte("Foto")}); err != nil {
		t.Fatal(err)
	}
	checked, err := s.ValidateInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	var hint *model.ValidationIssue
	for i, issue := range checked.Validation.Issues {
		if issue.RuleID == "EXT-NOTES" {
			hint = &checked.Validation.Issues[i]
		}
	}
	if checked.Validation.State != "valid" || hint == nil || hint.Severity != "information" || !strings.Contains(hint.Message, "Lieferung erst nach Zahlung") {
		t.Fatalf("validation %+v", checked.Validation)
	}
	// A hint never blocks the invoice.
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := notes.Journal(s.store.DB()); len(got) != 1 || !strings.HasPrefix(got[0], "issued "+issued.Draft.ID) {
		t.Fatalf("journal %v", got)
	}

	records, err := s.AuditRecords("2026-09-01", "2026-09-30")
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, table := range records.Tables() {
		if table.Name == "Notizen" {
			found = len(table.Rows) == 1 && table.Rows[0][1] == "09.09.2026" && table.Rows[0][3] != ""
		}
	}
	if !found {
		t.Fatal("the module's table is missing from the audit data")
	}
	empty, err := s.AuditRecords("2026-01-01", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range empty.Tables() {
		if table.Name == "Notizen" && len(table.Rows) != 0 {
			t.Fatal("rows outside the period")
		}
	}
	target := filepath.Join(t.TempDir(), "export.zip")
	if _, err = s.WriteAuditPackage(target, "2026-09-01", "2026-09-30", nil, nil); err != nil {
		t.Fatal(err)
	}
	files := readZip(t, target)
	if !strings.Contains(string(files["ext_notes_note.csv"]), "Lieferung erst nach Zahlung") || !strings.Contains(string(files["index.xml"]), "ext_notes_note.csv") {
		t.Fatal("the module's table is missing from the export")
	}

	_, key, _ := ed25519.GenerateKey(nil)
	audit := NewAuditService(s, &fakeAuditRemote{key: key})
	if err = s.store.SaveProcedureProfile(store.ProcedureProfile{Responsible: "Inhaberin", PaperReceipts: "none"}); err != nil {
		t.Fatal(err)
	}
	body, err := audit.procedureBody(1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "<h3>Notizen</h3>") || !strings.Contains(body, "<p>Jede Änderung steht im Änderungsprotokoll.</p>") || !strings.Contains(body, "Notiz_ID, Datum, Text, Datei_SHA256") {
		t.Fatal("the module's section is missing from the Verfahrensdokumentation")
	}
}
