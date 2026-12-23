package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
	"papierleicht.de/e-rechnung-studio/internal/updatesign"
)

// An app installed from papierleicht_<arch>.deb or papierleicht.<arch>.rpm
// lives in /usr/bin and belongs to the system's package manager. It cannot
// replace itself there. It downloads the package of the new version instead,
// checks its signature like every other update and hands it to the package
// manager, which pkexec starts after the system asked for the administrator
// password.

// packageOwner asks dpkg, then rpm, which package holds exe.
func packageOwner(exe string, query func(string, ...string) (string, bool)) string {
	// dpkg-query -S answers "<package>: <path>".
	if out, ok := query("dpkg-query", "-S", exe); ok && strings.HasSuffix(out, ": "+exe) {
		return "deb"
	}
	// rpm -qf answers the package name, or fails for a file it does not know.
	if out, ok := query("rpm", "-qf", "--queryformat", "%{NAME}", exe); ok && out != "" && !strings.Contains(out, " ") {
		return "rpm"
	}
	return ""
}

// packageSuffix is the end of the release asset for a package format and Go
// architecture: _amd64.deb or .x86_64.rpm. Empty for anything else.
func packageSuffix(format, arch string) string {
	switch format {
	case "deb":
		return "_" + arch + ".deb"
	case "rpm":
		switch arch {
		case "amd64":
			return ".x86_64.rpm"
		case "arm64":
			return ".aarch64.rpm"
		}
	}
	return ""
}

// packageAsset makes the updater take the package of the installed format
// instead of the AppImage.
func packageAsset(format, arch string) github.AssetMatcher {
	suffix := packageSuffix(format, arch)
	return func(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
		for i, a := range assets {
			if suffix != "" && strings.HasSuffix(a.Name, suffix) {
				return i
			}
		}
		return -1
	}
}

// systemInstall updates an app the package manager installed.
type systemInstall struct {
	// format is "deb" or "rpm".
	format string
	// exe is the installed program, taken at the start: once the package
	// manager replaced it, the running process no longer knows its path.
	exe        string
	providers  []updater.Provider
	key        ed25519.PublicKey
	repository string
	// lookPath and run are exec.LookPath and the start of a command; tests
	// replace them.
	lookPath func(string) (string, error)
	run      func(ctx context.Context, name string, args ...string) (int, []byte, error)
	// tempDir holds the downloaded package; empty is the system's.
	tempDir string
}

func newSystemInstall(format, exe string, providers []updater.Provider, key ed25519.PublicKey, repository string) *systemInstall {
	if format == "" {
		return nil
	}
	return &systemInstall{format: format, exe: exe, providers: providers, key: key, repository: repository, lookPath: exec.LookPath, run: runCommand}
}

func runCommand(ctx context.Context, name string, args ...string) (int, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), out, nil
	}
	return 0, out, err
}

// errUpdateCancelled: the customer closed the password dialog or the system
// refused the administrator rights.
var errUpdateCancelled = errors.New("update: administrator rights refused")

// errNoPasswordDialog: the system has no pkexec.
var errNoPasswordDialog = errors.New("update: pkexec missing")

// errPackageManager: the package manager did not install the package.
var errPackageManager = errors.New("update: package manager failed")

// find asks the providers for the release in the order the updater does.
func (s *systemInstall) find(ctx context.Context) (*updater.Release, updater.Provider, error) {
	req := updater.CheckRequest{CurrentVersion: currentVersion, Platform: runtime.GOOS, Arch: runtime.GOARCH}
	var failures []error
	for _, p := range s.providers {
		rel, err := p.Check(ctx, req)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", p.Name(), err))
			continue
		}
		if rel == nil {
			return nil, nil, updater.ErrNoPendingRelease
		}
		return rel, p, nil
	}
	return nil, nil, errors.Join(failures...)
}

// downloadURL is the page or file for an installation by hand: the package of
// the release, or the latest release when none was found.
func (s *systemInstall) downloadURL(rel *updater.Release) string {
	base := "https://github.com/" + s.repository + "/releases"
	if rel != nil {
		tag, _ := rel.Metadata["github.release.tag"].(string)
		if tag != "" && rel.Artifact.Filename != "" {
			return base + "/download/" + url.PathEscape(tag) + "/" + url.PathEscape(rel.Artifact.Filename)
		}
	}
	return base + "/latest"
}

