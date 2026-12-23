package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
	"papierleicht.de/e-rechnung-studio/internal/updatesign"
)

func TestPackageAssetPicksTheInstalledFormat(t *testing.T) {
	assets := []github.ReleaseAsset{
		{Name: "papierleicht-linux-amd64.AppImage"},
		{Name: "papierleicht-linux-amd64.AppImage.sig"},
		{Name: "papierleicht.aarch64.rpm"},
		{Name: "papierleicht.x86_64.rpm"},
		{Name: "papierleicht_amd64.deb"},
		{Name: "papierleicht_arm64.deb"},
	}
	for _, c := range []struct {
		format, arch, want string
	}{
		{"deb", "amd64", "papierleicht_amd64.deb"},
		{"deb", "arm64", "papierleicht_arm64.deb"},
		{"rpm", "amd64", "papierleicht.x86_64.rpm"},
		{"rpm", "arm64", "papierleicht.aarch64.rpm"},
	} {
		i := packageAsset(c.format, c.arch)(updater.CheckRequest{}, assets)
		if i < 0 || assets[i].Name != c.want {
			t.Errorf("%s/%s: got %d, want %s", c.format, c.arch, i, c.want)
		}
	}
	if i := packageAsset("rpm", "riscv64")(updater.CheckRequest{}, assets); i != -1 {
		t.Errorf("unknown architecture picked %d", i)
	}
	// The default matcher of the AppImage never takes a package.
	req := updater.CheckRequest{Platform: "linux", Arch: "amd64"}
	if i := github.DefaultAssetMatcher(req, assets[2:]); i != -1 {
		t.Errorf("AppImage updater would take %s", assets[2+i].Name)
	}
}

func TestPackageOwner(t *testing.T) {
	exe := "/usr/bin/papierleicht"
	answers := func(dpkg, rpm string) func(string, ...string) (string, bool) {
		return func(name string, _ ...string) (string, bool) {
			switch name {
			case "dpkg-query":
				return dpkg, dpkg != ""
			case "rpm":
				return rpm, rpm != ""
			}
			return "", false
		}
	}
	for _, c := range []struct {
		dpkg, rpm, want string
	}{
		{"papierleicht: /usr/bin/papierleicht", "", "deb"},
		{"", "papierleicht", "rpm"},
		{"", "", ""},
		// dpkg knows another file of that name; rpm says it owns nothing.
		{"papierleicht: /usr/local/bin/papierleicht", "", ""},
		{"", "file /usr/bin/papierleicht is not owned by any package", ""},
	} {
		if got := packageOwner(exe, answers(c.dpkg, c.rpm)); got != c.want {
			t.Errorf("dpkg %q, rpm %q: got %q, want %q", c.dpkg, c.rpm, got, c.want)
		}
	}
}

// packageProvider serves one release with a package and its signature.
type packageProvider struct {
	name     string
	data     []byte
	sig      []byte
	checkErr error
	none     bool
}

func (p *packageProvider) Name() string { return p.name }
func (p *packageProvider) Check(context.Context, updater.CheckRequest) (*updater.Release, error) {
	if p.checkErr != nil {
		return nil, p.checkErr
	}
	if p.none {
		return nil, nil
	}
	return &updater.Release{
		Version:      "9.9.9",
		Artifact:     updater.Artifact{Filename: "papierleicht_" + runtime.GOARCH + ".deb"},
		Verification: &updater.Verification{SignatureAlgo: updatesign.Algorithm, Signature: p.sig},
		Metadata:     map[string]any{"github.release.tag": "v9.9.9"},
	}, nil
}
func (p *packageProvider) Download(_ context.Context, _ *updater.Release, dst io.Writer, onProgress func(int64, int64)) error {
	n, err := dst.Write(p.data)
	onProgress(int64(n), int64(len(p.data)))
	return err
}

type packageCall struct {
	name string
	args []string
	data []byte
}

