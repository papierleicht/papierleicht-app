package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Files a module makes for the user, such as a list for the tax office or a
// document, go where the app puts its own exports: into the export folder of
// the settings, which the user chose and can open.

// exportExtension is what SaveExport accepts as the end of a file name.
var exportExtension = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

// SaveExport writes a file a module made for the user into the export folder
// of the settings, in its subfolder folder, for example "Listen". The
// file is called name plus extension (".csv", ".pdf"); characters a file name
// cannot hold become "-". Is a file of that name already there with other
// content, it stays, and the new one is called "name (2)" and so on; the same
// content is not written twice. It answers with the path, which the window
// shows with ShowExport. Writing a file is no change to the books: modules
// may call it from actions that only read, so exports work in read-only mode.
//
// EXPERIMENTAL, like the rest of what modules call.
//
//wails:ignore
func (s *InvoiceService) SaveExport(folder, name, extension string, data []byte) (string, error) {
	if !plainFolder(folder) {
		return "", fmt.Errorf("Als Exportordner geht nur ein einfacher Name ohne Schrägstrich, nicht „%s“.", folder)
	}
	if !exportExtension.MatchString(extension) {
		return "", fmt.Errorf("Die Endung „%s“ geht für eine Datei im Export nicht.", extension)
	}
	if strings.TrimSpace(name) == "" {
		return "", errors.New("Der Datei für den Export fehlt ein Name.")
	}
	settings, err := s.GetAppSettings()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(settings.ExportDirectory, folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("Der Exportordner ließ sich nicht anlegen: %w", err)
	}
	path, err := exportArtifact(dir, exportFilename(name), extension, "", data)
	if err != nil {
		return "", fmt.Errorf("Die Datei ließ sich nicht speichern: %w", err)
	}
	return path, nil
}

// ShowExport shows the folder of a file in the export folder of the
// settings, as SaveExport answers it, in the system's file manager. Paths
// outside the export folder are refused.
func (s *InvoiceService) ShowExport(path string) error {
	settings, err := s.GetAppSettings()
	if err != nil {
		return err
	}
	root := filepath.Clean(settings.ExportDirectory)
	dir := filepath.Dir(filepath.Clean(path))
	if !filepath.IsAbs(path) || !within(root, dir) {
		return errors.New("Dieser Ordner gehört nicht zu deinem Exportordner.")
	}
	if s.host == nil {
		return errors.New("Den Ordner kannst du nur in der App öffnen.")
	}
	return s.host.OpenFile(dir)
}

// plainFolder is a single folder name a file name may also be.
func plainFolder(folder string) bool {
	if folder == "" || folder == "." || folder == ".." || len([]rune(folder)) > 64 {
		return false
	}
	for _, r := range folder {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return false
		}
	}
	return strings.Trim(folder, ". ") == folder
}

// within reports whether dir is root or lies below it.
func within(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
