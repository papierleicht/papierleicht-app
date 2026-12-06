package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func TestAuditExportListsWhatTheFinalInvoiceTookOver(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")
	final, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID, a2.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	records, err := s.auditRecords("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	var removals []string
	for _, table := range records.tables(fileNames{}) {
		if table.File == tableRemovals+".csv" {
			for _, row := range table.Rows {
				removals = append(removals, strings.Join(row, "|"))
			}
		}
	}
	if len(removals) != 2 {
		t.Fatalf("rows of the table: %v", removals)
	}
	for _, want := range []string{final.Draft.ID + "|" + a1.Draft.ID + "|1|AR-1|Schlussrechnung|S|19.00|3000.00|570.00|3570.00|", "|AR-2|Schlussrechnung|||0.00|0.00|0.00||2380.00"} {
		if !strings.Contains(strings.Join(removals, "\n"), want) {
			t.Errorf("no row with %q in %v", want, removals)
		}
	}
	// A year without such an invoice has no such table.
	plain := newTestService(t)
	issueNumbered(t, plain, "RE-1")
	recs, err := plain.auditRecords("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range recs.tables(fileNames{}) {
		if table.File == tableRemovals+".csv" {
			t.Error("the table appears without a final invoice")
		}
	}
}
