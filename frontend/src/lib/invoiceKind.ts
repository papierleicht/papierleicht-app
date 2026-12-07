import type { InvoiceDraft } from "../../bindings/papierleicht.de/core/model/models";

/**
 * What the line "Art" above the sheet names and offers. The advance invoice is
 * an invoice with a mark of its own, so it is one choice among the kinds.
 */
export type DocumentKind = "invoice" | "advance" | "credit-note" | "corrected-invoice";

export interface DocumentKindChoice {
  id: DocumentKind;
  label: string;
  hint: string;
}

type KindDraft = Pick<
  InvoiceDraft,
  "kind" | "advancePayment" | "finalBilling" | "precedingInvoiceNumber"
>;

export function documentKind(draft: Pick<InvoiceDraft, "kind" | "advancePayment">): DocumentKind {
  if (draft.kind === "credit-note" || draft.kind === "corrected-invoice") return draft.kind;
  return draft.advancePayment ? "advance" : "invoice";
}

const choices: DocumentKindChoice[] = [
  {
    id: "invoice",
    label: "Rechnung",
    hint: "Für eine Lieferung oder Leistung, die erbracht ist oder mit der Rechnung erbracht wird.",
  },
  {
    id: "advance",
    label: "Anzahlungsrechnung",
    hint: "Du verlangst Geld, bevor die Leistung erbracht ist. Den Rest rechnest du später in der ausgestellten Anzahlungsrechnung mit „Rest abrechnen“ ab.",
  },
  {
    id: "credit-note",
    label: "Gutschrift",
    hint: "Du schreibst deinem Kunden einen Betrag gut. Für eine Rechnung aus papierleicht geht das schneller in der ausgestellten Rechnung unter „Mehr“.",
  },
  {
    id: "corrected-invoice",
    label: "Rechnungskorrektur",
    hint: "Ändert eine frühere Rechnung und nennt ihre Nummer. Gedacht für Rechnungen, die nicht in papierleicht stehen.",
  },
];

/**
 * The kinds to choose from. A Kleinunternehmer gets the advance invoice too:
 * it changes no tax there, but it is the way to "Rest abrechnen".
 */
export function documentKindChoices(): DocumentKindChoice[] {
  return choices;
}

/**
 * What the mark changes for the user's own way of taxing. The app never derives
 * the mark from a date, so the sentence also says who decides.
 */
export function advanceKindHint(basis: "soll" | "ist"): string {
  const own = "Ob eine Rechnung eine Anzahlung ist, legst nur du fest.";
  return basis === "ist"
    ? `Bei deiner Ist-Versteuerung ändert sich an der Umsatzsteuer nichts. ${own}`
    : `Die App rechnet die Umsatzsteuer einer Anzahlungsrechnung dem Zahlungseingang zu, nur für den bezahlten Anteil. ${own}`;
}

/** Sets the kind and the mark of the advance invoice together. */
export function applyDocumentKind(
  draft: Pick<InvoiceDraft, "kind" | "advancePayment">,
  kind: DocumentKind,
): void {
  draft.kind = kind === "advance" ? "invoice" : kind;
  if (kind === "advance") draft.advancePayment = true;
  else delete draft.advancePayment;
}

/** A remainder invoice is made from its advances and keeps its kind. */
export function documentKindFixed(draft: Pick<InvoiceDraft, "finalBilling">): boolean {
  return !!draft.finalBilling;
}

/** Whether the dialog asks for the invoice a document refers to. */
export function refersToInvoice(
  kind: DocumentKind,
  draft: Pick<InvoiceDraft, "precedingInvoiceNumber">,
): boolean {
  return kind === "credit-note" || kind === "corrected-invoice" || !!draft.precedingInvoiceNumber;
}

/** What the line "Art" says, with the invoice a document belongs to. */
export function documentKindLine(draft: KindDraft): string {
  if (draft.kind === "invoice" && draft.finalBilling?.mode === "remainder") {
    const numbers = (draft.finalBilling.advances ?? []).map((a) => a.number).filter(Boolean);
    return numbers.length ? `Restrechnung zu ${numbers.join(", ")}` : "Restrechnung";
  }
  const label = choices.find((c) => c.id === documentKind(draft))?.label ?? "Rechnung";
  return draft.kind !== "invoice" && draft.precedingInvoiceNumber
    ? `${label} zu Rechnung ${draft.precedingInvoiceNumber}`
    : label;
}

type ListedDocument = { kind?: string; precedingInvoiceNumber?: string };

const listNames: Record<string, [string, string]> = {
  invoice: ["Rechnung", "Rechnungen"],
  "credit-note": ["Gutschrift", "Gutschriften"],
  "corrected-invoice": ["Rechnungskorrektur", "Rechnungskorrekturen"],
};

/** What a list row says about a document that is not an ordinary invoice. */
export function listKindLabel(item: ListedDocument): string {
  if (item.kind !== "credit-note" && item.kind !== "corrected-invoice") return "";
  const label = listNames[item.kind][0];
  return item.precedingInvoiceNumber ? `${label} zu ${item.precedingInvoiceNumber}` : label;
}

/** The amount a list shows: a credit note lowers what the customer owes. */
export function listAmount(item: ListedDocument & { gross: string }): string {
  return item.kind === "credit-note" && item.gross !== ""
    ? String(-Number(item.gross))
    : item.gross;
}

/** "3 Rechnungen" or "3 Rechnungen, 1 Gutschrift": credit notes are not counted as invoices. */
export function documentCount(items: ListedDocument[]): string {
  const counts = new Map<string, number>();
  for (const item of items) {
    const kind = item.kind && listNames[item.kind] ? item.kind : "invoice";
    counts.set(kind, (counts.get(kind) ?? 0) + 1);
  }
  if (!items.length) counts.set("invoice", 0);
  return Object.keys(listNames)
    .filter((kind) => counts.has(kind))
    .map((kind) => {
      const n = counts.get(kind)!;
      return `${n} ${listNames[kind][n === 1 ? 0 : 1]}`;
    })
    .join(", ");
}

/**
 * Whether a document can start a new invoice: a credit note or a correction
 * carries texts and signs that belong to the invoice it corrects.
 */
export function usableAsTemplate(item: ListedDocument): boolean {
  return !item.kind || item.kind === "invoice";
}
