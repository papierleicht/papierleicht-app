/** UI helpers for incomes without an invoice. Go stores the authoritative values. */

export type IncomeKind = "legacy" | "other" | "asset" | "refund" | "return";

/** short helps to choose, hint explains the choice. */
export const incomeKinds: { id: IncomeKind; label: string; short: string; hint: string }[] = [
  {
    id: "legacy",
    label: "Rechnung aus einem anderen Programm",
    short: "Ein Kunde bezahlt eine Rechnung, die nicht aus dieser App ist",
    hint: "Ein Kunde bezahlt eine Rechnung, die du nicht mit dieser App geschrieben hast, zum Beispiel aus dem Altbestand.",
  },
  {
    id: "other",
    label: "Sonstige Betriebseinnahme",
    short: "Provision, Werbung, Zinsen, Zuschuss, Versicherung",
    hint: "Zum Beispiel Provisionen, Werbeeinnahmen, Zinsen, Zuschüsse oder Ersatz von einer Versicherung.",
  },
  {
    id: "asset",
    label: "Verkauf von Anlagevermögen",
    short: "Zum Beispiel ein Auto oder einen Laptop",
    hint: "Du hast etwas verkauft, das du im Betrieb abschreibst, zum Beispiel ein Auto oder einen Laptop. Den Restbuchwert trägst du in der EÜR selbst ein. Der Hinweis dazu steht unter „Steuern“.",
  },
  {
    id: "refund",
    label: "Gutschrift oder Rückzahlung eines Lieferanten",
    short: "Ein Einkauf ist günstiger geworden",
    hint: "Der Einkauf ist günstiger geworden. Die Ausgabe und die Vorsteuer sinken.",
  },
  {
    id: "return",
    label: "Rücklastschrift: Zahlung kam zurück",
    short: "Deine Zahlung ist zurückgekommen, die Rechnung bleibt offen",
    hint: "Deine Zahlung an einen Lieferanten ist zurückgekommen, die Rechnung bleibt offen. Die Ausgabe sinkt, die Vorsteuer bleibt. Zahlst du später noch einmal, erfasse die neue Zahlung mit „Keine Umsatzsteuer ausgewiesen“, sonst zählt die Vorsteuer doppelt.",
  },
];

export function incomeKindLabel(kind: string): string {
  return incomeKinds.find((k) => k.id === kind)?.label ?? "Einnahme";
}

/** How money without a bank booking came in. */
export const incomeWays = [
  { id: "bank", label: "Auf das Bankkonto" },
  { id: "cash", label: "Bar" },
  { id: "private", label: "Auf ein privates Konto" },
  { id: "offset", label: "Verrechnet" },
] as const;

export const incomeWayLabels: Record<string, string> = {
  bank: "auf das Bankkonto",
  cash: "bar",
  private: "auf ein privates Konto",
  offset: "verrechnet",
};

export interface IncomeLike {
  bookingId: string;
  paidWith?: string;
  cancelledAt?: string;
  date: string;
  gross: string;
}

/** How the money came; with a booking, or when nothing is stored, by bank. */
export function incomeWay(x: Pick<IncomeLike, "bookingId" | "paidWith">): string {
  return x.bookingId ? "bank" : x.paidWith || "bank";
}

/** Recorded by hand, came by bank, and its bank booking is not linked yet. */
export function awaitsBooking(x: IncomeLike): boolean {
  return !x.cancelledAt && !x.bookingId && incomeWay(x) === "bank";
}

/** Incomes of the same day and amount, which may be the same money. */
export function similarIncomes<T extends IncomeLike>(list: T[], date: string, gross: string): T[] {
  const amount = Number(gross);
  if (!date || !(amount > 0)) return [];
  return list.filter((x) => !x.cancelledAt && x.date === date && Number(x.gross) === amount);
}

export function fromSupplier(kind: string): boolean {
  return kind === "refund" || kind === "return";
}

