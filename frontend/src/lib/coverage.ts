import type {
  FinanceEntry,
  FinanceReport,
} from "../../bindings/papierleicht.de/core/service/models";

export type CashOnHand = { amount: number; latest: string; entries: FinanceEntry[] };

// Cash a module reports, such as a cash box: money the business has next to
// the bank balance. A program without such a module, or a report from before
// the field, has none; neither does a module whose balance could not be read.
export function cashOnHand(report: Pick<FinanceReport, "cashBalance">): CashOnHand {
  const figure = report.cashBalance;
  if (!figure?.available) return { amount: 0, latest: "", entries: [] };
  const entries = figure.entries ?? [];
  return {
    amount: Math.max(Number(figure.amount) || 0, 0),
    latest: entries.reduce((date, e) => (e.date > date ? e.date : date), ""),
    entries,
  };
}
