package account

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"papierleicht.de/e-rechnung-studio/internal/entitlement"
)

// serveTrial mimics GET /api/trial and POST /api/trial/start. The caller
// holds f.mu.
func (f *fakeServer) serveTrial(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "auth-token" || f.revoked {
		writeJSON(w, 401, map[string]string{"message": "The request requires valid record authorization token."})
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/api/trial" {
		writeJSON(w, 200, map[string]bool{"available": f.trialStatus == http.StatusOK})
		return
	}
	f.trialBody = nil
	_ = json.NewDecoder(r.Body).Decode(&f.trialBody)
	if f.trialStatus != http.StatusOK {
		writeJSON(w, f.trialStatus, map[string]string{"message": "Den kostenlosen Probemonat gibt es einmal je Konto."})
		return
	}
	// From now on the account has Plus as its free month.
	f.entStatus, f.plan, f.trialEnd = http.StatusOK, entitlement.PlanPlus, f.now.AddDate(0, 0, 30)
	writeJSON(w, 200, map[string]any{"status": "trialing", "plan": "plus", "periodEnd": f.trialEnd})
}

func signedInWithoutPlan(t *testing.T, f *fakeServer, m *Manager) {
	t.Helper()
	f.set(func() { f.entStatus = http.StatusPaymentRequired })
	if _, err := m.RequestCode(context.Background(), "kunde@example.com"); err != nil {
		t.Fatal(err)
	}
	if st, err := m.SignIn(context.Background(), "123456"); err != nil || st.State != StateSignedIn {
		t.Fatalf("sign-in: %+v %v", st, err)
	}
}

func TestTrialStartsPlusAndConfirmsTheNewsletter(t *testing.T) {
	f, pub := newFake(t)
	c := &clock{t: f.now}
	dir := t.TempDir()
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, dir, c)
	ctx := context.Background()

	// A server before the free month: no offer, signed out or in.
	if m.TrialOffer(ctx).Available {
		t.Fatal("offer from a server without the route")
	}
	f.set(func() { f.trialStatus = http.StatusOK })
	if !m.TrialOffer(ctx).Available {
		t.Fatal("no offer although the server knows the route")
	}
	if _, err := m.StartTrial(ctx, true, "app-onboarding"); err == nil {
		t.Fatal("started without signing in")
	}
	signedInWithoutPlan(t, f, m)
	if !m.TrialOffer(ctx).Available {
		t.Fatal("no offer for a new account")
	}
	// The consent is the customer's: never sent without it.
	if _, err := m.StartTrial(ctx, false, "app-onboarding"); err == nil || f.count("/api/trial/start") != 0 {
		t.Fatalf("started without the consent: %v", err)
	}

	var seen []Status
	m.OnChange(func(st Status) { seen = append(seen, st) })
	res, err := m.StartTrial(ctx, true, "app-onboarding")
	if err != nil {
		t.Fatal(err)
	}
	end := f.now.AddDate(0, 0, 30).Format(time.RFC3339)
	if res.Outcome != TrialStarted || res.PeriodEnd != end {
		t.Fatalf("result %+v", res)
	}
	if f.trialBody["newsletter"] != true || f.trialBody["source"] != "app-onboarding" || f.trialBody["consent"] != "button-trial" {
		t.Fatalf("sent %v", f.trialBody)
	}
	st := res.Status
	if st.State != StatePlus || !st.Trial || st.TrialEnd != end || st.Notice != "" || !m.HasFeature(entitlement.FeatureFinTS) {
		t.Fatalf("status %+v", st)
	}
	if len(seen) == 0 || !seen[len(seen)-1].Trial {
		t.Fatalf("window not told: %+v", seen)
	}
	// The newsletter needs no confirmation mail any more.
	want := Newsletter{Email: "kunde@example.com", RequestedAt: "2026-10-26T12:00:00Z", Confirmed: true}
	if n := m.Newsletter(); n != want {
		t.Fatalf("newsletter note %+v", n)
	}
	// A second device signs in while the free month runs: asking again
	// shows it running instead of used up, and notes no consent.
	dir2 := t.TempDir()
	m2 := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, dir2, c)
	if _, err := m2.RequestCode(ctx, "kunde@example.com"); err != nil {
		t.Fatal(err)
	}
	if st, err := m2.SignIn(ctx, "123456"); err != nil || !st.Trial {
		t.Fatalf("second device: %+v %v", st, err)
	}
	f.set(func() { f.trialStatus = http.StatusConflict })
	res2, err := m2.StartTrial(ctx, true, "app-settings")
	if err != nil || res2.Outcome != TrialStarted || res2.PeriodEnd != end || !res2.Status.Trial {
		t.Fatalf("second device asks again: %+v %v", res2, err)
	}
	if n := m2.Newsletter(); n.Email != "" {
		t.Fatalf("second device noted a consent: %+v", n)
	}
	f.set(func() { f.trialStatus = http.StatusOK })
	// A restart reads the free month from the keychain.
	if st := newManager(t, f.srv.URL, pub, m.cfg.Vault, dir, c).Status(); !st.Trial || st.TrialEnd != end {
		t.Fatalf("after restart %+v", st)
	}

	// At the end the token has expired, also offline, and the server
	// confirms it: Plus pauses with a reason.
	c.add(30 * 24 * time.Hour)
	f.set(func() { f.now = c.now() })
	if st := m.Status(); st.State != StateSignedIn || st.Trial || st.NoticeKind != NoticeTrialEnded {
		t.Fatalf("expired offline %+v", st)
	}
	f.set(func() { f.entStatus = http.StatusPaymentRequired })
	st, err = m.Refresh(ctx, true)
	if err != nil || st.State != StateSignedIn || st.Trial || st.NoticeKind != NoticeTrialEnded || st.Notice != trialEndedNotice {
		t.Fatalf("after the end %+v %v", st, err)
	}
	// Booking Plus afterwards is a plain subscription again.
	f.set(func() { f.entStatus, f.trialEnd = http.StatusOK, time.Time{} })
	if st, err = m.Refresh(ctx, true); err != nil || st.State != StatePlus || st.Trial || st.TrialEnd != "" || st.Notice != "" {
		t.Fatalf("after booking %+v %v", st, err)
	}
}

