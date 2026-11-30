/** Reads and writes dates the way people type and paste them in German. */

const pad = (n: number, length = 2) => String(n).padStart(length, "0");

function iso(year: number, month: number, day: number): string {
  const date = new Date(Date.UTC(year, month - 1, day));
  const real =
    date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day;
  return real && year >= 1900 && year <= 2200 ? `${pad(year, 4)}-${pad(month)}-${pad(day)}` : "";
}

/** 26 is 2026, 98 is 1998: at most 30 years ahead of today. */
function fullYear(text: string, today: string): number {
  const year = Number(text);
  if (text.length > 2) return year;
  const now = Number(today.slice(0, 4));
  const century = now - (now % 100);
  return century + year > now + 30 ? century + year - 100 : century + year;
}

/**
 * The date in a typed or pasted text as YYYY-MM-DD, or "" if there is none:
 * 29.11.2026, 29.11.26, 29.11. (this year), 29112026, 291126, 29/11/2026,
 * 2026-11-29, heute, gestern.
 */
export function parseDateInput(text: string, today: string): string {
  const value = text.trim().toLowerCase();
  if (!value) return "";
  if (value === "heute") return today;
  if (value === "gestern") return shiftDate(today, -1);
  let m = /^(\d{4})-(\d{1,2})-(\d{1,2})(?:t.*)?$/.exec(value);
  if (m) return iso(Number(m[1]), Number(m[2]), Number(m[3]));
  m = /^(\d{2})(\d{2})(\d{4}|\d{2})$/.exec(value);
  if (m) return iso(fullYear(m[3], today), Number(m[2]), Number(m[1]));
  m = /^(\d{1,2})\s*[.,/\-\s]\s*(\d{1,2})(?:\s*[.,/\-\s]\s*(\d{4}|\d{2})?)?$/.exec(value);
  if (m)
    return iso(
      m[3] ? fullYear(m[3], today) : Number(today.slice(0, 4)),
      Number(m[2]),
      Number(m[1]),
    );
  return "";
}

/** Whether a text names its day completely, so typing can be taken over at once. */
export function completeDateInput(text: string): boolean {
  const value = text.trim();
  return (
    /^\d{4}-\d{2}-\d{2}$/.test(value) ||
    /^\d{8}$/.test(value) ||
    /^\d{1,2}\s*[.,/\-\s]\s*\d{1,2}\s*[.,/\-\s]\s*\d{4}$/.test(value)
  );
}

/** YYYY-MM-DD as TT.MM.JJJJ for the field. */
export function showDateInput(value: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(value ?? "");
  return m ? `${m[3]}.${m[2]}.${m[1]}` : "";
}

export function shiftDate(value: string, days: number): string {
  const date = new Date(`${value}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) return value;
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}
