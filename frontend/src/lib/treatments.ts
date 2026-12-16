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
  if (kind === "vat") return "Zählt in Ergebnis und EÜR.";
  if (kind === "tax")
    return "Zählt nicht als Einnahme oder Ausgabe, mindert aber die Rücklage für das gewählte Jahr.";
  return "Zählt nicht als Einnahme oder Ausgabe. Du kannst die Einordnung jederzeit aufheben.";
}

/** Payments of these kinds are for a tax year, which need not be the year they were booked. */
export const hasTaxYear = (kind: string) => kind === "tax" || kind === "tradetax";

/**
 * The year a tax payment is probably for: a year its purpose names right after
 * the tax ("ESt 2025", "EINK.ST 4VJ.26"), else the only year in it, else the
 * year it was booked.
 * Like the backend's guess for payments without a chosen year. The user decides.
 */
export function suggestTaxYear(text: string, bookingDate: string): number {
  const booked = Number(bookingDate.slice(0, 4));
  const plausible = (year: number) => year >= booked - 6 && year <= booked + 1;
  const named =
    /(?:est|steuer|solz|soli|kist|gewst|eink\.?\s?st|gew\.?\s?st|ki\.?\s?st|vz|vorausz\w*|abschlussz\w*|bescheid)\W{0,3}(?:\d\.?\s?(?:vj|quartal|q)\W{0,3})?(20\d\d|\d\d)\b/i.exec(
      text,
    );
  // The Finanzkassen write two digits: "EINK.ST 4VJ.26".
  const year = named ? Number(named[1].length === 2 ? `20${named[1]}` : named[1]) : 0;
  if (named && plausible(year)) return year;
  const years = [...new Set((text.match(/\b20\d\d\b/g) ?? []).map(Number))];
  return years.length === 1 && plausible(years[0]) ? years[0] : booked;
}

/** What a booking with a tax office looks like, or "". The user decides. */
export function suggestTreatment(partner: string, text: string): "vat" | "tax" | "tradetax" | "" {
  const purpose = text.toLocaleLowerCase("de-DE");
  if (/gewerbesteuer|\bgewst\b|\bgew\.\s?st\b/.test(purpose)) return "tradetax";
  if (!/finanzamt|finanzkasse|bundeskasse|steuerkasse/i.test(partner)) return "";
  if (/einkommensteuer|\best\b|\beink\.\s?st\b|solidarit|kirchensteuer/.test(purpose)) return "tax";
  if (/umsatzsteuer|\bust\b|\bums\.\s?st\b|ust-?va|voranmeldung/.test(purpose)) return "vat";
  return "";
}
