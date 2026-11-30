/** Filters and sums of the journal. Go decides what an entry counts as. */

export type JournalGroup = "" | "in" | "out" | "other" | "open" | "noproof";

export const journalGroups: { id: JournalGroup; label: string; title?: string }[] = [
  { id: "", label: "Alle" },
  {
    id: "open",
    label: "Zuordnen",
    title: "Bankumsätze, die noch keiner Rechnung, Einnahme oder Ausgabe zugeordnet sind",
  },
  { id: "in", label: "Einnahmen" },
  { id: "out", label: "Ausgaben" },
  {
    id: "noproof",
    label: "Ohne Beleg",
    title: "Einnahmen und Ausgaben, zu denen noch ein Beleg fehlt",
  },
  {
    id: "other",
    label: "Privat und Sonstiges",
    title: "Umbuchungen, private Zahlungen und anderes, das nicht als Einnahme oder Ausgabe zählt",
  },
];

/** What waits for the user is listed from all years, whatever the period. */
export const isTask = (group: JournalGroup): boolean => group === "open" || group === "noproof";

/** A group the journal still offers; a remembered one may be gone. */
export const knownGroup = (group: string | undefined): JournalGroup =>
  journalGroups.find((g) => g.id === group)?.id ?? "";

export interface JournalRow {
  group: string;
  category: string;
  account: string;
  partner: string;
  text: string;
  number: string;
  date: string;
  amount: string;
  currency: string;
  /** "document", "self" (Eigenbeleg), "statement" or "" while one is missing. */
  proof: string;
  kind: string;
}

export interface JournalFilter {
  group: JournalGroup;
  category: string;
  account: string;
  query: string;
}

function inGroup(row: JournalRow, group: JournalGroup): boolean {
  if (!group) return true;
  if (group === "noproof") return !row.proof && (row.kind === "expense" || row.kind === "income");
  return row.group === group;
}

export function filterJournal<T extends JournalRow>(rows: T[], filter: JournalFilter): T[] {
  const words = filter.query.trim().toLocaleLowerCase("de-DE");
  return rows.filter(
    (row) =>
      inGroup(row, filter.group) &&
      (!filter.category || row.category === filter.category) &&
      (!filter.account || row.account === filter.account) &&
      (!words ||
        [
          row.partner,
          row.text,
          row.number,
          row.category,
          row.amount.replace(".", ","),
          row.date.split("-").reverse().join("."),
        ]
          .join(" ")
          .toLocaleLowerCase("de-DE")
          .includes(words)),
  );
}

/** Money in and out of the rows in euro, in cents to avoid rounding. */
export function journalSums(rows: JournalRow[]): { income: number; expenses: number } {
  let income = 0;
  let expenses = 0;
  for (const row of rows) {
    if (row.currency !== "EUR") continue;
    const cents = Math.round(Number(row.amount) * 100);
    if (row.group === "in") income += cents;
    if (row.group === "out") expenses -= cents;
  }
  return { income: income / 100, expenses: expenses / 100 };
}

export interface JournalHint {
  title: string;
  description: string;
  /** Said next to the purpose, e.g. that only the rest of a booking is open. */
  note?: string;
}

/** What the app found for a booking that waits for an assignment. */
export function reviewHint(review: {
  twin?: { source: string } | null;
  suggestions?: { invoice: { number: string } }[] | null;
  incomes?: { reasons?: string[] | null }[] | null;
}): JournalHint {
  if (review.twin)
    return {
      title: "Wahrscheinlich doppelt",
      description:
        review.twin.source === "bank" ? "schon per FinTS abgerufen" : "schon aus einer CSV-Datei",
    };
  const found = review.suggestions ?? [];
  if (found.length)
    return {
      title: "Rechnung gefunden",
      description:
        found.length === 1 && found[0].invoice.number
          ? `${found[0].invoice.number} · bitte prüfen`
          : "bitte prüfen",
    };
  if (review.incomes?.some((x) => x.reasons?.includes("Betrag")))
    return { title: "Einnahme gefunden", description: "bitte prüfen" };
  return { title: "Nicht zugeordnet", description: "jetzt zuordnen" };
}

/** The state of a row; hint is what the app found for a booking still open. */
export function journalState(row: JournalRow, hint?: JournalHint): JournalHint {
  if (row.kind === "open")
    return hint ?? { title: "Nicht zugeordnet", description: "jetzt zuordnen" };
  if (row.group === "other")
    return { title: row.category, description: "zählt nicht als Einnahme oder Ausgabe" };
  const title = row.group === "in" ? "Einnahme" : row.kind === "income" ? "Erstattung" : "Ausgabe";
  return {
    title,
    description:
      row.category +
      (row.proof === "self"
        ? " · Eigenbeleg"
        : row.proof || row.kind === "treatment"
          ? ""
          : " · ohne Beleg"),
  };
}

/** Years to choose from, this one first, back to the first entry. */
export function journalYears(current: number, first: number): number[] {
  const last = Math.min(first || current, current);
  return Array.from({ length: current - last + 1 }, (_, i) => current - i);
}

/** An IBAN by its last digits; other names, such as "bar", stay. */
export function shortAccount(account: string): string {
  return /^[A-Z]{2}\d{2}[A-Z0-9]{8,}$/.test(account) ? `Konto …${account.slice(-4)}` : account;
}

/** Distinct values for a filter, in German order. */
export function journalChoices(rows: JournalRow[], key: "category" | "account"): string[] {
  return [...new Set(rows.map((row) => row[key]).filter(Boolean))].sort((a, b) =>
    a.localeCompare(b, "de-DE"),
  );
}
