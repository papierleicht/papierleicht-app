package app

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"papierleicht.de/core/service"
	"papierleicht.de/e-rechnung-studio/internal/account"
)

// Production defaults. The public key is not a secret; the matching signing
// key lives only in the operator's secret store. Builds may still override both with
// -ldflags="-X papierleicht.de/e-rechnung-studio/internal/app.licenseServerURL=https://… -X papierleicht.de/e-rechnung-studio/internal/app.licensePublicKey=<base64>".
// Without both values the "Konto & Abo" page reports that sign-in is not set
// up and the app runs as the Community version.
var (
	licenseServerURL = "https://lizenz.papierleicht.de"
	licensePublicKey = "0Od8KCXXUFIPGLvAHELFRZmXrsFWFRul8irS3g4HAgQ="
	accountManageURL = "https://papierleicht.de/konto"
)

// retiredReceiptKeys are the former public keys of the account server. When
// the signing key is replaced, the old one goes here with the time of the
// change; otherwise every receipt signed before looks forged. A key listed
// here confirms nothing any more, because it may have become known.
var retiredReceiptKeys = []service.RetiredAnchorKey{
	{Key: "sx8mbOy+lb4hsXX7n45agOuwtt2ZuB1ZW/TpLR8UjSU=", Until: time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)},
}

func retiredKeys() []account.RetiredKey {
	var out []account.RetiredKey
	for _, k := range retiredReceiptKeys {
		if raw, err := base64.StdEncoding.DecodeString(k.Key); err == nil && len(raw) == ed25519.PublicKeySize {
			out = append(out, account.RetiredKey{Key: raw, Until: k.Until})
		}
	}
	return out
}

// Development overrides. The public key can only be overridden when the
// build embeds none, so a release cannot be pointed at a self-signed key.
const (
	envAccountServer    = "PAPIERLEICHT_ACCOUNT_SERVER"
	envLicensePublicKey = "PAPIERLEICHT_LICENSE_PUBLIC_KEY"
	envAccountManageURL = "PAPIERLEICHT_ACCOUNT_MANAGE_URL"
)

// accountRefreshInterval only decides how often refreshAfter is checked;
// the server decides when a renewal is due.
const accountRefreshInterval = 30 * time.Minute

type AccountService struct {
	manager *account.Manager
	stop    chan struct{}
	once    sync.Once
	// onAudit hears every status that includes the change log receipts, so
	// they start right after signing in.
	onAudit func()
}

func accountConfig() (string, ed25519.PublicKey, string) {
	server, key, manage := licenseServerURL, licensePublicKey, accountManageURL
	if v := strings.TrimSpace(os.Getenv(envAccountServer)); v != "" {
		server = v
	}
	if key == "" {
		key = os.Getenv(envLicensePublicKey)
	}
	if v := strings.TrimSpace(os.Getenv(envAccountManageURL)); v != "" {
		manage = v
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		raw = nil
	}
	return server, ed25519.PublicKey(raw), manage
}

func deviceName() string {
	name, err := os.Hostname()
	if err != nil || strings.TrimSpace(name) == "" {
		return "papierleicht"
	}
	return strings.TrimSuffix(name, ".local")
}

func NewAccountService(dataDir string) (*AccountService, error) {
	server, key, manage := accountConfig()
	m, err := account.New(account.Config{ServerURL: server, PublicKey: key, RetiredKeys: retiredKeys(), ManageURL: manage, DeviceName: deviceName(), DataDir: dataDir})
	if err != nil {
		return nil, err
	}
	return &AccountService{manager: m, stop: make(chan struct{})}, nil
}

// accountTimeout bounds every request to the account server.
const accountTimeout = 30 * time.Second

func accountContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), accountTimeout)
}

// accountAccess is the Account a program gets: the manager's calls for its
// own requests, with the timeout of the app's.
type accountAccess struct{ m *account.Manager }

func (a accountAccess) DeviceID() string             { return a.m.DeviceID() }
func (a accountAccess) DeviceName() string           { return a.m.DeviceName() }
func (a accountAccess) PublicKey() ed25519.PublicKey { return a.m.PublicKey() }
func (a accountAccess) SignedIn() bool               { return a.m.SignedIn() }

func (a accountAccess) Call(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, accountTimeout)
	defer cancel()
	return a.m.Call(ctx, method, path, in, out)
}

//wails:ignore
func (s *AccountService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.manager.OnChange(func(st account.Status) {
		if app := application.Get(); app != nil {
			app.Event.Emit("account:status", st)
		}
		if s.onAudit != nil && slices.Contains(st.Features, service.FeatureAudit) {
			s.onAudit()
		}
	})
	go func() {
		ticker := time.NewTicker(accountRefreshInterval)
		defer ticker.Stop()
		for {
			c, cancel := accountContext()
			_, _ = s.manager.Refresh(c, false)
			cancel()
			select {
			case <-s.stop:
				return
			case <-ticker.C:
			}
		}
	}()
	return nil
}

//wails:ignore
func (s *AccountService) ServiceShutdown() error {
	s.once.Do(func() { close(s.stop) })
	return nil
}

// Status reports the locally verified state without network access.
func (s *AccountService) Status() account.Status { return s.manager.Status() }

// Prices returns the bookable plans with their final amounts.
func (s *AccountService) Prices() ([]account.Price, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.Prices(c)
}

// RequestCode mails a one-time sign-in code; unknown addresses get an account.
func (s *AccountService) RequestCode(email string) (account.Status, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.RequestCode(c, email)
}

func (s *AccountService) CancelCode() account.Status { return s.manager.CancelCode() }

// Newsletter reports where this installation last requested the newsletter.
func (s *AccountService) Newsletter() account.Newsletter { return s.manager.Newsletter() }

// SubscribeNewsletter sends the confirmation mail of the newsletter. It needs
// no account; source is "app-onboarding" or "app-settings".
func (s *AccountService) SubscribeNewsletter(email, source string) (account.Newsletter, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.SubscribeNewsletter(c, email, source)
}

// TrialOffer says whether to offer the free month of Plus. It asks the
// server and answers "no" when that is not reachable.
func (s *AccountService) TrialOffer() account.TrialOffer {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.TrialOffer(c)
}

// StartTrial starts the free month of Plus for the signed-in account.
// newsletter is the consent given in the window; source is "app-onboarding"
// or "app-settings".
func (s *AccountService) StartTrial(newsletter bool, source string) (account.TrialResult, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.StartTrial(c, newsletter, source)
}

// SignIn completes the e-mail code sign-in and activates this device. The
// error explains a missing subscription only for network failures; 402 and
// 409 are reported in Status.Notice.
func (s *AccountService) SignIn(code string) (account.Status, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.SignIn(c, code)
}

// Refresh checks the subscription with the server now.
func (s *AccountService) Refresh() (account.Status, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.Refresh(c, true)
}

func (s *AccountService) Devices() ([]account.Device, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.Devices(c)
}

func (s *AccountService) RemoveDevice(id string) (account.Status, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.RemoveDevice(c, id)
}

func (s *AccountService) SignOut() (account.Status, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.SignOut(c)
}

// SignOutEverywhere ends every session of the account, this one included.
func (s *AccountService) SignOutEverywhere() (account.Status, error) {
	c, cancel := accountContext()
	defer cancel()
	return s.manager.SignOutEverywhere(c)
}
