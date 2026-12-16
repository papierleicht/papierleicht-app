// What "Stornieren oder korrigieren" offers, and what each choice becomes.
export type CorrectionPurpose = "cancel" | "reduce" | "charge" | "replace";

export const correctionPurposes: { id: CorrectionPurpose; label: string; result: string }[] = [
  { id: "cancel", label: "Ganz stornieren", result: "Stornorechnung" },
  { id: "reduce", label: "Betrag mindern", result: "Rechnungskorrektur" },
  { id: "charge", label: "Mehr berechnen", result: "Nachberechnung" },
  { id: "replace", label: "Fehler beheben", result: "Stornorechnung und neue Rechnung" },
];

export const correctionGrounds = [
  { id: "discount", label: "Preisnachlass" },
  { id: "return", label: "Rückgabe" },
  { id: "dropped", label: "Entfallene Leistung" },
  { id: "other", label: "Anderer Grund" },
];

export function groundLabel(id: string | undefined): string {
  return correctionGrounds.find((g) => g.id === id)?.label ?? "";
}

type Named = {
  kind?: string;
  correctionPurpose?: string;
  advancePayment?: boolean;
  finalBilling?: { mode?: string } | null;
};

/** The name of a document for its reader, as the app names it everywhere. */
export function documentName(d: Named): string {
  if (d.kind === "credit-note")
    return d.correctionPurpose === "cancel" || d.correctionPurpose === "replace"
      ? "Stornorechnung"
      : "Rechnungskorrektur";
  if (d.kind === "corrected-invoice") return "Berichtigte Rechnung";
  if (d.advancePayment) return "Anzahlungsrechnung";
  if (d.finalBilling?.mode === "remainder") return "Restrechnung";
  if (d.correctionPurpose === "charge") return "Nachberechnung";
  return "Rechnung";
}

/** The purpose a draft was made for, as the window marks it. */
export function draftPurpose(d: Named & { replacesInvoiceId?: string }): CorrectionPurpose | "" {
  if (d.kind === "credit-note")
    return d.correctionPurpose === "cancel" || d.correctionPurpose === "replace"
      ? (d.correctionPurpose as CorrectionPurpose)
      : "reduce";
  if (d.replacesInvoiceId) return "replace";
  if (d.correctionPurpose === "charge") return "charge";
  return "";
}

type Listed = { number: string; kind?: string; purpose?: string; precedingInvoiceNumber?: string };

/** Leaves out invoices a Stornorechnung already took back in full. */
export function notCancelled<T extends Listed>(invoices: T[], all: Listed[]): T[] {
  const cancelled = new Set(
    all
      .filter(
        (d) => d.kind === "credit-note" && (d.purpose === "cancel" || d.purpose === "replace"),
      )
      .map((d) => d.precedingInvoiceNumber),
  );
  return invoices.filter((item) => !cancelled.has(item.number));
}
