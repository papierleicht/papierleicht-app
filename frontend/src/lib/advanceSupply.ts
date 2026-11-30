import type { InvoiceDraft } from "../../bindings/papierleicht.de/core/model/models";

/**
 * Whether the day of the supply can change the tax of an issued advance invoice:
 * only under Soll-Versteuerung, and not once it was paid before the day it names.
 * A recorded day stays visible there.
 */
export function asksForSupply(
  draft: Pick<
    InvoiceDraft,
    "kind" | "status" | "advancePayment" | "suppliedOn" | "paidAt" | "deliveryDate" | "periodEnd"
  >,
  setup: { smallBusiness: boolean; taxBasis: string } | null,
): boolean {
  if (!setup || setup.smallBusiness || setup.taxBasis === "ist") return false;
  if (!draft.advancePayment || draft.kind !== "invoice" || draft.status === "draft") return false;
  if (draft.suppliedOn) return true;
  const planned = draft.deliveryDate || draft.periodEnd || "";
  const paidInTime =
    draft.status === "paid" && !!planned && !!draft.paidAt && draft.paidAt.slice(0, 10) <= planned;
  return !paidInTime;
}