/** The rates offered for a kind; small businesses charge no Umsatzsteuer. */
export function incomeRates(kind: string, smallBusiness: boolean): { id: string; label: string }[] {
  const taxed = [
    { id: "19", label: "19 % Umsatzsteuer" },
    { id: "7", label: "7 % Umsatzsteuer" },
    { id: "mixed", label: "19 % und 7 % gemischt" },
  ];
  if (fromSupplier(kind)) return [...taxed, { id: "none", label: "Keine Umsatzsteuer" }];
  if (kind === "asset")
    return smallBusiness
      ? [{ id: "exempt", label: "Verkauf als Kleinunternehmer, ohne Umsatzsteuer" }]
      : [...taxed, { id: "exempt", label: "Steuerfreier Umsatz (§ 4 UStG)" }];
  const none = {
    id: "none",
    label: "Kein Umsatz (z. B. echter Zuschuss, Schadensersatz)",
  };
  if (smallBusiness)
    return [{ id: "exempt", label: "Umsatz als Kleinunternehmer, ohne Umsatzsteuer" }, none];
  return [
    ...taxed,
    { id: "exempt", label: "Steuerfreier Umsatz (§ 4 UStG)" },
    { id: "eu", label: "Keine, Unternehmen im EU-Ausland" },
    { id: "abroad", label: "Keine, Unternehmen außerhalb der EU" },
    none,
  ];
}

export function rateLabel(rate: string): string {
  return (
    {
      "19": "19 %",
      "7": "7 %",
      mixed: "19 % und 7 %",
      exempt: "steuerfrei",
      eu: "keine, Unternehmen im EU-Ausland",
      abroad: "keine, Unternehmen außerhalb der EU",
      none: "keine",
    }[rate] ?? rate
  );
}

const types: Record<string, string> = {
  pdf: "application/pdf",
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  png: "image/png",
  heic: "image/heic",
  xml: "application/xml",
  eml: "message/rfc822",
};

/** Files that can prove an income, for a file dialog. */
export const incomeAccept =
  ".pdf,.jpg,.jpeg,.png,.heic,.xml,.eml,application/pdf,image/*,message/rfc822";
export const incomeFileError =
  "Hänge ein PDF, ein Foto (JPG, PNG, HEIC), eine XML-Rechnung oder eine E-Mail (.eml) an.";

/** Type of a file that proves an income, or "" if the app does not take it. */
export function incomeFileType(name: string): string {
  return types[name.split(".").pop()?.toLowerCase() ?? ""] ?? "";
}

/** What is still open of an archived invoice, or null without an amount. */
export function openOfLegacy(gross: string, paid: string): number | null {
  const total = Number(gross);
  if (!gross || !Number.isFinite(total) || total <= 0) return null;
  return Math.round((total - (Number(paid) || 0)) * 100) / 100;
}

/** By how much an amount exceeds what is open of an archived invoice; 0 if not. */
export function overAssigned(gross: string, paid: string, amount: string): number {
  const open = openOfLegacy(gross, paid);
  const value = Number(amount);
  if (open === null || !(value > 0)) return 0;
  return Math.max(0, Math.round((value - open) * 100) / 100);
}

/** Says that more is assigned to an archived invoice than it is worth, or "". */
export function overAssignedHint(gross: string, paid: string, amount: string): string {
  const over = overAssigned(gross, paid, amount);
  if (!over) return "";
  const euro = (value: number) =>
    value.toLocaleString("de-DE", { style: "currency", currency: "EUR" });
  const open = Math.max(0, openOfLegacy(gross, paid) ?? 0);
  return open
    ? `Von diesem Beleg sind nur noch ${euro(open)} offen. Du ordnest ${euro(over)} mehr zu. Prüfe, ob er der richtige ist.`
    : "Dieser Beleg ist schon ganz zugeordnet. Prüfe, ob er der richtige ist, sonst zählt der Betrag doppelt.";
}
