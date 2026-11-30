package store

import (
	"encoding/json"
	"testing"
)

// On the server every change names who made it; the desktop writes no actor
// and its chains keep the hashes they had before actors existed.
func TestTheChangeLogNamesWhoActedThroughAView(t *testing.T) {
	s := openTest(t)
	mustSave(t, s, expenseOn("2026-03-01", "Papierhandel"))
	mustSave(t, s.As("anna@example.org"), expenseOn("2026-03-02", "Bürobedarf"))

	entries, err := s.AuditEntries(AuditFilter{Object: AuditExpense})
	if err != nil {
		t.Fatal(err)
	}
	// Newest first.
	if len(entries) != 2 || entries[0].Actor != "anna@example.org" || entries[1].Actor != "" {
		t.Fatalf("entries %+v", entries)
	}
	old := entries[1]
	raw, _ := json.Marshal([]any{old.Seq, old.At, old.Action, old.Object, old.ObjectID, old.Label,
		old.Reason, old.Before, old.After, old.Sum, old.Version, old.Previous})
	if old.Hash != sumOf(raw) {
		t.Fatal("an entry without actor must keep the hash it had before actors existed")
	}
	if r := verified(t, s); !r.OK {
		t.Fatalf("problems: %+v", r.Problems)
	}

	// Changing the actor afterwards breaks the chain.
	if _, err = s.db.Exec(`DROP TRIGGER audit_log_immutable_update; UPDATE audit_log SET actor='bob@example.org' WHERE actor<>''`); err != nil {
		t.Fatal(err)
	}
	if r := verified(t, s); r.OK {
		t.Fatal("a changed actor must break the chain")
	}
}
