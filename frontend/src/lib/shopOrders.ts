import { shopProviderByID } from "./shopProviders.ts";

/** Presentation helpers only; order and invoice totals are calculated by the backend. */
export function shopProviderLabel(provider: string): string {
  return shopProviderByID(provider)?.label ?? provider;
}

export function shopOrderState(order: {
  invoiceId: string;
  reviewReason: string;
  conversionError?: string;
  awaitingRelease?: boolean;
}): "invoice" | "review" | "waiting" | "ready" {
  if (order.invoiceId) return "invoice";
  if (shopOrderReviewReason(order)) return "review";
  // The shop has not released it for invoicing yet, e.g. unpaid prepayment.
  return order.awaitingRelease ? "waiting" : "ready";
}

/**
 * State of sending the issued invoice back to a shop that asks for it. The
 * shop holding the invoice and the customer having it are told apart: only
 * deliveredAt means the customer got it.
 */
export function shopUploadLabel(order: {
  upload?: {
    sentAt?: string;
    error?: string;
    delivery?: string;
    deliveredAt?: string;
  } | null;
}): { text: string; failed: boolean } | null {
  const upload = order.upload;
  if (!upload) return null;
  if (upload.deliveredAt)
    return {
      text: `Der Shop hat die Rechnung am ${shopDate(upload.deliveredAt)} verschickt`,
      failed: false,
    };
  if (upload.sentAt) {
    if (upload.delivery === "shop")
      return {
        text: "Liegt im Shop, er verschickt die Rechnung selbst",
        failed: false,
      };
    if (upload.delivery === "manual")
      return {
        text: "Liegt im Shop, dort noch von Hand verschicken",
        failed: false,
      };
    // The shop does not report what happens to the invoice.
    return { text: "Rechnung an den Shop übertragen", failed: false };
  }
  if (upload.error) return { text: upload.error, failed: true };
  return null;
}

export function shopOrderReviewReason(order: {
  reviewReason: string;
  conversionError?: string;
}): string {
  return order.reviewReason || order.conversionError || "";
}

export function shopMoney(gross: string, currency: string): string {
  if (!/^-?\d+(?:\.\d+)?$/.test(gross)) return "—";
  const amount = Number(gross);
  if (!Number.isFinite(amount)) return "—";
  try {
    return new Intl.NumberFormat("de-DE", { style: "currency", currency }).format(amount);
  } catch {
    return `${gross} ${currency}`;
  }
}

export function shopDate(value: string, withTime = false, sourceCalendar = false): string {
  if (!value) return "Noch nicht synchronisiert";
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "—";
  if (sourceCalendar && !withTime) {
    const day = /^(\d{4})-(\d{2})-(\d{2})T/.exec(value);
    if (day) return `${day[3]}.${day[2]}.${day[1]}`;
  }
  return withTime ? date.toLocaleString("de-DE") : date.toLocaleDateString("de-DE");
}

export function shopPaymentLabel(order: { paid: boolean; reviewReason: string }): string {
  return order.paid ? "Bereits bezahlt" : order.reviewReason ? "Zahlung prüfen" : "Zahlung offen";
}

export function shopImportDate(now = new Date()): string {
  const date = new Date(now);
  date.setDate(date.getDate() - 30);
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}
