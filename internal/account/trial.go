package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// The free month: an account that never had a subscription gets Plus for 30
// days as a thank-you for subscribing to the newsletter. The server starts
// and ends it; nothing is charged and nothing renews. The app asks for it
// after the sign-in with the e-mail code, which proves the address, so the
// newsletter needs no confirmation mail.

const trialEndedNotice = "Dein Probemonat ist beendet. Die Plus-Funktionen pausieren, deine Daten bleiben. Die App läuft als Community-Version mit allen lokalen Funktionen weiter."

// Outcomes of StartTrial.
const (
	// TrialStarted: the free month runs, started now or earlier, e.g. from
	// another device.
	TrialStarted = "started"
	// TrialUsed: the account had its free month or a subscription before.
	TrialUsed = "used"
	// TrialUnavailable: the server does not offer the free month.
	TrialUnavailable = "unavailable"
)

// TrialOffer says whether to offer the free month here.
type TrialOffer struct {
	Available bool `json:"available"`
}

// TrialResult is the answer to StartTrial. PeriodEnd is set when the free
// month started.
type TrialResult struct {
	Outcome   string `json:"outcome"`
	PeriodEnd string `json:"periodEnd"`
	Status    Status `json:"status"`
}

// trialNote remembers that this installation asked for the free month, so
// the offer does not return after signing out.
type trialNote struct {
	Email   string `json:"email"`
	Outcome string `json:"outcome"`
	At      string `json:"at"`
}

const trialFile = "trial.json"

var trialSource = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

func (m *Manager) trialNote() trialNote {
	var n trialNote
	if m.cfg.DataDir == "" {
		return n
	}
	if raw, err := os.ReadFile(filepath.Join(m.cfg.DataDir, trialFile)); err == nil {
		_ = json.Unmarshal(raw, &n)
	}
	return n
}

// TrialOffer asks whether the free month can be offered. Signed in, the
// server answers for the account. Signed out, the app only learns whether
// the server knows the free month at all; the account is checked at the
// start. Without an answer nothing is offered: the start needs the server.
func (m *Manager) TrialOffer(ctx context.Context) TrialOffer {
	if !m.configured() {
		return TrialOffer{}
	}
	m.mu.Lock()
	signedIn, token := m.sess != nil, ""
	if signedIn {
		token = m.sess.AuthToken
	}
	m.mu.Unlock()
	if signedIn && token == "" {
		// The session expired; signing in again comes first.
		return TrialOffer{}
	}
	if !signedIn && m.trialNote().Outcome != "" {
		return TrialOffer{}
	}
	var out struct {
		Available bool `json:"available"`
	}
	err := m.client.json(ctx, "GET", "/api/trial", token, nil, &out)
	switch {
	case err == nil:
		return TrialOffer{Available: out.Available}
	case !signedIn && StatusOf(err) == http.StatusUnauthorized:
		// The route exists and wants a sign-in.
		return TrialOffer{Available: true}
	}
	return TrialOffer{}
}

// StartTrial starts the free month for the signed-in account. newsletter is
// the customer's consent to the newsletter, given in the window; without it
// nothing is sent. source names the place in the app, e.g. "app-onboarding".
// An account that cannot get the free month and a server that does not know
// it are outcomes, not errors.
func (m *Manager) StartTrial(ctx context.Context, newsletter bool, source string) (TrialResult, error) {
	if !m.configured() {
		return TrialResult{Status: m.Status()}, ErrNotConfigured
	}
	if !newsletter {
		return TrialResult{Status: m.Status()}, errors.New("Setze zuerst den Haken beim Newsletter. Der Probemonat ist unser Dankeschön für deine Anmeldung.")
	}
	if !trialSource.MatchString(source) {
		source = "app"
	}
	token, err := m.authToken()
	if err != nil {
		return TrialResult{Status: m.Status()}, errors.New("Melde dich zuerst mit dem Code aus der E-Mail an.")
	}
	m.mu.Lock()
	email := m.sess.Email
	m.mu.Unlock()
	now := m.cfg.Now().UTC().Format("2006-01-02T15:04:05Z")

	m.netMu.Lock()
	defer m.netMu.Unlock()
	var out struct {
		PeriodEnd time.Time `json:"periodEnd"`
	}
	err = m.client.json(ctx, "POST", "/api/trial/start", token, map[string]any{"newsletter": true, "source": source, "consent": "button-trial"}, &out)
	switch status := StatusOf(err); {
	case err == nil:
	case errors.Is(err, ErrOffline) || errors.Is(err, context.DeadlineExceeded):
		return TrialResult{Status: m.Status()}, errNewsletterOffline
	case status == http.StatusNotFound:
		return TrialResult{Outcome: TrialUnavailable, Status: m.Status()}, nil
	case status == http.StatusConflict:
		// The free month can still run: started on another device, or the
		// answer to the first request got lost.
		if st := m.Status(); st.Trial {
			_ = m.writeNote(trialFile, trialNote{Email: email, Outcome: TrialStarted, At: now})
			return TrialResult{Outcome: TrialStarted, PeriodEnd: st.TrialEnd, Status: st}, nil
		}
		_ = m.writeNote(trialFile, trialNote{Email: email, Outcome: TrialUsed, At: now})
		return TrialResult{Outcome: TrialUsed, Status: m.Status()}, nil
	case status == http.StatusUnauthorized:
		return TrialResult{Status: m.Status()}, m.authError(err)
	default:
		return TrialResult{Status: m.Status()}, err
	}
	// The notes only spare questions; the free month runs without them.
	_ = m.writeNote(trialFile, trialNote{Email: email, Outcome: TrialStarted, At: now})
	_ = m.writeNote(newsletterFile, Newsletter{Email: email, RequestedAt: now, Confirmed: true})
	// Plus is active from now on. If this request fails, the next refresh
	// fetches the entitlement; the free month has started either way.
	_ = m.fetchEntitlementLocked(ctx)
	return TrialResult{Outcome: TrialStarted, PeriodEnd: out.PeriodEnd.UTC().Format(time.RFC3339), Status: m.changed()}, nil
}
