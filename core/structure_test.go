package core

import (
	"os/exec"
	"strings"
	"testing"
)

// The core must stay usable by every papierleicht program, so nothing in it,
// tests included, may depend on a user interface, a web framework or one of
// the programs that use it.
func TestTheCoreDependsOnNoShell(t *testing.T) {
	// -e lists packages that fail to load as well, so a forbidden import
	// is reported by name even before its module is in go.sum.
	out, err := exec.Command("go", "list", "-e", "-deps", "-test", "-f", "{{.ImportPath}}", "./...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	forbidden := []string{
		"github.com/wailsapp/",
		"ganigeorgiev.com/pocketbase/",
		"papierleicht.de/e-rechnung-studio",
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, bad := range forbidden {
			if strings.HasPrefix(dep, bad) {
				t.Errorf("the core depends on %s", dep)
			}
		}
	}
}
