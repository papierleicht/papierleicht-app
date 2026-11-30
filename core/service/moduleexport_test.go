package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

// openedHost records what the services asked the program to open.
type openedHost struct{ opened []string }

func (h *openedHost) OpenFile(path string) error {
	h.opened = append(h.opened, path)
	return nil
}

func exportService(t *testing.T) (*InvoiceService, string) {
	t.Helper()
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	dir := filepath.Join(t.TempDir(), "Ablage")
	if _, err = s.SaveAppSettings(model.AppSettings{ExportDirectory: dir}); err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestAModuleSavesAnExportIntoItsFolder(t *testing.T) {
	s, dir := exportService(t)
	path, err := s.SaveExport("Listen", "Aufstellung § 25a 2026/Q4", ".csv", []byte("a;b\n"))
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "Listen", "Aufstellung § 25a 2026-Q4.csv") {
		t.Fatalf("path %q", path)
	}
	if got, _ := os.ReadFile(path); string(got) != "a;b\n" {
		t.Fatalf("content %q", got)
	}
	// The same content is not written twice; other content keeps the file.
	if again, err := s.SaveExport("Listen", "Aufstellung § 25a 2026/Q4", ".csv", []byte("a;b\n")); err != nil || again != path {
		t.Fatalf("again %q %v", again, err)
	}
	other, err := s.SaveExport("Listen", "Aufstellung § 25a 2026/Q4", ".csv", []byte("c;d\n"))
	if err != nil || other != filepath.Join(dir, "Listen", "Aufstellung § 25a 2026-Q4 (2).csv") {
		t.Fatalf("other %q %v", other, err)
	}
	if got, _ := os.ReadFile(path); string(got) != "a;b\n" {
		t.Fatal("the first file was overwritten")
	}
}

func TestAnExportStaysInTheExportFolder(t *testing.T) {
	s, dir := exportService(t)
	for _, folder := range []string{"", ".", "..", "a/b", `a\b`, "../Listen", " Listen", "Li:sten", strings.Repeat("x", 65)} {
		if _, err := s.SaveExport(folder, "Liste", ".csv", []byte("x")); err == nil {
			t.Errorf("folder %q accepted", folder)
		}
	}
	for _, ext := range []string{"", "csv", ".CSV", ".c/v", ".toolongext"} {
		if _, err := s.SaveExport("Listen", "Liste", ext, []byte("x")); err == nil {
			t.Errorf("extension %q accepted", ext)
		}
	}
	if _, err := s.SaveExport("Listen", "  ", ".csv", []byte("x")); err == nil {
		t.Error("empty name accepted")
	}
	entries, _ := os.ReadDir(filepath.Dir(dir))
	for _, e := range entries {
		if e.Name() != "Ablage" {
			t.Errorf("written outside the export folder: %s", e.Name())
		}
	}
}

func TestShowExportOpensOnlyFoldersOfTheExportFolder(t *testing.T) {
	s, dir := exportService(t)
	path, err := s.SaveExport("Listen", "Liste", ".pdf", []byte("%PDF"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ShowExport(path); err == nil || err.Error() != "Den Ordner kannst du nur in der App öffnen." {
		t.Fatalf("without host: %v", err)
	}
	h := &openedHost{}
	s.SetHost(h)
	if err = s.ShowExport(path); err != nil || len(h.opened) != 1 || h.opened[0] != filepath.Join(dir, "Listen") {
		t.Fatalf("opened %q, %v", h.opened, err)
	}
	// A file of the app's own exports, directly in the export folder.
	if err = s.ShowExport(filepath.Join(dir, "Rechnung-1.pdf")); err != nil || h.opened[1] != dir {
		t.Fatalf("export folder itself: %q, %v", h.opened, err)
	}
	for _, p := range []string{filepath.Join(filepath.Dir(dir), "x.csv"), filepath.Join(dir, "..", "x.csv"), "Listen/Liste.pdf", "/etc/passwd"} {
		if err = s.ShowExport(p); err == nil || err.Error() != "Dieser Ordner gehört nicht zu deinem Exportordner." {
			t.Errorf("%q: %v", p, err)
		}
	}
	if len(h.opened) != 2 {
		t.Fatalf("opened %q", h.opened)
	}
}
