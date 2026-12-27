/** German display formatting. These helpers never calculate invoice totals. */
import { typedPrice } from "./priceInput.ts";

const moneyFormatters = new Map<string, Intl.NumberFormat>();
/** Throws for a currency that is no three-letter code. */
function moneyFormatter(currency: string): Intl.NumberFormat {
  let formatter = moneyFormatters.get(currency);
  if (!formatter) {
    formatter = new Intl.NumberFormat("de-DE", { style: "currency", currency });
    moneyFormatters.set(currency, formatter);
  }
  return formatter;
}

/** An amount with its currency: 1234.5 → 1.234,50 €. Every amount on screen is written here. */
export function amountLabel(value: string | number, currency = "EUR"): string {
  if (value === "") return "—";
  const amount = typeof value === "string" ? Number(value.replace(",", ".")) : value;
  if (!Number.isFinite(amount)) return "—";
  try {
    return moneyFormatter(currency || "EUR").format(amount);
  } catch {
    return `${value} ${currency}`;
  }
}

/** The same for a whole number of the smallest unit, as banks send it: 123450 → 1.234,50 €. */
export function minorAmountLabel(value: number, currency = "EUR"): string {
  if (!Number.isSafeInteger(value)) return "Betrag außerhalb des sicheren Zahlenbereichs";
  try {
    const digits = moneyFormatter(currency).resolvedOptions().maximumFractionDigits ?? 2;
    return amountLabel(value / 10 ** digits, currency);
  } catch {
    return `${value} ${currency} (kleinste Einheit)`;
  }
}

/** The size of a file or backup: 1 KB, 1,5 MB, 25 GB. */
export function sizeLabel(bytes: number): string {
  const decimal = (value: number) => value.toLocaleString("de-DE", { maximumFractionDigits: 1 });
  if (bytes < 1024 ** 2) return `${Math.max(1, Math.ceil(bytes / 1024))} KB`;
  if (bytes < 1024 ** 3) return `${decimal(bytes / 1024 ** 2)} MB`;
  return `${decimal(bytes / 1024 ** 3)} GB`;
}

/** Januar to Dezember. */
export const monthNames = Array.from({ length: 12 }, (_, i) =>
  new Date(2026, i, 1).toLocaleDateString("de-DE", { month: "long" }),
);

/** Today in the user's time zone as YYYY-MM-DD; toISOString would give the UTC date. */
export function localToday(now = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

export function dateLabel(value: string): string {
  const [year, month, day] = value.split("-");
  return year && month && day ? `${day}.${month}.${year}` : value || "—";
}

/** Date and time of a moment stored as ISO text: 27.12.2026, 17:17. */
export function dateTimeLabel(value: string): string {
  const date = new Date(value);
  if (!value || Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("de-DE", { dateStyle: "medium", timeStyle: "short" });
}

export function statusLabel(status: string): string {
  const labels: Record<string, string> = { draft: "Entwurf", issued: "Offen", paid: "Bezahlt" };
  return labels[status] ?? status;
}

/**
 * A typed German amount as the plain decimal the services expect: 1.234,50 →
 * 1234.50, 1.500 → 1500, 12.5 → 12.5. Every field for an amount reads it here.
 */
export function plainDecimal(value: string): string {
  const typed = value.trim();
  const sign = /^[-−]/.test(typed) ? "-" : "";
  const text = sign + typedPrice(typed.slice(sign.length));
  return text.includes(",") ? text.replaceAll(".", "").replace(",", ".") : text;
}
/** A stored decimal for an input field: 1234.50 → 1234,50. */
export const decimalInput = (value: string) => value.replace(".", ",");
