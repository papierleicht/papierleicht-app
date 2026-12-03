//go:build windows

package app

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// movedFromEnv carries the process ID of the copy that moved the app, so the
// new copy waits until that one has ended before it opens the data.
const movedFromEnv = "PAPIERLEICHT_MOVED_FROM_PID"

// runningApp returns the .exe the process runs from.
func runningApp() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	return exe, true
}

// recommendedTarget is the per-user programs folder. It needs no
// administrator rights, unlike C:\Program Files, where updates would fail.
func recommendedTarget(current string) (string, bool) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", false
	}
	return filepath.Join(base, "Programs", "papierleicht", filepath.Base(current)), true
}

func copyApp(src, dst string) error { return copyExecutable(src, dst) }

// relaunchAfterExit adds a Start menu entry for target and starts it; the new
// copy waits for pid itself (waitForPreviousCopy). It starts the .exe
// directly: a hidden PowerShell helper, as before, is what security software
// stops without a trace, and the app then closed without coming back.
func relaunchAfterExit(target string, pid int) error {
	if err := addStartMenuEntry(target); err != nil {
		log.Printf("move app: start menu entry: %v", err)
	}
	const (
		createNewProcessGroup  = 0x00000200
		createBreakawayFromJob = 0x01000000
	)
	start := func(flags uint32) error {
		cmd := exec.Command(target)
		cmd.Dir = filepath.Dir(target)
		cmd.Env = append(withoutEnv(os.Environ(), movedFromEnv), movedFromEnv+"="+strconv.Itoa(pid))
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	if err := start(createNewProcessGroup | createBreakawayFromJob); err != nil {
		// Some job objects forbid breaking away; start normally then.
		return start(createNewProcessGroup)
	}
	return nil
}

// waitForPreviousCopy lets a copy that MoveApp started wait (at most a
// minute) until the copy it replaces has quit, so the two never open the data
// at the same time.
func waitForPreviousCopy() {
	value := os.Getenv(movedFromEnv)
	if value == "" {
		return
	}
	_ = os.Unsetenv(movedFromEnv)
	pid, err := strconv.Atoi(value)
	if err != nil || pid <= 0 || pid == os.Getpid() {
		return
	}
	handle, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // already gone
	}
	defer syscall.CloseHandle(handle)
	_, _ = syscall.WaitForSingleObject(handle, 60_000)
}

// addStartMenuEntry writes the Start menu shortcut "papierleicht" for target
// through the Windows Script Host's COM object, inside this process.
func addStartMenuEntry(target string) error {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return errors.New("APPDATA is not set")
	}
	link := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "papierleicht.lnk")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oleErr *ole.OleError
		switch {
		case errors.As(err, &oleErr) && oleErr.Code() == 1: // S_FALSE: already initialised here
			defer ole.CoUninitialize()
		case errors.As(err, &oleErr) && uint32(oleErr.Code()) == 0x80010106: // RPC_E_CHANGED_MODE: usable as it is
		default:
			return err
		}
	} else {
		defer ole.CoUninitialize()
	}
	unknown, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer unknown.Release()
	shell, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer shell.Release()
	result, err := oleutil.CallMethod(shell, "CreateShortcut", link)
	if err != nil {
		return err
	}
	shortcut := result.ToIDispatch()
	defer shortcut.Release()
	if _, err := oleutil.PutProperty(shortcut, "TargetPath", target); err != nil {
		return err
	}
	if _, err := oleutil.PutProperty(shortcut, "WorkingDirectory", filepath.Dir(target)); err != nil {
		return err
	}
	_, err = oleutil.CallMethod(shortcut, "Save")
	return err
}

// withoutEnv returns env without the variable name (compared as Windows does,
// ignoring case).
func withoutEnv(env []string, name string) []string {
	kept := env[:0:0]
	for _, kv := range env {
		if key, _, _ := strings.Cut(kv, "="); strings.EqualFold(key, name) {
			continue
		}
		kept = append(kept, kv)
	}
	return kept
}
