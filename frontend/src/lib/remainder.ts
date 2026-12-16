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
  if (group.category === "AE") return "Reverse Charge, Kunde zahlt";
  return "Steuerfrei";
}

/**
 * The advances a new invoice for the same customer should not ask for again.
 * Written-off ones are left out: the user gave them up, so a new invoice is no
 * remainder of them.
 */
export function unsettledAdvances(advances: RemainderAdvance[]): RemainderAdvance[] {
  return advances.filter((a) => !(Number(a.writtenOff ?? "0") > 0));
}

/**
 * The hint on a new invoice for a customer with advances no invoice has taken
 * over yet. Empty when there are none.
 */
export function openAdvancesHint(customer: string, advances: RemainderAdvance[]): string {
  const open = unsettledAdvances(advances);
  if (open.length === 0) return "";
  const list = open
    .map((a) => {
      const skonto = Number(a.skonto ?? "0");
      if (Number(a.received) <= 0) return `${a.number} (noch nicht bezahlt)`;
      return skonto > 0
        ? `${a.number} (${amountLabel(Number(a.received))} bezahlt, ${amountLabel(skonto)} Skonto)`
        : `${a.number} (${amountLabel(Number(a.received))} bezahlt)`;
    })
    .join(", ");
  const who = customer.trim() ? `Für ${customer.trim()}` : "Für diesen Kunden";
  const these = open.length === 1 ? "eine Anzahlungsrechnung" : "Anzahlungsrechnungen";
  return `${who} gibt es ${these}, die noch keine Rechnung abgerechnet hat: ${list}. Ist der Auftrag fertig, schreibe hier keine neue Rechnung über den ganzen Preis. Öffne die Anzahlungsrechnung und wähle „Rest abrechnen“: Die App zieht die Anzahlungen ab und schreibt den nötigen Hinweis auf die Rechnung. Gehört diese Rechnung zu etwas anderem, kannst du einfach weitermachen.`;
}

/**
 * The label of the field for the whole price of one tax group. The user enters
 * the price of the whole order; the app deducts the advances itself. With one
 * group the tax rate goes without saying.
 */
export function totalLabel(
  group: Pick<RemainderGroup, "category" | "rate">,
  many: boolean,
): string {
  if (!many) return taxed(group) ? "Gesamtpreis des Auftrags, netto" : "Gesamtpreis des Auftrags";
  if (taxed(group)) return `Gesamtpreis mit ${groupLabel(group)}, netto`;
  if (group.category === "AE") return "Gesamtpreis mit Reverse Charge, netto";
  return `Gesamtpreis ${groupLabel(group) === "Steuerfrei" ? "steuerfrei" : `mit ${groupLabel(group)}`}, netto`;
}

/** Only a group with Umsatzsteuer on the invoice has a net and a gross price. */
function taxed(group: Pick<RemainderGroup, "category">): boolean {
  return group.category === "S";
}

/** The line above the fields: what to enter and what the app does with it. */
export function totalHint(groups: Pick<RemainderGroup, "category">[]): string {
  const price = groups.some(taxed)
    ? "den Preis des ganzen Auftrags ohne Umsatzsteuer"
    : "den Preis des ganzen Auftrags";
  return `Trage ${price} ein, so wie er ohne Anzahlungen wäre. Die Anzahlungen zieht die App selbst ab.`;
}

/** What is left of a group after its advances. */
export function restLine(group: RemainderGroup, rest: number): string {
  if (rest < 0) return "Die Anzahlungen sind höher als die Leistung.";
  const net = taxed(group) ? " ohne Umsatzsteuer," : "";
  const skonto = group.skonto > 0 ? ` und ${amountLabel(group.skonto)} Skonto` : "";
  return `Rest: ${amountLabel(rest)}${net} nach ${amountLabel(group.received)} bezahlter Anzahlung${skonto}.`;
}
