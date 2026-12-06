import test from "node:test";
import assert from "node:assert/strict";
import {
  newsletterConsent,
  newsletterConsentButton,
  newsletterDate,
  trialConsent,
  trialConsentButton,
  validNewsletterEmail,
} from "./newsletter.ts";

test("newsletter accepts plain addresses only", () => {
  for (const ok of ["kunde@example.com", " a.b+news@firma.de "])
    assert.ok(validNewsletterEmail(ok), ok);
  for (const bad of ["", "kein-at", "a@b", "Name <a@example.com>", "a b@example.com", "a@example."])
    assert.ok(!validNewsletterEmail(bad), bad);
});

test("newsletter shows the request date in German", () => {
  assert.equal(newsletterDate("2026-11-02T09:30:00Z"), "02.11.2026");
  assert.equal(newsletterDate(""), "einem früheren Tag");
});

test("the consent names its button, what the newsletter brings and how to leave it", () => {
  // Word for word what the account server stores (consentText there).
  assert.equal(
    trialConsent,
    "Mit „Newsletter abonnieren und Plus gratis testen“ meldest du dich zum papierleicht-Newsletter an: neue Funktionen, Updates, Tipps und ein Überblick aus Chat & Markt. Abmelden geht jederzeit über den Link in jeder E-Mail.",
  );
  assert.equal(
    newsletterConsent,
    "Mit „Kostenlos abonnieren“ willigst du ein, dass papierleicht dir Neuigkeiten zu papierleicht und einen Überblick aus Chat & Markt per E-Mail schickt. Du bekommst zuerst eine E-Mail zur Bestätigung. Abmelden kannst du dich jederzeit mit einem Klick in jeder E-Mail.",
  );
  assert.ok(trialConsent.includes(`„${trialConsentButton}“`));
  assert.ok(newsletterConsent.includes(`„${newsletterConsentButton}“`));
});
