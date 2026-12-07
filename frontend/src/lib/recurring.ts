export const recurringIntervals = [
  ["weekly", "wöchentlich"],
  ["every-2-weeks", "alle 2 Wochen"],
  ["every-4-weeks", "alle 4 Wochen"],
  ["monthly", "monatlich"],
  ["every-2-months", "alle 2 Monate"],
  ["quarterly", "vierteljährlich"],
  ["half-yearly", "halbjährlich"],
  ["yearly", "jährlich"],
] as const;

export function recurringIntervalLabel(interval: string): string {
  return recurringIntervals.find(([id]) => id === interval)?.[1] ?? interval;
}

export function recurringStatusLabel(status: string): string {
  if (status === "paused") return "Pausiert";
  if (status === "ended") return "Beendet";
  return "Aktiv";
}

export function recurringBadgeClass(status: string): string {
  return status === "active" ? "paid" : "draft";
}

/** The waiting drafts of one recurring invoice, "" when none waits. */
export function recurringDraftsLabel(count: number): string {
  if (!count) return "";
  return count === 1 ? "1 Entwurf wartet" : `${count} Entwürfe warten`;
}

export function recurringRunMessage(created: number): string {
  return created === 1
    ? "Neuer Entwurf aus einer Dauerrechnung. Prüfe ihn und stelle ihn aus."
    : `${created} neue Entwürfe aus Dauerrechnungen. Prüfe sie und stelle sie aus.`;
}

/** Billing before the period starts is the case where the supply is still open. */
export function billsInAdvance(nextDate: string, periodStart: string): boolean {
  return Boolean(nextDate && periodStart) && periodStart >= nextDate;
}

export function recurringPlansLabel(count: number): string {
  return `${count} ${count === 1 ? "Dauerrechnung" : "Dauerrechnungen"}`;
}

/**
 * The invoices a plan can start from: issued ones with an amount to pay, so
 * drafts and credit notes are left out. The search looks at number and customer.
 */
export function repeatableInvoices<
  T extends { status: string; gross: string; number: string; customerName: string; kind?: string },
>(invoices: T[], query: string): T[] {
  const needle = query.trim().toLocaleLowerCase("de");
  return invoices.filter(
    (invoice) =>
      invoice.status !== "draft" &&
      (!invoice.kind || invoice.kind === "invoice") &&
      Number(invoice.gross) > 0 &&
      (!needle ||
        `${invoice.number} ${invoice.customerName}`.toLocaleLowerCase("de").includes(needle)),
  );
}
