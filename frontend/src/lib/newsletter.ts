/** A plain address the server accepts: no display name, a dot in the domain. */
export function validNewsletterEmail(value: string): boolean {
  return /^[^\s@<>"]+@[^\s@<>"]+\.[^\s@<>".]+$/.test(value.trim());
}

/** "2026-11-02T09:30:00Z" as the local date "02.11.2026". */
export function newsletterDate(value: string): string {
  const date = new Date(value);
  if (!value || Number.isNaN(date.getTime())) return "einem früheren Tag";
  return date.toLocaleDateString("de-DE", { day: "2-digit", month: "2-digit", year: "numeric" });
}

/**
 * The consent to the newsletter is the click on a button, never a tick box.
 * The text next to the button names it; the account server stores that text
 * as proof, word for word (consentText there, by the kind the app sends:
 * "button-trial" for the free month, "button-newsletter" for the newsletter
 * alone). Change both together.
 */
export const trialConsentButton = "Abonnieren und Plus 30 Tage mitnehmen";
export const trialConsent =
  `Mit „${trialConsentButton}“ meldest du dich zum papierleicht-Newsletter an: neue Funktionen, Updates, Tipps und ein Überblick aus Chat & Markt. ` +
  "Abmelden geht jederzeit über den Link in jeder E-Mail.";
/** Shown once the free month is put off: where it waits. */
export const trialLaterNote =
  "Plus 30 Tage gratis kannst du jederzeit nachholen: Einstellungen → Konto & Abo, mit dem Newsletter.";
export const newsletterConsentButton = "Kostenlos abonnieren";
export const newsletterConsent =
  `Mit „${newsletterConsentButton}“ willigst du ein, dass papierleicht dir Neuigkeiten zu papierleicht und einen Überblick aus Chat & Markt per E-Mail schickt. ` +
  "Du bekommst zuerst eine E-Mail zur Bestätigung. Abmelden kannst du dich jederzeit mit einem Klick in jeder E-Mail.";

export const newsletterPrivacyURL = "https://papierleicht.de/datenschutz#newsletter";
