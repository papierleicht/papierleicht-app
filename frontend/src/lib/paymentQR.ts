import type { Company, InvoiceDraft } from "../../bindings/papierleicht.de/core/model/models";

/** A payment QR code only exists for SEPA transfers in euros, never on credit notes. */
export function canHavePaymentQR(
  draft: Pick<InvoiceDraft, "kind" | "currency" | "paymentMeansCode">,
  company: Pick<Company, "paymentMeansCode">,
): boolean {
  return (
    draft.kind !== "credit-note" &&
    (draft.currency || "EUR") === "EUR" &&
    (draft.paymentMeansCode || company.paymentMeansCode || "58") === "58"
  );
}
