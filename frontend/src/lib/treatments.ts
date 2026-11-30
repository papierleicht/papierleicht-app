/** Bookings without an invoice: what they are and what the app suggests. */

export const treatmentLabels: Record<string, string> = {
  vat: "Umsatzsteuer an oder vom Finanzamt",
  tradetax: "Gewerbesteuer an oder von der Gemeinde",
  tax: "Private Steuer (z. B. Einkommensteuer)",
  private: "Private Zahlung",
  transfer: "Umbuchung zwischen eigenen Konten",
  reserve: "Rücklagen",
  loan: "Darlehen: Auszahlung oder Tilgung",
  passthrough: "Kaution oder durchlaufender Posten",
  other: "Sonstiges, ohne Rechnung",
};

/** What can be chosen: the trade tax only concerns a trade. */
export function treatmentKinds(freelance: boolean): [string, string][] {
  return Object.entries(treatmentLabels).filter(([kind]) => !(freelance && kind === "tradetax"));
}

/** What the choice does to the figures, in one line. */
export function treatmentEffect(kind: string): string {
  return kind === "vat"
    ? "Zählt in Ergebnis und EÜR."
    : "Zählt nicht als Einnahme oder Ausgabe. Du kannst die Einordnung jederzeit aufheben.";
}

/** What a booking with a tax office looks like, or "". The user decides. */
export function suggestTreatment(partner: string, text: string): "vat" | "tax" | "tradetax" | "" {
  const purpose = text.toLocaleLowerCase("de-DE");
  if (/gewerbesteuer/.test(purpose)) return "tradetax";
  if (!/finanzamt|finanzkasse|bundeskasse|steuerkasse/i.test(partner)) return "";
  if (/einkommensteuer|\best\b|solidarit|kirchensteuer/.test(purpose)) return "tax";
  if (/umsatzsteuer|\bust\b|ust-?va|voranmeldung/.test(purpose)) return "vat";
  return "";
}
