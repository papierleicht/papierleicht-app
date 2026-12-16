/** Bookings without an invoice: what they are and what the app suggests. */

import { typedCents } from "./allocation.ts";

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

/** Short names for the parts of a split booking, so that each fits its field at 900 px. */
export const shortTreatmentLabels: Record<string, string> = {
  vat: "Umsatzsteuer",
  tradetax: "Gewerbesteuer",
  tax: "Private Steuer",
  private: "Private Zahlung",
  transfer: "Umbuchung",
  reserve: "Rücklagen",
  loan: "Darlehen",
  passthrough: "Durchlaufender Posten",
  other: "Sonstiges",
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

/** The kind of a booking split on several kinds, e.g. a debit of the tax office. */
export const SPLIT = "split";

/** The name of a classification, also of a split booking. */
export const treatmentLabel = (kind: string) =>
  kind === SPLIT ? "Aufgeteilt" : (treatmentLabels[kind] ?? kind);

/** One share of a split booking as the dialog edits it: the amount as typed. */
export type SplitPart = { kind: string; amount: string; taxYear: number };

// Taxes as tax offices and municipalities name them in the purpose, with the
// kind they are classified as. Longer names come first.
const taxNames =
  /einkommensteuer|eink\.?\s?st\b|\best\b|solidarit\w*|\bsolz\b|\bsoli\b|kirchensteuer|\bki\.?\s?st\b|umsatzsteuer|ums\.?\s?st\b|\bust\b|gewerbesteuer|gew\.?\s?st\b/gi;
const kindOfTax = (name: string) =>
  /^(?:ums|ust|umsatz)/i.test(name) ? "vat" : /^gew/i.test(name) ? "tradetax" : "tax";
const euroAmount = /\b(\d{1,3}(?:\.\d{3})+|\d+),(\d{2})\s?(?:EUR\b|€)/gi;

/**
 * How a tax office's debit of several taxes splits, read from its purpose:
 * "EINK.ST 4VJ.26 2.910,00EUR UMS.ST NOV.26 1.284,57EUR" names each tax with
 * its amount. Only when every tax named has exactly one amount after it and
 * they add up to the booking; otherwise null. Taxes of one kind and year are
 * added up. The user decides.
 */
export function suggestSplit(
  partner: string,
  text: string,
  cents: number,
  bookingDate: string,
): SplitPart[] | null {
  if (!/finanz|steuer|kasse|stadt|gemeinde/i.test(partner)) return null;
  const names = [...text.matchAll(taxNames)];
  if (names.length < 2) return null;
  const parts: (SplitPart & { cents: number })[] = [];
  for (const [i, name] of names.entries()) {
    const segment = text.slice(name.index, names[i + 1]?.index ?? text.length);
    const amounts = [...segment.matchAll(euroAmount)];
    if (amounts.length !== 1) return null;
    const value = Number(amounts[0][1].replaceAll(".", "")) * 100 + Number(amounts[0][2]);
    const kind = kindOfTax(name[0]);
    const taxYear = hasTaxYear(kind) ? suggestTaxYear(segment, bookingDate) : 0;
    const same = parts.find((p) => p.kind === kind && p.taxYear === taxYear);
    if (same) same.cents += value;
    else parts.push({ kind, amount: "", taxYear, cents: value });
  }
  const total = parts.reduce((sum, p) => sum + p.cents, 0);
  if (parts.length < 2 || total !== Math.abs(cents)) return null;
  return parts.map(({ cents: value, ...p }) => ({ ...p, amount: centsInput(value) }));
}

/** The parts of a split booking in one line: "Private Steuer 480,00 € für 2026, …". */
export function splitSummary(parts: { kind: string; amount: string; taxYear?: number }[]): string {
  return parts
    .map(
      (p) =>
        `${treatmentLabels[p.kind] ?? p.kind} ${Number(p.amount).toLocaleString("de-DE", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} €` +
        (p.taxYear ? ` für ${p.taxYear}` : ""),
    )
    .join(", ");
}

/** Cents as an amount to type: 291000 → "2910,00". */
export const centsInput = (cents: number) =>
  `${Math.trunc(cents / 100)},${String(cents % 100).padStart(2, "0")}`;

/** What is wrong with a split of a booking of cents, or "". */
export function splitProblem(
  parts: { amount: string }[],
  cents: number,
  money: (cents: number) => string,
): string {
  if (parts.length < 2) return "Teile den Bankumsatz in mindestens zwei Teile.";
  const typed = parts.map((p) => typedCents(p.amount));
  if (typed.some((value) => !value)) return "Gib für jeden Teil einen Betrag ein.";
  const rest = Math.abs(cents) - typed.reduce((sum, value) => sum + value, 0);
  if (rest > 0) return `Es fehlen noch ${money(rest)}.`;
  if (rest < 0) return `Die Teile sind ${money(-rest)} zu hoch.`;
  return "";
}
