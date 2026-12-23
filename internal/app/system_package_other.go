//go:build !linux

package app

// systemPackage: only Linux installs the app with a package manager.
func systemPackage() (format, exe string) { return "", "" }
