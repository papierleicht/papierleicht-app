package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"papierleicht.de/core/extension"
)

// A program calls the functions of its modules through one path, the same in
// every shell: the window names the module, the action and a JSON payload,
// and CallModule answers with JSON. A module the program opens read-only
// keeps its tables and follows the core's work through its hooks, but its
// writing actions are refused.
//
// EXPERIMENTAL, like package extension: the interface may still change in
// any core version.

// Module is a module of package extension with the actions its pages call.
type Module struct {
	extension.Extension
	Actions []Action
}

// Action is a function of a module the user interface calls.
type Action struct {
	// Name is unique within the module: lowercase letters, digits and "-",
	// beginning with a letter, for example "list" or "add".
	Name string
	// Write marks an action that changes the user's data. A module opened
	// read-only refuses it. An action without Write must not change data.
	Write bool
	// Run carries out the action for the service of the caller, which
	// names the caller in the change log (see As): a module writes through
	// s.Store().ExtensionTx. payload is the JSON the caller sent, "null"
	// when it sent nothing. The result is sent back as JSON.
	Run func(ctx context.Context, s *InvoiceService, payload json.RawMessage) (any, error)
}

// ErrModuleReadOnly refuses a writing action of a module the program opened
// read-only. The window recognises it by its message.
var ErrModuleReadOnly = errors.New("Dieser Bereich ist nur zum Lesen geöffnet. Änderungen sind hier gerade nicht möglich.")

var actionPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)

// moduleActions are the actions of the modules a service was opened with.
type moduleActions struct {
	actions  map[string]map[string]Action
	readOnly map[string]bool
}

// newModuleActions checks the modules and their actions. readOnly names
// modules whose writing actions are refused.
func newModuleActions(modules []Module, readOnly []string) (*moduleActions, []extension.Extension, error) {
	m := &moduleActions{actions: map[string]map[string]Action{}, readOnly: map[string]bool{}}
	exts := make([]extension.Extension, 0, len(modules))
	for _, mod := range modules {
		if _, seen := m.actions[mod.ID]; seen {
			return nil, nil, fmt.Errorf("module %s: registered twice", mod.ID)
		}
		actions := map[string]Action{}
		for _, a := range mod.Actions {
			if !actionPattern.MatchString(a.Name) {
				return nil, nil, fmt.Errorf("module %s: invalid action name %q", mod.ID, a.Name)
			}
			if _, seen := actions[a.Name]; seen {
				return nil, nil, fmt.Errorf("module %s: action %s is named twice", mod.ID, a.Name)
			}
			if a.Run == nil {
				return nil, nil, fmt.Errorf("module %s: action %s has no function", mod.ID, a.Name)
			}
			actions[a.Name] = a
		}
		m.actions[mod.ID] = actions
		exts = append(exts, mod.Extension)
	}
	for _, id := range readOnly {
		if _, ok := m.actions[id]; !ok {
			return nil, nil, fmt.Errorf("module %s: read-only, but not among the modules", id)
		}
		m.readOnly[id] = true
	}
	return m, exts, nil
}

// NewInvoiceServiceWithModules opens the company data in dataDir with the
// modules of the program and their actions; their extensions go to the store
// as with NewInvoiceService. readOnly names the modules whose writing actions
// CallModule refuses; their hooks still run. The choice holds while the
// service is open.
func NewInvoiceServiceWithModules(dataDir string, modules []Module, readOnly ...string) (*InvoiceService, error) {
	actions, exts, err := newModuleActions(modules, readOnly)
	if err != nil {
		return nil, err
	}
	s, err := NewInvoiceService(dataDir, exts...)
	if err != nil {
		return nil, err
	}
	s.modules = actions
	return s, nil
}

// CallModule runs an action of a module with its JSON payload and answers
// with the action's result as JSON. A writing action of a module opened
// read-only fails with ErrModuleReadOnly and changes nothing.
func (s *InvoiceService) CallModule(ctx context.Context, module, action string, payload json.RawMessage) (json.RawMessage, error) {
	var actions map[string]Action
	if s.modules != nil {
		actions = s.modules.actions[module]
	}
	if actions == nil {
		return nil, fmt.Errorf("Das Modul „%s“ gibt es in diesem Programm nicht.", module)
	}
	a, ok := actions[action]
	if !ok {
		return nil, fmt.Errorf("Das Modul „%s“ kennt die Aktion „%s“ nicht.", module, action)
	}
	if a.Write && s.modules.readOnly[module] {
		return nil, ErrModuleReadOnly
	}
	if a.Write && s.ReadOnly() {
		return nil, errors.New("Solange die Prüferansicht offen ist, lassen sich keine Daten ändern.")
	}
	if len(payload) == 0 {
		payload = json.RawMessage("null")
	}
	if !json.Valid(payload) {
		return nil, fmt.Errorf("Die Angaben für die Aktion „%s“ des Moduls „%s“ sind kein gültiges JSON.", action, module)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	result, err := a.Run(ctx, s, payload)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("Das Ergebnis der Aktion „%s“ des Moduls „%s“ lässt sich nicht übertragen: %w", action, module, err)
	}
	return out, nil
}
