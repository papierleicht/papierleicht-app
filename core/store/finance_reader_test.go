package store

import "testing"

func TestModulesReadTheFinanceSettings(t *testing.T) {
	s := openTest(t)
	f, err := Records(s.db).FinanceSettings()
	if err != nil || f.TaxBasis != "soll" || f.Balances == nil {
		t.Fatalf("default %+v %v", f, err)
	}
	f.TaxBasis = "ist"
	if _, err = s.SaveFinanceSettings(f); err != nil {
		t.Fatal(err)
	}
	if f, err = Records(s.db).FinanceSettings(); err != nil || f.TaxBasis != "ist" {
		t.Fatalf("saved %+v %v", f, err)
	}
	if g, err := s.FinanceSettings(); err != nil || g.TaxBasis != "ist" {
		t.Fatalf("store %+v %v", g, err)
	}
}
