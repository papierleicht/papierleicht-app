//go:build windows

package app

import (
	"os"
	"strconv"
	"testing"
)

func TestWithoutEnvIgnoresCase(t *testing.T) {
	got := withoutEnv([]string{"PATH=C:\\", "papierleicht_moved_from_pid=12", "A=b=c"}, movedFromEnv)
	if len(got) != 2 || got[0] != "PATH=C:\\" || got[1] != "A=b=c" {
		t.Fatalf("got %q", got)
	}
}

func TestWaitForPreviousCopyClearsTheVariable(t *testing.T) {
	// The own process never counts as the previous copy, so this returns at once.
	t.Setenv(movedFromEnv, strconv.Itoa(os.Getpid()))
	waitForPreviousCopy()
	if _, ok := os.LookupEnv(movedFromEnv); ok {
		t.Fatal("variable still set")
	}
}
