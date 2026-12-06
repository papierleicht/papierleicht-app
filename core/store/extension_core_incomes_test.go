package store

import (
	"database/sql"
	"errors"
	"testing"
)

// Modules read the incomes without an invoice through Records, cancelled
// ones included, newest first, and one by its ID.
func TestCoreReaderIncomes(t *testing.T) {
	s := openTest(t)
	older, err := s.AddIncome(Income{Kind: IncomeRefund, Date: "2026-12-02", Partner: "Autoteile Krämer", Gross: "120", TaxRate: "19", Category: "waren",
		PaidWith: PaidCash, Note: "Batterie zurückgegeben", SelfProof: true, ProofReason: "Rückgabebeleg verloren"}, anyCategory)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := s.AddIncome(Income{Kind: IncomeOther, Date: "2026-12-03", Partner: "Autohaus Nord", Gross: "300", TaxRate: "19",
		PaidWith: PaidBank, Note: "Provision", SelfProof: true, ProofReason: "mündlich vereinbart"}, anyCategory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CancelIncome(newer.ID, "falsch erfasst"); err != nil {
		t.Fatal(err)
	}
	list, err := Records(s.db).Incomes()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != newer.ID || list[0].CancelledAt == "" || list[1].ID != older.ID {
		t.Fatalf("incomes %+v", list)
	}
	x, err := Records(s.db).Income(older.ID)
	if err != nil {
		t.Fatal(err)
	}
	if x.Kind != IncomeRefund || x.Way() != PaidCash || x.Gross != "120.00" || x.Number == "" || x.Number != older.Number || x.Attachment != nil {
		t.Fatalf("income %+v", x)
	}
	if _, err = Records(s.db).Income("inc-unknown"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unknown income: %v", err)
	}
}
