//go:build linux

package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// systemPackage tells whether the package manager installed the running
// program: "deb" when dpkg owns it, "rpm" when rpm does, "" for an AppImage,
// a program built by hand or any other installation.
func systemPackage() (format, exe string) {
	if os.Getenv("APPIMAGE") != "" {
		return "", ""
	}
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return packageOwner(exe, ownerQuery), exe
}

// ownerQuery runs a query of the package database; ok is false when the tool
// is missing or does not know the file.
func ownerQuery(name string, args ...string) (string, bool) {
	if _, err := exec.LookPath(name); err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err == nil
}
