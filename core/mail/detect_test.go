package mail

import (
	"context"
	"errors"
	"net"
	"net/url"
	"testing"
)

func TestDetectPreset(t *testing.T) {
	servers := map[string]string{
		"muster-gmbh.de.": "mx00.ionos.de.",
		"altkunde.de.":    "mx01.kundenserver.de.",
		"laden.de.":       "smtpin.rzone.de.",
		"agentur.de.":     "ASPMX.L.GOOGLE.COM.",
		"kanzlei.de.":     "kanzlei-de.mail.protection.outlook.com.",
		"eigen.de.":       "mail.eigen.de.",
		"fake.de.":        "mx.notionos.de.",
	}
	lookup := func(_ context.Context, domain string) ([]*net.MX, error) {
		host, ok := servers[domain]
		if !ok {
			return nil, errors.New("offline")
		}
		return []*net.MX{{Host: host}}, nil
	}
	for address, want := range map[string]string{
		"erika@gmail.com":           "gmail",
		" Erika@GMX.de ":            "gmx",
		"info@web.de":               "webde",
		"info@t-online.de":          "telekom",
		"info@hotmail.de":           "outlook",
		"info@icloud.com":           "icloud",
		"rechnung@muster-gmbh.de":   "ionos",
		"rechnung@altkunde.de":      "ionos",
		"rechnung@laden.de":         "strato",
		"rechnung@agentur.de":       "gmail",
		"rechnung@kanzlei.de":       "microsoft365",
		"rechnung@eigen.de":         "",
		"rechnung@fake.de":          "",
		"rechnung@nicht-da.example": "",
		"keine-adresse":             "",
		"":                          "",
	} {
		if got := detectPreset(context.Background(), address, lookup); got != want {
			t.Errorf("detectPreset(%q) = %q, want %q", address, got, want)
		}
	}
}

func TestPresetGuides(t *testing.T) {
	ids := map[string]bool{}
	for _, p := range Presets() {
		ids[p.ID] = true
		if p.Hint == "" {
			t.Errorf("%s: no hint", p.ID)
		}
		if len(p.Steps) > 0 && p.PasswordLabel == "" {
			t.Errorf("%s: steps without the name of the password", p.ID)
		}
		if (p.LinkURL == "") != (p.LinkLabel == "") {
			t.Errorf("%s: incomplete link", p.ID)
		}
		if p.LinkURL != "" {
			if u, err := url.Parse(p.LinkURL); err != nil || u.Scheme != "https" {
				t.Errorf("%s: link %q", p.ID, p.LinkURL)
			}
		}
		if _, err := NormalizeAccount(Account{Host: p.Host, Port: p.Port, Security: p.Security, FromAddress: "a@example.de"}); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
	for domain, id := range providerDomains {
		if !ids[id] {
			t.Errorf("%s: unknown preset %q", domain, id)
		}
	}
	for _, host := range providerHosts {
		if !ids[host.preset] {
			t.Errorf("%s: unknown preset %q", host.suffix, host.preset)
		}
	}
}