func testSystemInstall(t *testing.T, providers []updater.Provider, key ed25519.PublicKey, tools map[string]bool, code int) (*systemInstall, *[]packageCall) {
	t.Helper()
	var calls []packageCall
	s := newSystemInstall("deb", "/usr/bin/papierleicht", providers, key, "papierleicht/papierleicht-app")
	s.tempDir = t.TempDir()
	s.lookPath = func(name string) (string, error) {
		if tools[name] {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
	s.run = func(_ context.Context, name string, args ...string) (int, []byte, error) {
		// The package must still be there while the package manager runs.
		data, err := os.ReadFile(args[len(args)-1])
		if err != nil {
			t.Errorf("package missing during install: %v", err)
		}
		calls = append(calls, packageCall{name, args, data})
		return code, []byte("E: something went wrong"), nil
	}
	return s, &calls
}

func signedPackage(t *testing.T) (ed25519.PublicKey, []byte, []byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("the package of version 9.9.9")
	text, err := updatesign.Sign(priv, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		t.Fatal(err)
	}
	return pub, data, sig
}

func TestSystemInstallHandsTheCheckedPackageToApt(t *testing.T) {
	pub, data, sig := signedPackage(t)
	down := &packageProvider{name: "server", checkErr: errors.New("offline")}
	gh := &packageProvider{name: "github", data: data, sig: sig}
	s, calls := testSystemInstall(t, []updater.Provider{down, gh}, pub, map[string]bool{"pkexec": true, "apt-get": true, "dpkg": true}, 0)
	var phases []string
	_, err := s.install(context.Background(), func(f func(*UpdateProgress)) {
		var p UpdateProgress
		f(&p)
		if p.Phase != "" {
			phases = append(phases, p.Phase)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(phases, ",") != "verifying,installing" {
		t.Errorf("phases %v", phases)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls %+v", *calls)
	}
	c := (*calls)[0]
	if c.name != "/usr/bin/pkexec" || c.args[0] != "/usr/bin/apt-get" || strings.Join(c.args[1:3], " ") != "install -y" || filepath.Base(c.args[3]) != "papierleicht_"+runtime.GOARCH+".deb" {
		t.Errorf("command %s %v", c.name, c.args)
	}
	if !bytes.Equal(c.data, data) {
		t.Error("the package manager got other bytes")
	}
	if info, err := os.Stat(filepath.Dir(c.args[3])); err == nil {
		t.Errorf("download folder left behind: %v", info.Name())
	}
}

func TestSystemInstallRefusesAPackageWithAnotherSignature(t *testing.T) {
	_, data, sig := signedPackage(t)
	other, _, _ := signedPackage(t)
	s, calls := testSystemInstall(t, []updater.Provider{&packageProvider{name: "github", data: data, sig: sig}}, other, map[string]bool{"pkexec": true, "apt-get": true}, 0)
	if _, err := s.install(context.Background(), func(func(*UpdateProgress)) {}); err == nil {
		t.Fatal("installed a package with a foreign signature")
	}
	if len(*calls) != 0 {
		t.Errorf("package manager started: %+v", *calls)
	}
}

func TestSystemInstallCommands(t *testing.T) {
	for _, c := range []struct {
		format string
		tools  []string
		want   string
	}{
		{"deb", []string{"apt-get", "dpkg"}, "/usr/bin/apt-get install -y /p"},
		{"deb", []string{"dpkg"}, "/usr/bin/dpkg -i /p"},
		{"rpm", []string{"dnf", "zypper", "rpm"}, "/usr/bin/dnf install -y /p"},
		{"rpm", []string{"zypper", "rpm"}, "/usr/bin/zypper --non-interactive install --allow-unsigned-rpm /p"},
		{"rpm", []string{"rpm"}, "/usr/bin/rpm -U /p"},
		{"rpm", nil, ""},
	} {
		tools := map[string]bool{}
		for _, name := range c.tools {
			tools[name] = true
		}
		s, _ := testSystemInstall(t, nil, nil, tools, 0)
		s.format = c.format
		args, err := s.command("/p")
		if got := strings.Join(args, " "); got != c.want || (c.want == "") != (err != nil) {
			t.Errorf("%s %v: got %q, %v", c.format, c.tools, got, err)
		}
	}
}

func TestSystemInstallFailures(t *testing.T) {
	pub, data, sig := signedPackage(t)
	withVersion(t, "1.6.1")
	for _, c := range []struct {
		name     string
		tools    map[string]bool
		code     int
		none     bool
		message  string
		download string
	}{
		{"cancelled", map[string]bool{"pkexec": true, "apt-get": true}, 126, false, "braucht dein Passwort", "/releases/download/v9.9.9/papierleicht_" + runtime.GOARCH + ".deb"},
		{"refused", map[string]bool{"pkexec": true, "apt-get": true}, 127, false, "braucht dein Passwort", "/releases/download/v9.9.9/"},
		{"no pkexec", map[string]bool{"apt-get": true}, 0, false, "fragt hier nicht nach dem Passwort", "/releases/download/v9.9.9/"},
		{"apt failed", map[string]bool{"pkexec": true, "apt-get": true}, 100, false, "Paketverwaltung hat das Update nicht", "/releases/download/v9.9.9/"},
		{"no update", map[string]bool{"pkexec": true, "apt-get": true}, 0, true, "kein Update", "/releases/latest"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _ := testSystemInstall(t, []updater.Provider{&packageProvider{name: "github", data: data, sig: sig, none: c.none}}, pub, c.tools, c.code)
			service := &UpdateService{system: s}
			err := service.Install()
			if err == nil || !strings.Contains(err.Error(), c.message) {
				t.Fatalf("error %v, want %q", err, c.message)
			}
			p := service.Progress()
			if p.Phase != "failed" || p.Message != err.Error() || !strings.HasPrefix(p.Download, "https://github.com/papierleicht/papierleicht-app/releases") || !strings.Contains(p.Download, c.download) {
				t.Errorf("progress %+v", p)
			}
		})
	}
}

func TestLocationOfASystemPackage(t *testing.T) {
	s := &UpdateService{system: newSystemInstall("rpm", "/usr/bin/papierleicht", nil, nil, "papierleicht/papierleicht-app")}
	loc := s.Location()
	if !loc.CanUpdate || loc.Package != "rpm" || loc.SuggestMove || loc.Problem != "" || loc.Target != "" {
		t.Errorf("location %+v", loc)
	}
	if newSystemInstall("", "/usr/bin/papierleicht", nil, nil, "") != nil {
		t.Error("an app without package got a package update")
	}
}