// install downloads, checks and installs the package of the available
// version. progress follows the phases; it returns the release it found, also
// with an error, so the update window can offer its package for download.
func (s *systemInstall) install(ctx context.Context, progress func(func(*UpdateProgress))) (*updater.Release, error) {
	rel, provider, err := s.find(ctx)
	if err != nil {
		return nil, err
	}
	name := rel.Artifact.Filename
	if name != filepath.Base(name) || !strings.HasSuffix(name, packageSuffix(s.format, runtime.GOARCH)) {
		return rel, fmt.Errorf("update: unexpected package %q", name)
	}
	if rel.Verification == nil || rel.Verification.SignatureAlgo != updatesign.Algorithm || len(rel.Verification.Signature) == 0 {
		return rel, errors.New("update: package without signature")
	}
	dir, err := os.MkdirTemp(s.tempDir, "papierleicht-update-")
	if err != nil {
		return rel, err
	}
	defer os.RemoveAll(dir)
	// The package manager may read the file as another user (apt as _apt).
	if err := os.Chmod(dir, 0o755); err != nil {
		return rel, err
	}
	path := filepath.Join(dir, name)
	if err := s.download(ctx, provider, rel, path, progress); err != nil {
		return rel, err
	}
	progress(func(p *UpdateProgress) { p.Phase = "verifying" })
	if err := s.verify(path, rel.Verification.Signature); err != nil {
		return rel, err
	}
	progress(func(p *UpdateProgress) { p.Phase = "installing" })
	return rel, s.hand(ctx, path)
}

func (s *systemInstall) download(ctx context.Context, provider updater.Provider, rel *updater.Release, path string, progress func(func(*UpdateProgress))) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	err = provider.Download(ctx, rel, f, func(written, total int64) {
		progress(func(p *UpdateProgress) { p.Written, p.Total = written, total })
	})
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (s *systemInstall) verify(path string, signature []byte) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return updatesign.Verify(s.key, f, base64.StdEncoding.EncodeToString(signature))
}

// hand gives the package to the package manager with administrator rights.
// pkexec answers 126 when the customer closes its dialog and 127 when the
// system refuses the rights.
func (s *systemInstall) hand(ctx context.Context, path string) error {
	pkexec, err := s.lookPath("pkexec")
	if err != nil {
		return errNoPasswordDialog
	}
	args, err := s.command(path)
	if err != nil {
		return err
	}
	code, out, err := s.run(ctx, pkexec, args...)
	switch {
	case err != nil:
		return err
	case code == 126 || code == 127:
		return errUpdateCancelled
	case code != 0:
		return fmt.Errorf("%w: exit %d: %s", errPackageManager, code, lastLines(out, 2048))
	}
	return nil
}

// command is the package manager call for the package at path, by absolute
// program path as pkexec wants it.
func (s *systemInstall) command(path string) ([]string, error) {
	var tries [][]string
	switch s.format {
	case "deb":
		tries = [][]string{{"apt-get", "install", "-y", path}, {"dpkg", "-i", path}}
	case "rpm":
		tries = [][]string{{"dnf", "install", "-y", path}, {"zypper", "--non-interactive", "install", "--allow-unsigned-rpm", path}, {"rpm", "-U", path}}
	}
	for _, t := range tries {
		if program, err := s.lookPath(t[0]); err == nil {
			return append([]string{program}, t[1:]...), nil
		}
	}
	return nil, fmt.Errorf("%w: no package manager for %s", errPackageManager, s.format)
}

func lastLines(out []byte, limit int) string {
	out = bytes.TrimSpace(out)
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return string(out)
}

// installSystemPackage is Install for an app of the package manager.
func (s *UpdateService) installSystemPackage() error {
	rel, err := s.system.install(context.Background(), s.setProgress)
	if err == nil {
		s.setProgress(func(p *UpdateProgress) { p.Phase = "ready" })
		return nil
	}
	if s.app != nil {
		s.app.Logger.Error("update install", "error", err)
	}
	var message string
	switch {
	case errors.Is(err, updater.ErrNoPendingRelease):
		message = "Es gibt gerade kein Update zum Installieren."
	case errors.Is(err, errUpdateCancelled):
		message = "Das Update braucht dein Passwort. Versuche es noch einmal oder lade das Paket herunter und installiere es selbst."
	case errors.Is(err, errNoPasswordDialog):
		message = "Dein System fragt hier nicht nach dem Passwort für Updates. Lade das Paket herunter und installiere es mit deiner Softwareverwaltung."
	case errors.Is(err, errPackageManager):
		message = "Die Paketverwaltung hat das Update nicht installiert. Lade das Paket herunter und installiere es selbst."
	default:
		message = "Das Update ließ sich nicht installieren. Prüfe die Internetverbindung und versuche es noch einmal."
	}
	download := s.system.downloadURL(rel)
	s.setProgress(func(p *UpdateProgress) { p.Phase, p.Message, p.Download = "failed", message, download })
	return errors.New(message)
}

// restartSystemPackage starts the program the package manager installed once
// this process has ended, then quits.
func (s *UpdateService) restartSystemPackage() error {
	if err := relaunchAfterExit(s.system.exe, os.Getpid()); err != nil {
		return errors.New("Die App ließ sich nicht neu starten. Beende sie und öffne sie wieder; das Update ist dann installiert.")
	}
	s.quitSoon()
	return nil
}

// quitSoon quits after the frontend received the answer of the call.
func (s *UpdateService) quitSoon() {
	if s.app == nil {
		return
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		s.app.Quit()
	}()
}
