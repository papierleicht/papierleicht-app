package store

import (
	"encoding/json"
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func TestItemAttributesNeedBackupVersion14(t *testing.T) {
	for name, place := range map[string]func(s *Store, d model.InvoiceDraft) error{
		"invoice": func(s *Store, d model.InvoiceDraft) error { _, err := s.SaveInvoice(d, "10"); return err },
		"quote": func(s *Store, d model.InvoiceDraft) error {
			_, err := s.SaveQuote(model.Quote{Status: "draft", ValidUntil: "2026-12-31", Document: d}, "10")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := openTest(t)
			d := model.NewDraft()
			d.Lines = []model.InvoiceLine{{ID: "a", Name: "Gerät", Quantity: "1", UnitPrice: "10"}}
			if err := place(s, d); err != nil {
				t.Fatal(err)
			}
			if backup, _ := s.ExportBackup(); !strings.Contains(backup, `"version": 10`) {
				t.Fatal("version raised without attributes")
			}
			s = openTest(t)
			d.Lines[0].Attributes = []model.LineAttribute{{Name: "Seriennummer", Value: "SN-1"}}
			if err := place(s, d); err != nil {
				t.Fatal(err)
			}
			backup, err := s.ExportBackup()
			if err != nil || !strings.Contains(backup, `"version": 14`) {
				t.Fatal("attributes need version 14", err)
			}
			var doc backupDocument
			if err = json.Unmarshal([]byte(backup), &doc); err != nil || !linesExtended(doc) {
				t.Fatal(err)
			}
		})
	}
}
