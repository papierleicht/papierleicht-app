import type { RemainderAdvance } from "../../bindings/papierleicht.de/core/service/models";
import { amountLabel, plainDecimal } from "./format.ts";

/** A tax group the whole supply has to be stated for, with what the advances took in. */
export type RemainderGroup = {
  key: string;
  category: string;
  rate: string;
  /** Net amount the chosen advances have received in this group. */
  received: number;
  /** Net amount the customer deducted as Skonto; it counts as settled. */
  skonto: number;
};

const cents = (value: number) => Math.round(value * 100) / 100;

/** The tax groups of the chosen advances, each with the net they received and the Skonto. */
export function remainderGroups(
  advances: RemainderAdvance[],
  chosen: ReadonlySet<string>,
): RemainderGroup[] {
  const groups = new Map<string, RemainderGroup>();
  for (const advance of advances) {
    if (!chosen.has(advance.id)) continue;
    const gross = Number(advance.gross);
    const share = gross > 0 ? Math.min(1, Number(advance.received) / gross) : 0;
    const skonto = gross > 0 ? Math.min(1 - share, Number(advance.skonto ?? 0) / gross) : 0;
    for (const g of advance.groups ?? []) {
      const key = `${g.category}|${Number(g.rate)}`;
      const group = groups.get(key) ?? {
        key,
        category: g.category,
        rate: String(Number(g.rate)),
        received: 0,
        skonto: 0,
      };
      group.received = cents(group.received + Number(g.basis) * share);
      group.skonto = cents(group.skonto + Number(g.basis) * skonto);
      groups.set(key, group);
    }
  }
  return [...groups.values()].sort((a, b) => Number(b.rate) - Number(a.rate));
}

/** A typed net amount, or null if it is not a number of zero or more. */
export function netAmount(text: string): number | null {
  const value = Number(plainDecimal(text));
  return text.trim() !== "" && Number.isFinite(value) && value >= 0 ? cents(value) : null;
}

/** What is left of the whole supply once the advances took in their part. */
export function remainderOf(total: number, received: number): number {
  return cents(total - received);
}

/**
 * What the user should know about chosen advances that are not paid in full: the
 * open part is in the rest, and the customer pays it with the remainder invoice,
 * not on its own. Empty when everything chosen is settled.
 */
export function remainderOpenNotice(
  advances: RemainderAdvance[],
  chosen: ReadonlySet<string>,
): string {
  const open = advances.filter((a) => chosen.has(a.id) && Number(a.open) > 0);
  if (open.length === 0) return "";
  const sum = cents(open.reduce((total, a) => total + Number(a.open), 0));
  const numbers = open.map((a) => a.number).join(", ");
  const verb = open.length === 1 ? "ist" : "sind";
  return `${numbers} ${verb} noch nicht ganz bezahlt (${amountLabel(sum)} offen). Dieser Betrag steckt im Rest: Dein Kunde zahlt ihn mit der Restrechnung, nicht mehr gesondert. Das steht auch auf der Rechnung.`;
}

/** The label of a group as the user reads it. */
export function groupLabel(group: Pick<RemainderGroup, "category" | "rate">): string {
  if (group.category === "S") return `${group.rate.replace(".", ",")} % Umsatzsteuer`;
  if (group.category === "AE") return "Steuerschuld beim Empfänger (§ 13b UStG)";
  return "Steuerfrei";
}
