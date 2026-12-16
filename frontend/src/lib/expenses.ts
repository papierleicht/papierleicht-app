/** UI helpers for receipts and tax forms. Go stores the authoritative values. */

export const taxRates = [
  { id: "19", label: "19 % Umsatzsteuer" },
  { id: "7", label: "7 % Umsatzsteuer" },
  { id: "mixed", label: "19 % und 7 % gemischt" },
  { id: "0", label: "0 % (z. B. Solaranlage)" },
  { id: "none", label: "Keine Umsatzsteuer ausgewiesen" },
] as const;

/** Rarer cases, offered below the common rates under „Sonderfälle“. */
export const specialTaxRates = [
  { id: "reverse-charge-eu", label: "Reverse Charge, Anbieter EU" },
  { id: "reverse-charge", label: "Reverse Charge, außerhalb EU" },
  { id: "intra-community", label: "Ware aus der EU, 19 %" },
  { id: "intra-community-7", label: "Ware aus der EU, 7 %" },
] as const;

/** Goods a supplier in another EU country delivered tax-free (§ 1a UStG). */
export function isIntraCommunity(rate: string): boolean {
  return rate === "intra-community" || rate === "intra-community-7";
}

/** Categories that are goods rather than services. */
const goodsCategories = ["waren", "asset", "arbeitsmittel"];

/**
 * Whether to suggest the acquisition: goods chosen with the § 13b rate of an
 * EU supplier, which is meant for services.
 */
export function suggestsIntraCommunity(category: string, rate: string): boolean {
  return rate === "reverse-charge-eu" && goodsCategories.includes(category);
}

/** What an intra-community acquisition means for the Voranmeldung, in one line and without Kennzahlen. */
export function intraCommunityHint(net: number, rate: string, smallBusiness: boolean): string {
  const reduced = rate === "intra-community-7";
  const tax = (Math.round(net * (reduced ? 7 : 19)) / 100).toLocaleString("de-DE", {
    style: "currency",
    currency: "EUR",
  });
  return smallBusiness
    ? `Ware aus der EU ohne Umsatzsteuer, gekauft mit deiner USt-IdNr.: Die App meldet ${tax} Umsatzsteuer, die du zahlst; Vorsteuer ziehst du als Kleinunternehmer nicht ab.`
    : `Ware aus der EU ohne Umsatzsteuer, gekauft mit deiner USt-IdNr.: Die App meldet ${tax} Umsatzsteuer und zieht denselben Betrag als Vorsteuer ab, unterm Strich 0 €.`;
}

/** Receipts without VAT whose tax the business owes itself (§ 13b UStG). */
export function isReverseCharge(rate: string): boolean {
  return rate === "reverse-charge-eu" || rate === "reverse-charge";
}

/** What a reverse-charge receipt means for the Voranmeldung, in one line and without Kennzahlen. */
export function reverseChargeHint(net: number, rate: string, smallBusiness: boolean): string {
  const tax = (Math.round(net * 19) / 100).toLocaleString("de-DE", {
    style: "currency",
    currency: "EUR",
  });
  const what =
    rate === "reverse-charge-eu"
      ? "Dienstleistung aus der EU (z. B. Google, Meta)"
      : "Leistung von außerhalb der EU";
  return smallBusiness
    ? `${what}: Die App meldet ${tax} Umsatzsteuer, die du zahlst; Vorsteuer ziehst du als Kleinunternehmer nicht ab.`
    : `${what}: Die App meldet ${tax} Umsatzsteuer und zieht denselben Betrag als Vorsteuer ab, unterm Strich 0 €.`;
}

export const paidOptions = [
  { id: "bank", label: "Bank oder Karte" },
  { id: "cash", label: "Bar" },
  { id: "private", label: "Privat" },
  { id: "offset", label: "Verrechnet" },
  { id: "open", label: "Noch nicht bezahlt" },
] as const;

export const paidLabels: Record<string, string> = {
  bank: "per Bank",
  cash: "bar",
  private: "privat bezahlt",
  offset: "verrechnet",
};

/**
 * Useful lives of common purchases, one entry per number of years: computer
 * hardware with peripherals and software per BMF-Schreiben vom 22.02.2022, the
 * others per AfA-Tabelle AV (BMF, 15.12.2000). There is no default; the user
 * picks one deliberately or enters another one.
 */
export const usefulLives = [
  { years: 1, label: "Computer, Laptop, Tablet, Drucker, Software – 1 Jahr" },
  { years: 5, label: "Smartphone – 5 Jahre" },
  { years: 6, label: "Auto, Registrierkasse, Messestand – 6 Jahre" },
  { years: 7, label: "Kamera, Foto-, Video- und Tontechnik, Fahrrad, Motorrad – 7 Jahre" },
  {
    years: 8,
    label: "Telefon, Aktenvernichter, Ladeneinrichtung, mobile Bohrmaschine oder Säge – 8 Jahre",
  },
  { years: 9, label: "Lkw, Kehrmaschine – 9 Jahre" },
  { years: 10, label: "Kühlschrank, Waschmaschine – 10 Jahre" },
  { years: 11, label: "Anhänger, mobiles Klimagerät – 11 Jahre" },
  { years: 13, label: "Büromöbel, Laborgeräte – 13 Jahre" },
  { years: 14, label: "Stahlschrank, stationäre Säge – 14 Jahre" },
  { years: 20, label: "Photovoltaikanlage – 20 Jahre" },
];