func TestTrialOutcomesWithoutAStart(t *testing.T) {
	f, pub := newFake(t)
	c := &clock{t: f.now}
	dir := t.TempDir()
	m := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, dir, c)
	ctx := context.Background()
	signedInWithoutPlan(t, f, m)

	// The server does not know the free month: hide the offer, no error.
	res, err := m.StartTrial(ctx, true, "app-settings")
	if err != nil || res.Outcome != TrialUnavailable {
		t.Fatalf("unknown route: %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, trialFile)); err == nil {
		t.Fatal("an unknown route was remembered as used")
	}

	// Used up: an outcome the window answers with the plain newsletter.
	f.set(func() { f.trialStatus = http.StatusConflict })
	if m.TrialOffer(ctx).Available {
		t.Fatal("offer for an account that used its free month")
	}
	res, err = m.StartTrial(ctx, true, "app-settings")
	if err != nil || res.Outcome != TrialUsed || res.Status.State != StateSignedIn {
		t.Fatalf("used: %+v %v", res, err)
	}
	if n := m.Newsletter(); n.Email != "" {
		t.Fatalf("newsletter noted without a start: %+v", n)
	}
	// Signed out, this installation does not offer it again.
	if _, err := m.SignOut(ctx); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.trialStatus = http.StatusOK })
	if m.TrialOffer(ctx).Available {
		t.Fatal("offer returned after signing out")
	}

	// Limits keep the server's words; no connection has its own.
	m2 := newManager(t, f.srv.URL, pub, &memVault{m: map[string]string{}}, t.TempDir(), c)
	signedInWithoutPlan(t, f, m2)
	f.set(func() { f.trialStatus = http.StatusTooManyRequests })
	if _, err := m2.StartTrial(ctx, true, "app-settings"); err == nil || err.Error() != "Den kostenlosen Probemonat gibt es einmal je Konto." {
		t.Fatalf("limit: %v", err)
	}
	f.srv.Close()
	if _, err := m2.StartTrial(ctx, true, "app-settings"); err != errNewsletterOffline {
		t.Fatalf("offline: %v", err)
	}
	if m2.TrialOffer(ctx).Available {
		t.Fatal("offer without a connection")
	}
}
