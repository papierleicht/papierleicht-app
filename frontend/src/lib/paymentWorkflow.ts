import type {
  PaymentBalance,
  PaymentMethod,
} from "../../bindings/papierleicht.de/core/store/models";
import { dateLabel, statusLabel } from "./format.ts";

export function paymentMoney(amount: string | number, currency = "EUR"): string {
  return new Intl.NumberFormat("de-DE", { style: "currency", currency }).format(Number(amount));
}
/** Banks export UTF-8 or Windows-1252; only valid UTF-8 is read as such. */
export function decodeCSV(data: ArrayBuffer): string {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(data);
  } catch {
    return new TextDecoder("windows-1252").decode(data);
  }
}
/** What the customer still owes: refunds waiting for a credit note are not asked for again. */
export function collectable(balance: PaymentBalance): number {
  const cents = Number(balance.remaining) * 100 - Number(balance.awaitingCredit ?? 0) * 100;
  return Math.round(cents) / 100;
}
/**
 * What is missing on an advance another invoice took over: that invoice names an
 * amount as received, and a payment taken back since leaves part of it open. Only
 * that part can be entered again; the rest of the advance belongs to the invoice.
 */
export function missingOnAbsorbed(balance: PaymentBalance): number {
  return balance.absorbedBy ? Math.max(0, Number(balance.remaining) || 0) : 0;
}
/**
 * What a correction with a negative total still owes back: to the customer for
 * an issued one, from the supplier for a received one. Without a payment its
 * whole amount counts as "overpaid"; a refund settles it, as for a credit note.
 */
export function refundOwed(balance: PaymentBalance): number {
  return !balance.credit && Number(balance.gross) < 0 ? Number(balance.overpaid) || 0 : 0;
}
/** Whether nothing is left to do on the invoice: paid or set off, and no refund owed. */
export function settledState(balance: PaymentBalance): boolean {
  return (
    (balance.state === "bezahlt" || balance.state === "verrechnet") && refundOwed(balance) <= 0
  );
}
/**
 * Whether a credit note is set off against its invoice: no money goes either way,
 * so the card offers no payment and no refund.
 */
export function creditSetOff(balance: PaymentBalance): boolean {
  return !!balance.credit && balance.state === "verrechnet";
}
export function paymentTitle(balance: PaymentBalance): string {
  if (balance.absorbedBy) return `In ${balance.absorbedBy} enthalten`;
  if (balance.planNeedsReview) return "Ratenplan prüfen";
  if (refundOwed(balance) > 0)
    return balance.direction === "incoming" ? "Erstattung offen" : "Auszuzahlen";
  if (balance.state === "bezahlt") return "Bezahlt";
  // The payment of the faulty invoice it replaces paid it.
  if (balance.state === "verrechnet" && balance.replacesNumber) return "Bezahlt";
  if (balance.state === "verrechnet") return "Verrechnet";
  if (balance.state === "ausgebucht") return "Ausgebucht";
  if (balance.state === "gutschrift-offen") return "Rechnungskorrektur fehlt";
  if (balance.credit) return balance.direction === "incoming" ? "Erstattung offen" : "Auszuzahlen";
  if (balance.state === "überfällig")
    return balance.installments ? "Rate überfällig" : "Überfällig";
  if (balance.installments) return "Ratenzahlung";
  return balance.state === "teilbezahlt" ? "Teilweise bezahlt" : "Offen";
}
/**
 * The badge of an invoice: for an issued one its payment state (Offen, Überfällig,
 * Teilweise bezahlt, Bezahlt), or what settled it without a payment.
 */
