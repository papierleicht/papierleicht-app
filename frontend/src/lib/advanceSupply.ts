import type { InvoiceDraft } from "../../bindings/papierleicht.de/core/model/models";

/**
 * Whether the day of the supply can change the tax of an issued advance invoice:
 * only under Soll-Versteuerung, not once it was paid before the day it names, and
 * not once a final or remainder invoice took it over (takenOver): what was unpaid
 * is part of that invoice. A recorded day stays visible there.
 */
export function asksForSupply(
  draft: Pick<
    InvoiceDraft,
    "kind" | "status" | "advancePayment" | "suppliedOn" | "paidAt" | "deliveryDate" | "periodEnd"
  >,
  setup: { smallBusiness: boolean; taxBasis: string } | null,
  takenOver = false,
): boolean {
  if (!setup || setup.smallBusiness || setup.taxBasis === "ist") return false;
  if (!draft.advancePayment || draft.kind !== "invoice" || draft.status === "draft") return false;
  if (draft.suppliedOn) return true;
  if (takenOver) return false;
  const planned = draft.deliveryDate || draft.periodEnd || "";
  const paidInTime =
    draft.status === "paid" && !!planned && !!draft.paidAt && draft.paidAt.slice(0, 10) <= planned;
  return !paidInTime;
}

/**
 * What the card about the day of the supply says. Without a day it also says
 * when the card is not needed at all: a remainder invoice written right away
 * names the day of the supply itself, and then this one disappears. As a line
 * of the card "Rest abrechnen" (beside) the text is short: the button for the
 * remainder invoice is right above it.
 */
export function supplyText(
  suppliedOn: string,
  supplied: (day: string) => string,
  beside = false,
): string {
  if (suppliedOn)
    return `Am ${supplied(suppliedOn)}. Was bis dahin nicht bezahlt war, zählt seitdem zur Umsatzsteuer.`;
  if (beside)
    return "Nur nötig, wenn die Leistung fertig ist und du die Restrechnung erst später schreibst: Die Umsatzsteuer entsteht dann in der Regel auch ohne Zahlung.";
  return "Nach der Leistung entsteht die Umsatzsteuer in der Regel auch ohne Zahlung. Trage den Tag hier nur ein, wenn die Leistung fertig ist und du die Restrechnung erst später schreibst. Schreibst du sie gleich mit „Rest abrechnen“, brauchst du das nicht: Der Tag der Leistung steht dann in der Restrechnung.";
}
