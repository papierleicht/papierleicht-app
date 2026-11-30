/** An entry that is its own proof (Eigenbeleg). Go checks and stores it. */

export const proofReasons = [
  "Automat, Parkuhr oder Trinkgeld",
  "Beleg verloren",
  "Keinen Beleg bekommen",
] as const;

export interface ProofCase {
  /** "in" for incomes, "out" for expenses. */
  side: "in" | "out";
  kind?: string;
  category?: string;
  gross: number;
  taxRate: string;
  linked: boolean;
  smallBusiness: boolean;
}

const invoiceRates = ["19", "7", "mixed"];

/** Input tax needs an invoice (§ 15 UStG); reverse charge does not. */
export function needsInvoice(x: Pick<ProofCase, "side" | "taxRate" | "smallBusiness">): boolean {
  return x.side === "out" && !x.smallBusiness && invoiceRates.includes(x.taxRate);
}

/** What the user should know before an entry becomes its own proof. */
export function selfProofHints(x: ProofCase): string[] {
  const out: string[] = [];
  if (x.side === "in") {
    if (x.kind === "legacy" || x.kind === "asset" || (x.kind === "other" && x.taxRate !== "none"))
      out.push(
        "Hast du eine Leistung verkauft, brauchst du meist trotzdem eine Rechnung. Unternehmen musst du sie in der Regel innerhalb von sechs Monaten schreiben.",
      );
    return out;
  }
  if (x.linked && (x.category === "bank" || x.category === "zinsen"))
    out.push("Für Kontogebühren und Zinsen reicht der Kontoauszug als Beleg.");
  if (x.category === "bewirtung")
    out.push(
      "Für Bewirtung im Restaurant reicht ein Eigenbeleg nicht. Dafür brauchst du die Rechnung und die Angaben zu Anlass und Gästen.",
    );
  if (x.category === "geschenke") out.push("Schreib dazu, wer das Geschenk bekommen hat.");
  if (x.gross > 250)
    out.push(
      "Schreib bei höheren Beträgen auch die Anschrift des Empfängers dazu. Das Finanzamt kann sonst nachfragen.",
    );
  return out;
}

/** How the proof of an entry reads in lists and summaries. */
export function selfProofLabel(reason: string): string {
  return reason ? `Eigenbeleg: ${reason}` : "Eigenbeleg: diese Buchung gilt als Beleg";
}