/** Longest useful life the app accepts, in years. */
export const MAX_USEFUL_LIFE = 50;

/** A useful life typed in by the user in whole years, or 0 if it is not one. */
export function parseUsefulLife(value: string): number {
  const text = value.trim();
  const years = /^\d{1,2}$/.test(text) ? Number(text) : 0;
  return years <= MAX_USEFUL_LIFE ? years : 0;
}

export const GWG_LIMIT = 800;

export function yearsLabel(years: number): string {
  return years === 1 ? "1 Jahr" : `${years} Jahre`;
}

function parseAmount(value: string): number {
  const text = String(value).trim();
  // "1.190,00" uses dots for thousands; "10.70" uses a dot as decimal separator.
  const normalized = text.includes(",") ? text.replace(/\./g, "").replace(",", ".") : text;
  const amount = Number(normalized);
  return text && Number.isFinite(amount) ? amount : NaN;
}

/** Amount as the Go side expects it ("1190.00"), or "" if not a number. */
export function normalizeAmount(value: string): string {
  const amount = parseAmount(value);
  return Number.isFinite(amount) ? amount.toFixed(2) : "";
}

/**
 * Net and tax of a gross amount, rounded to cents like the Go side. For mixed
 * receipts `reduced` is the part taxed at 7 %; the rest is taxed at 19 %.
 */
export function splitGross(
  gross: string,
  rate: string,
  reduced = "",
): { net: number; tax: number } | null {
  const amount = parseAmount(gross);
  if (!(amount > 0)) return null;
  if (rate === "mixed") {
    const part = parseAmount(reduced);
    if (!(part > 0 && part < amount)) return null;
    const high = splitAt(Math.round((amount - part) * 100) / 100, 19);
    const low = splitAt(part, 7);
    return {
      net: Math.round((high.net + low.net) * 100) / 100,
      tax: Math.round((high.tax + low.tax) * 100) / 100,
    };
  }
  if (rate !== "19" && rate !== "7") return { net: amount, tax: 0 };
  return splitAt(amount, Number(rate));
}

function splitAt(amount: number, rate: number) {
  const net = Math.round((amount * 100 * 100) / (100 + rate)) / 100;
  return { net, tax: Math.round((amount - net) * 100) / 100 };
}

/** The glossary term that explains how a purchase of this net amount is deducted. */
export function assetTerm(net: number): "gwg" | "abschreibung" {
  return net <= GWG_LIMIT ? "gwg" : "abschreibung";
}

/** How a purchase is deducted: at once (GWG) or spread over its useful life. */
export function assetTreatment(net: number, years: number): string {
  if (net <= GWG_LIMIT)
    return "Bis 800 € netto wird der Betrag in der App im Jahr des Kaufs voll abgesetzt.";
  if (!years) return "Wähle, wie lange du es nutzt. Danach richtet sich die Abschreibung.";
  if (years === 1) return "In der App wird der Betrag im Jahr des Kaufs voll abgeschrieben.";
  const perYear = net / years;
  return `Die App schreibt über ${years} Jahre ab, etwa ${perYear.toLocaleString("de-DE", { style: "currency", currency: "EUR" })} pro Jahr (im ersten Jahr anteilig ab dem Kaufmonat).`;
}

export const attachmentTypes: Record<string, string> = {
  pdf: "application/pdf",
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  png: "image/png",
  heic: "image/heic",
  eml: "message/rfc822",
};

/** Files that can prove a receipt, for a file dialog. */
export const attachmentAccept =
  ".pdf,.jpg,.jpeg,.png,.heic,.eml,application/pdf,image/*,message/rfc822";

export function attachmentType(name: string): string {
  const ext = name.split(".").pop()?.toLowerCase() ?? "";
  return attachmentTypes[ext] ?? "";
}

/** Value as typed into ELSTER: German separators, no currency sign. */
export function elsterValue(amount: string, cents: boolean): string {
  const value = Number(amount);
  if (!Number.isFinite(value)) return amount;
  return value.toLocaleString("de-DE", {
    minimumFractionDigits: cents ? 2 : 0,
    maximumFractionDigits: cents ? 2 : 0,
    useGrouping: false,
  });
}

export const frequencyLabels: Record<string, string> = {
  monthly: "monatlich",
  quarterly: "vierteljährlich",
  yearly: "nur jährlich",
};