export function invoiceBadge(
  status: string,
  balance?: PaymentBalance,
): { label: string; class: string } {
  if (status !== "issued" || !balance) return { label: statusLabel(status), class: status };
  // An issued invoice names how far it is paid, so the header and the list agree.
  if (balance.absorbedBy || balance.state === "ausgebucht" || balance.state === "verrechnet")
    return { label: paymentTitle(balance), class: "settled" };
  if (settledState(balance)) return { label: paymentTitle(balance), class: "paid" };
  if (balance.state === "überfällig" || balance.planNeedsReview)
    return { label: paymentTitle(balance), class: "overdue" };
  return { label: paymentTitle(balance), class: "issued" };
}
export function paymentDescription(balance: PaymentBalance): string {
  if (balance.absorbedBy)
    return missingOnAbsorbed(balance) > 0
      ? `Rechnung ${balance.absorbedBy} nennt ${paymentMoney(balance.gross, balance.currency)} als erhalten, davon fehlen ${paymentMoney(missingOnAbsorbed(balance), balance.currency)}. Erfasse die aufgehobene Zahlung neu.`
      : `Was noch offen war, ist Teil der Rechnung ${balance.absorbedBy}. Zahlungen erfasst du dort.`;
  if (balance.planNeedsReview)
    return "Eine frühere Zahlung hat sich geändert. Aktualisiere die Vereinbarung.";
  if (refundOwed(balance) > 0)
    return `${paymentMoney(balance.overpaid, balance.currency)} ${balance.direction === "incoming" ? "vom Lieferanten" : "an den Kunden"}`;
  if (balance.state === "bezahlt")
    return Number(balance.overpaid) > 0
      ? `Überzahlung: ${paymentMoney(balance.overpaid, balance.currency)}`
      : Number(balance.adjusted) > 0
        ? `Davon ${paymentMoney(balance.adjusted ?? 0, balance.currency)} als Skonto abgezogen`
        : "";
  if (balance.state === "verrechnet" && balance.replacesNumber)
    return `${paymentMoney(balance.credited ?? 0, balance.currency)} aus der Zahlung auf ${balance.replacesNumber}`;
  if (balance.state === "verrechnet")
    return balance.credit
      ? `${paymentMoney(balance.credited ?? 0, balance.currency)} mit ${balance.correctsNumber || "der Rechnung"} verrechnet`
      : `${paymentMoney(balance.credited ?? 0, balance.currency)} mit Stornorechnung oder Rechnungskorrektur ausgeglichen`;
  if (balance.state === "ausgebucht")
    return `${paymentMoney(balance.writtenOff ?? 0, balance.currency)} als uneinbringlich ausgebucht`;
  if (balance.state === "gutschrift-offen")
    return `${paymentMoney(balance.awaitingCredit ?? 0, balance.currency)} erstattet`;
  if (balance.credit)
    return `${paymentMoney(balance.remaining, balance.currency)} ${balance.direction === "incoming" ? "vom Lieferanten" : "an den Kunden"}`;
  if (balance.installments && balance.nextDate)
    return `${paymentMoney(balance.nextAmount, balance.currency)} ${balance.state === "überfällig" ? "fällig seit" : "am"} ${dateLabel(balance.nextDate)}`;
  return `${paymentMoney(collectable(balance), balance.currency)} offen`;
}

/** Payment means code (BT-81) of cash. */
export const meansCash = "10";

/** The ways a payment can be made, as the form offers them. */
export const paymentWays = [
  { id: "cash", label: "Bar", hint: "Bargeld erhalten oder ausgezahlt." },
  {
    id: "noncash",
    label: "Nicht bar",
    hint: "Überweisung, Lastschrift, Karte oder ein anderer Zahlungsdienst.",
  },
  {
    id: "offset",
    label: "Verrechnet",
    hint: "Mit einer Gegenforderung oder Gegenleistung ausgeglichen, ohne Geldfluss.",
  },
] as const;

/** A way the form offers: cash, not cash or settled by offset. */
export type PaymentWay = (typeof paymentWays)[number]["id"];

/** The way a new payment starts with: cash if the invoice asks for cash. */
export function defaultPaymentWay(balance: PaymentBalance | null): PaymentWay {
  return balance?.meansCode === meansCash ? "cash" : "noncash";
}

/** How the payment list names the way of a payment, saying when it is derived. */
export function paymentWayLabel(method: PaymentMethod | undefined): string {
  if (!method) return "";
  if (method.offset) return "verrechnet";
  if (!method.derived) return method.cash ? "bar" : "nicht bar";
  return method.cash
    ? "bar (abgeleitet: Zahlungsart der Rechnung ist Barzahlung)"
    : "nicht bar (ohne Angabe erfasst)";
}

/** The part of the payments settled by offset, as a plain decimal; "" if none. */
export function offsetTotal(
  payments: { id: string; amount: string; revokedAt?: string }[],
  methods: Record<string, PaymentMethod | undefined>,
): string {
  const cents = payments
    .filter((p) => !p.revokedAt && methods[p.id]?.offset)
    .reduce((sum, p) => sum + Math.round(Number(p.amount) * 100), 0);
  return cents ? (cents / 100).toFixed(2) : "";
}
