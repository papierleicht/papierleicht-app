package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/usagestats"
)

func TestSavingSettingsOffForgetsUsageCounters(t *testing.T) {
	s, err := service.NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	file := filepath.Join(t.TempDir(), usagestats.DetailsFileName)
	helping := true
	usage = &usagestats.Recorder{File: file, Enabled: func() bool { return helping }}
	t.Cleanup(func() { usage = nil })

	settings, err := s.Store().AppSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ImprovementStatistics = true
	settings.ExportDirectory = t.TempDir()
	saved, err := s.SaveAppSettings(settings)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.StatisticsAsked {
		t.Fatal("turning the help on did not answer the one-time question")
	}
	(&UsageService{recorder: usage}).RecordArea("invoices")
	(&UsageService{recorder: usage}).RecordArea("nicht-im-menue")
	(&UsageService{recorder: usage}).RecordHint("begriff", "reverse-charge")
	(&UsageService{recorder: usage}).RecordHint("pruefregel", "br-de-15")
	(&UsageService{recorder: usage}).RecordHint("pruefregel_empfang", "br-co-10")
	(&UsageService{recorder: usage}).RecordHint("kunde", "mustermann")
	(&UsageService{recorder: usage}).RecordHint("begriff", "Max Mustermann")
	recordUse("rechnung_pdf")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"bereich:invoices":1`, `"funktion:rechnung_pdf":1`, `"begriff:reverse-charge":1`, `"pruefregel:br-de-15":1`, `"pruefregel_empfang:br-co-10":1`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("counters %s miss %s", raw, want)
		}
	}
	if strings.Contains(string(raw), "nicht-im-menue") || strings.Contains(string(raw), "ustermann") {
		t.Fatalf("unknown area or hint counted: %s", raw)
	}

	helping = false
	settings.ImprovementStatistics = false
	if _, err := s.SaveSettings(settings, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("counters kept after saving the setting off: %v", err)
	}
}
