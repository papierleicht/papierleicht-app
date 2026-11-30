package app

import (
	"os"
	"path/filepath"
	"sync/atomic"
)

// closeGuard mirrors the frontend's unsaved state for native window-close events.
// The prompt flag prevents repeated close clicks from opening multiple dialogs.
type closeGuard struct {
	dirty      atomic.Bool
	promptOpen atomic.Bool
}

func (g *closeGuard) setDirty(dirty bool) {
	g.dirty.Store(dirty)
}

func (g *closeGuard) needsConfirmation() bool {
	return g.dirty.Load()
}

func (g *closeGuard) beginPrompt() bool {
	return g.promptOpen.CompareAndSwap(false, true)
}

func (g *closeGuard) finishPrompt(discard bool) {
	if discard {
		g.dirty.Store(false)
	}
	g.promptOpen.Store(false)
}

// windowClose guards the one main window.
var windowClose closeGuard

// WindowService tells the window what the editor still holds.
type WindowService struct{}

// SetUnsavedChanges keeps native window-close handling in sync with the editor.
func (WindowService) SetUnsavedChanges(dirty bool) { windowClose.setDirty(dirty) }

func defaultDataDir() (string, error) {
	if root := os.Getenv("E_RECHNUNG_STUDIO_DATA_DIR"); root != "" {
		return root, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ERechnungStudio"), nil
}
