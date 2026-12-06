/** Labels and periods for the bank statement archive. */
import { dateLabel } from "./format.ts";

const monthFormatter = new Intl.DateTimeFormat("de-DE", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});

/** "2026-10" → "Oktober 2026". */
export function monthLabel(month: string): string {
  const [year, number] = month.split("-").map(Number);
  if (!year || !number) return month;
  return monthFormatter.format(new Date(Date.UTC(year, number - 1, 1)));
}

/** The first and last day of a month ("2026-02" → 2026-02-01, 2026-02-28). */
export function monthBounds(month: string): [string, string] {
  const [year, number] = month.split("-").map(Number);
  const last = new Date(Date.UTC(year, number, 0)).getUTCDate();
  return [`${month}-01`, `${month}-${String(last).padStart(2, "0")}`];
}

/** The month before the given day, as "YYYY-MM". */
export function previousMonth(now = new Date()): string {
  const d = new Date(now.getFullYear(), now.getMonth() - 1, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}

/** A whole month by its name, any other period by its days. */
export function periodLabel(from: string, to: string): string {
  const month = from.slice(0, 7);
  const [first, last] = monthBounds(month);
  if (from === first && to === last) return monthLabel(month);
  return `${dateLabel(from)} – ${dateLabel(to)}`;
}

/** The sentence for months without a statement, newest first. */
export function missingText(months: string[]): string {
  const named = months.slice(0, 3).map(monthLabel);
  const rest = months.length - named.length;
  const list = named.length > 1 ? `${named.slice(0, -1).join(", ")} und ${named.at(-1)}` : named[0];
  if (rest > 0) {
    return `Für ${named.join(", ")} und ${rest} weitere ${rest === 1 ? "Monat" : "Monate"} mit Umsätzen fehlt noch ein Kontoauszug.`;
  }
  return `Für ${list} ${months.length === 1 ? "fehlt" : "fehlen"} noch ${months.length === 1 ? "der Kontoauszug" : "die Kontoauszüge"}. Dort gibt es Umsätze, die kein abgelegter Auszug abdeckt.`;
}
