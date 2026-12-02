package store

import (
	"bytes"
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func issuedMarginInvoice(t *testing.T, s *Store, number string) model.InvoiceDraft {
	t.Helper()
	d := model.NewDraft()
	d.Number, d.IssueDate, d.DeliveryDate, d.DueDate = number, "2026-10-05", "2026-10-05", "2026-10-19"
	d.TaxTreatment = "margin-goods"
	d.Lines = []model.InvoiceLine{{ID: "car", Name: "Gebrauchtwagen", Quantity: "1", UnitPrice: "5000", TaxCategory: "E"}}
	saved, err := s.SaveInvoice(d, "5000")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := s.Issue(saved.ID, saved, "5000", func(model.InvoiceDraft) ([]byte, []byte, error) {
		return []byte("xml"), []byte("pdf"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return issued
}

func rawInvoice(t *testing.T, s *Store, id string) []byte {
	t.Helper()
	var raw []byte
	if err := s.db.QueryRow(`SELECT data FROM invoices WHERE id=?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

// Invoices issued before purchase sources were links keep the text form in
// the database; reading them gives the link, and nothing rewrites them.
func TestPurchaseSourceOfOlderInvoicesReadsAsLink(t *testing.T) {
	s := openTest(t)
	issued := issuedMarginInvoice(t, s, "RE-ALT-1")
	if _, err := s.db.Exec(`UPDATE invoices SET data=CAST(json_set(data,'$.lines[0].purchasePrice','4000.00','$.lines[0].purchaseSource','received:abc','$.lines[0].purchaseSourceLabel','Eingangsrechnung 7 · Händler') AS BLOB) WHERE id=?`, issued.ID); err != nil {
		t.Fatal(err)
	}
	stored := rawInvoice(t, s, issued.ID)
	got, err := s.Invoice(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := model.Link{Kind: model.LinkReceived, ID: "abc", Label: "Eingangsrechnung 7 · Händler"}
	if src := got.Lines[0].PurchaseSource; src == nil || *src != want || got.Lines[0].PurchasePrice != "4000.00" {
		t.Fatalf("line %+v", got.Lines[0])
	}
	uses, err := s.PurchaseSourceUses()
	if err != nil || len(uses["received:abc"]) != 1 || uses["received:abc"][0] != "RE-ALT-1" {
		t.Fatalf("uses %v %v", uses, err)
	}
	linking, err := s.InvoicesLinkingTo(model.LinkReceived, "abc")
	if err != nil || len(linking) != 1 || linking[0].ID != issued.ID || linking[0].Status != "issued" || linking[0].Invoice || len(linking[0].Lines) != 1 || linking[0].Lines[0] != "car" {
		t.Fatalf("linking %+v %v", linking, err)
	}
	if _, err = s.ExportBackup(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, rawInvoice(t, s, issued.ID)) {
		t.Fatal("reading rewrote the issued invoice")
	}
	backup, err := s.ExportBackup()
	if err != nil || !strings.Contains(backup, `"version": 10`) {
		t.Fatal("the text form alone needs no new backup version", err)
	}

	// A change writes the link and drops the text form, with a log entry.
	next := model.Link{Kind: model.LinkExpense, ID: "e1", Label: "Beleg B-3 · Privat"}
	if err = s.SetPurchasePrices(issued.ID, map[string]model.PurchaseAssignment{"car": {Price: "4100.00", Source: &next}}); err != nil {
		t.Fatal(err)
	}
	raw := string(rawInvoice(t, s, issued.ID))
	if strings.Contains(raw, "purchaseSource") || !strings.Contains(raw, `"purchaseLink":{"kind":"expense","id":"e1","label":"Beleg B-3 · Privat"}`) {
		t.Fatalf("stored %s", raw)
	}
	entries, err := s.AuditEntries(AuditFilter{Object: AuditInvoice})
	if err != nil {
		t.Fatal(err)
	}
	logged := false
	for _, e := range entries {
		logged = logged || e.Action == AuditChanged && strings.Contains(e.Before, `"kind":"received"`) && strings.Contains(e.After, `"id":"e1"`)
	}
	if !logged {
		t.Fatalf("log %+v", entries)
	}
	// Setting the same again changes nothing.
	if err = s.SetPurchasePrices(issued.ID, map[string]model.PurchaseAssignment{"car": {Price: "4100.00", Source: &next}}); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.AuditEntries(AuditFilter{Object: AuditInvoice}); len(again) != len(entries) {
		t.Fatal("an unchanged price was logged")
	}
	if linking, _ = s.InvoicesLinkingTo(model.LinkReceived, "abc"); len(linking) != 0 {
		t.Fatalf("old source still linked: %+v", linking)
	}
	verifyClean(t, s)
	if backup, err = s.ExportBackup(); err != nil || !strings.Contains(backup, `"version": 14`) {
		t.Fatal("a backup with links must say version 14", err)
	}
}

func TestInvoicesLinkingToARecord(t *testing.T) {
	s := openTest(t)
	project := model.Link{Kind: "ext:projects:project", ID: "p1", Label: "Projekt Umbau"}
	d := model.NewDraft()
	d.Customer.Name = "Kunde"
	d.Links = []model.Link{project}
	d.Lines = []model.InvoiceLine{
		{ID: "a", Name: "Leistung", Quantity: "1", UnitPrice: "10", Links: []model.Link{project, {Kind: "ext:other:thing", ID: "x", Label: "Unbekannt"}}},
		{ID: "b", Name: "Ware", Quantity: "1", UnitPrice: "10", PurchasePrice: "5", PurchaseSource: &model.Link{Kind: "ext:projects:item", ID: "p1"}},
	}
	draft, err := s.SaveInvoice(d, "20")
	if err != nil {
		t.Fatal(err)
	}
	issued := issuedMarginInvoice(t, s, "RE-2")
	if err = s.SetPurchasePrices(issued.ID, map[string]model.PurchaseAssignment{"car": {Price: "4000", Source: &model.Link{Kind: "ext:projects:item", ID: "p1", Label: "Ankauf"}}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.InvoicesLinkingTo(project.Kind, project.ID)
	if err != nil || len(got) != 1 || got[0].ID != draft.ID || got[0].Status != "draft" || !got[0].Invoice || len(got[0].Lines) != 1 || got[0].Lines[0] != "a" || got[0].CustomerName != "Kunde" {
		t.Fatalf("project %+v %v", got, err)
	}
	items, err := Records(s.db).InvoicesLinkingTo("ext:projects:item", "p1")
	if err != nil || len(items) != 2 || items[0].ID != issued.ID || items[0].Status != "issued" || items[1].Lines[0] != "b" {
		t.Fatalf("items %+v %v", items, err)
	}
	// A kind this program does not know stays as it was.
	read, err := s.Invoice(draft.ID)
	if err != nil || len(read.Lines[0].Links) != 2 || read.Lines[0].Links[1] != (model.Link{Kind: "ext:other:thing", ID: "x", Label: "Unbekannt"}) {
		t.Fatalf("links %+v %v", read.Lines[0].Links, err)
	}
	if none, _ := s.InvoicesLinkingTo(project.Kind, "p2"); len(none) != 0 {
		t.Fatalf("unrelated %+v", none)
	}
	// A link must name a record.
	d.ID, d.Links = draft.ID, []model.Link{{Kind: "ext:projects:project"}}
	if _, err = s.SaveInvoice(d, "20"); err == nil {
		t.Fatal("link without ID saved")
	}

	backup, err := s.ExportBackup()
	if err != nil || !strings.Contains(backup, `"version": 14`) {
		t.Fatal("version 14 expected", err)
	}
	b := openTest(t)
	if err = b.RestoreBackup(backup); err != nil {
		t.Fatal(err)
	}
	if again, _ := b.InvoicesLinkingTo(project.Kind, project.ID); len(again) != 1 {
		t.Fatalf("restored %+v", again)
	}
	verifyClean(t, b)
	if err = b.RestoreBackup(strings.Replace(backup, `"version": 14`, `"version": 18`, 1)); err == nil {
		t.Fatal("restored a backup of a newer format")
	}
}
