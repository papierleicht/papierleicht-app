package account

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"testing"
	"time"

	"papierleicht.de/core/model"
	"papierleicht.de/e-rechnung-studio/internal/entitlement"
)

func TestCallSendsTheProgramsRequest(t *testing.T) {
	f, pub := newFake(t)
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, t.TempDir(), &clock{t: f.now})
	if _, err := signIn(t, m); err != nil {
		t.Fatal(err)
	}
	if !m.SignedIn() {
		t.Fatal("not signed in")
	}
	var out struct{ Method, Query, Wert string }
	if err := m.Call(context.Background(), "POST", "/api/beispiel?seite=2", map[string]string{"wert": "ä"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.Method != "POST" || out.Query != "seite=2" || out.Wert != "ä" {
		t.Fatalf("%+v", out)
	}
	// nil ignores the answer.
	if err := m.Call(context.Background(), "GET", "/api/beispiel", nil, nil); err != nil {
		t.Fatal(err)
	}
	if n := f.count("/api/beispiel"); n != 2 {
		t.Fatalf("%d calls", n)
	}
}

func TestCallReportsTheServersAnswer(t *testing.T) {
	f, pub := newFake(t)
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, t.TempDir(), &clock{t: f.now})
	if _, err := signIn(t, m); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{http.StatusPaymentRequired, http.StatusConflict} {
		f.set(func() { f.ownStatus = status })
		err := m.Call(context.Background(), "POST", "/api/beispiel", nil, nil)
		var api *APIError
		if !errors.As(err, &api) || api.Status != status || api.Message != "Status "+http.StatusText(status) || err.Error() != api.Message {
			t.Fatalf("%d: %v", status, err)
		}
	}
	// Server failures count as offline, as for every other call.
	f.set(func() { f.ownStatus = http.StatusInternalServerError })
	if err := m.Call(context.Background(), "GET", "/api/beispiel", nil, nil); !errors.Is(err, ErrOffline) || StatusOf(err) != 0 {
		t.Fatal(err)
	}
	// An answer that is not JSON is reported in German.
	f.set(func() { f.ownStatus = 0 })
	var out []string
	if err := m.Call(context.Background(), "GET", "/api/beispiel", nil, &out); err == nil || err.Error() != "Die Antwort des Kontoservers ist ungültig." {
		t.Fatal(err)
	}
}

func TestCallWithARejectedSessionReadsAsExpired(t *testing.T) {
	f, pub := newFake(t)
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, t.TempDir(), &clock{t: f.now})
	if _, err := signIn(t, m); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.revoked = true })
	err := m.Call(context.Background(), "GET", "/api/beispiel", nil, nil)
	var api *APIError
	if !errors.As(err, &api) || api.Status != http.StatusUnauthorized {
		t.Fatal(err)
	}
	// The same message and the same state as the app's own calls: the
	// session stays until the next renewal decides.
	_, own := m.AuditReceipts(context.Background())
	if own == nil || err.Error() != own.Error() || !m.SignedIn() {
		t.Fatalf("%v / %v", err, own)
	}
}

func TestCallNeedsASessionAndAPathOfTheServer(t *testing.T) {
	f, pub := newFake(t)
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, t.TempDir(), &clock{t: f.now})
	if m.SignedIn() {
		t.Fatal("signed in without session")
	}
	if err := m.Call(context.Background(), "GET", "/api/beispiel", nil, nil); err == nil || err.Error() != "Melde dich zuerst unter „Konto & Abo“ an." {
		t.Fatal(err)
	}
	if _, err := signIn(t, m); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "api/beispiel", "//example.com/api/beispiel", "https://example.com/api/beispiel", `/api\beispiel`, "/api/beispiel#x", "/api/bei spiel"} {
		if err := m.Call(context.Background(), "GET", path, nil, nil); err == nil {
			t.Fatalf("%q accepted", path)
		}
	}
	if n := f.count("/api/beispiel"); n != 0 {
		t.Fatalf("%d calls", n)
	}

	unset, err := New(Config{DataDir: t.TempDir(), Vault: &memVault{m: map[string]string{}}})
	if err != nil {
		t.Fatal(err)
	}
	if unset.SignedIn() || unset.DeviceID() == "" || unset.PublicKey() != nil {
		t.Fatal("account without server")
	}
	if err := unset.Call(context.Background(), "GET", "/api/beispiel", nil, nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatal(err)
	}
}

func TestPublicKeyIsACopy(t *testing.T) {
	f, pub := newFake(t)
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, t.TempDir(), &clock{t: f.now})
	key := m.PublicKey()
	key[0]++
	if !m.PublicKey().Equal(pub) {
		t.Fatal("key changed")
	}
}

func TestReplacedKeyRecognizesOnlyReceiptsOfItsTime(t *testing.T) {
	f, pub := newFake(t)
	oldPub, oldPriv, _ := ed25519.GenerateKey(rand.Reader)
	until := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	m, err := New(Config{ServerURL: f.srv.URL, PublicKey: pub, RetiredKeys: []RetiredKey{{Key: oldPub, Until: until}}, DataDir: t.TempDir(), Vault: &memVault{m: map[string]string{}}})
	if err != nil {
		t.Fatal(err)
	}
	sign := func(key ed25519.PrivateKey, at time.Time) string {
		t.Helper()
		r, err := entitlement.SignAnchor(key, entitlement.Anchor{Subject: "u", Seq: 3, Hash: "h", At: at.Unix()})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if a, err := m.CheckAuditReceipt(sign(f.key, until.Add(time.Hour))); err != nil || a.Seq != 3 {
		t.Fatalf("current key: %+v %v", a, err)
	}
	if a, err := m.CheckAuditReceipt(sign(oldPriv, until.Add(-time.Second))); !errors.Is(err, model.ErrReplacedKey) || a.Seq != 3 {
		t.Fatalf("replaced key: %+v %v", a, err)
	}
	if _, err := m.CheckAuditReceipt(sign(oldPriv, until)); !errors.Is(err, entitlement.ErrSignature) {
		t.Fatalf("a replaced key signs nothing new: %v", err)
	}
	_, stranger, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := m.CheckAuditReceipt(sign(stranger, until.Add(-time.Hour))); !errors.Is(err, entitlement.ErrSignature) {
		t.Fatalf("foreign key: %v", err)
	}
}
