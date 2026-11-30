/**
 * UI helpers for the change log and the tools for a tax audit. Go keeps the log
 * and decides what is allowed; this file only words it.
 */
import { writable } from "svelte/store";

/** The read-only view for an auditor, shown as a banner over every page. */
export const auditView = writable({ open: false, from: "", to: "" });

const actionLabels: Record<string, string> = {
  created: "Erfasst",
  changed: "Geändert",
  cancelled: "Storniert",
  deleted: "Gelöscht",
  issued: "Ausgestellt",
  sent: "Als verschickt markiert",
  unsent: "Markierung zurückgenommen",
  recorded: "Zahlung erfasst",
  revoked: "Zahlung aufgehoben",
  filed: "Als übermittelt vermerkt",
  unfiled: "Vermerk zurückgenommen",
  locked: "Festgeschrieben",
  restored: "Wiederhergestellt",
  baseline: "Übernommen",
  version: "Programmversion",
  exported: "Exportiert",
};

export function auditActionLabel(action: string): string {
  return actionLabels[action] ?? action;
}

/** The last three calendar years up to yesterday: a usual audit period. */
export function defaultAuditPeriod(today: Date): { from: string; to: string } {
  const year = today.getFullYear();
  return { from: `${year - 3}-01-01`, to: `${year - 1}-12-31` };
}

/** Rows that contain the search text in any column. */
export function filterRows(rows: string[][], query: string): string[][] {
  const needle = query.trim().toLocaleLowerCase("de");
  if (!needle) return rows;
  return rows.filter((row) => row.join(" ").toLocaleLowerCase("de").includes(needle));
}

function numericValue(value: string): number {
  return Number(value.replace(",", "."));
}

function germanDate(value: string): string | null {
  const m = /^(\d{2})\.(\d{2})\.(\d{4})$/.exec(value);
  return m ? `${m[3]}-${m[2]}-${m[1]}` : null;
}

/** Sorts by a column: numbers by value, dates by day, text by the alphabet. */
export function sortRows(
  rows: string[][],
  column: number,
  numeric: boolean,
  ascending: boolean,
): string[][] {
  const sign = ascending ? 1 : -1;
  return [...rows].sort((a, b) => {
    const left = a[column] ?? "";
    const right = b[column] ?? "";
    if (numeric) return sign * (numericValue(left) - numericValue(right));
    const [dateLeft, dateRight] = [germanDate(left), germanDate(right)];
    if (dateLeft !== null && dateRight !== null) return sign * dateLeft.localeCompare(dateRight);
    return sign * left.localeCompare(right, "de");
  });
}

/** Mirrors AuditProblem; only what the wording needs. */
interface ProblemLike {
  kind: string;
  label: string;
  message: string;
}

export interface ProblemGroup {
  kind: string;
  title: string;
  /** What it means, and what it does not. */
  meaning: string;
  steps: string[];
  items: string[];
}

const problemTexts: Record<string, Omit<ProblemGroup, "kind" | "items">> = {
  log: {
    title: "Das Änderungsprotokoll passt nicht zusammen",
    meaning:
      "Ein Eintrag fehlt oder hat einen anderen Inhalt als beim Schreiben. Die App ändert Einträge nie. Möglich sind ein Schaden am Datenträger oder ein Eingriff in die Datei von außen.",
    steps: [
      "Exportiere eine Sicherung, bevor du weiterarbeitest.",
      "Schreib uns, was zuletzt passiert ist, etwa ein Absturz, ein Umzug oder eine volle Festplatte.",
    ],
  },
  receipt: {
    title: "Das Protokoll passt nicht zu einer Bestätigung unseres Servers",
    meaning:
      "Zum genannten Zeitpunkt war ein anderer Stand bestätigt. Das kommt vor, wenn die Datei mit deinen Daten ausgetauscht, beschädigt oder außerhalb der App geändert wurde.",
    steps: [
      "Exportiere eine Sicherung, bevor du weiterarbeitest.",
      "Schreib uns, ob du Daten zurückgespielt, kopiert oder auf einen anderen Rechner übertragen hast.",
    ],
  },
  data: {
    title: "Daten weichen vom Protokoll ab",
    meaning:
      "Der heutige Inhalt ist nicht der, den die App zuletzt festgehalten hat. Das kommt durch einen Schaden am Datenträger, einen Eingriff von außen oder einen Fehler der App vor.",
    steps: [
      "Exportiere eine Sicherung, bevor du weiterarbeitest.",
      "Vergleiche die genannten Einträge mit den Belegen, vor allem Betrag und Datum.",
      "Schreib uns, damit wir die Ursache finden.",
    ],
  },
  file: {
    title: "Dateien fehlen oder sind verändert",
    meaning:
      "Die gespeicherte Datei ist nicht mehr die, die du hinzugefügt hast. Das betrifft die Datei, nicht die Buchung.",
    steps: [
      "Suche das Original heraus und bewahre es auf, zum Beispiel aus einer E-Mail oder einer älteren Sicherung.",
      "Exportiere eine Sicherung und schreib uns. Wir sagen dir, wie du die Datei wieder ergänzt.",
    ],
  },
  signature: {
    title: "Nachweise lassen sich nicht bestätigen",
    meaning:
      "Dein Protokoll stimmt mit diesen Nachweisen überein. Nur ihre Signatur lässt sich mit dieser Version nicht prüfen, meist weil die App zu alt ist. Möglich ist auch ein beschädigter Nachweis. Daraus allein folgt nicht, dass deine Daten verändert wurden.",
    steps: [
      "Installiere die neueste Version und prüfe noch einmal.",
      "Bleibt die Meldung, schreib uns. Du kannst normal weiterarbeiten.",
    ],
  },
};

// What may concern the data comes first.
const problemOrder = ["log", "receipt", "data", "file", "signature"];

/** Groups what the check found and says what it means and what helps. */
export function problemGroups(problems: ProblemLike[]): ProblemGroup[] {
  const kindOf = (p: ProblemLike) => (problemOrder.includes(p.kind) ? p.kind : "data");
  return problemOrder.flatMap((kind) => {
    const found = problems.filter((p) => kindOf(p) === kind);
    if (!found.length) return [];
    return [{ kind, ...problemTexts[kind], items: found.map((p) => `${p.label}: ${p.message}`) }];
  });
}

/** Only receipts are in doubt, so nothing speaks for changed data. */
export function onlySignatures(problems: ProblemLike[]): boolean {
  return problems.length > 0 && problems.every((p) => p.kind === "signature");
}

/** The mail to the support: kinds and numbers, never names or amounts. */
export function problemMail(
  problems: ProblemLike[],
  facts: { version: string; system: string; entries: number },
): { subject: string; body: string } {
  const lines = problemGroups(problems).map((g) => `- ${g.title}: ${g.items.length}`);
  return {
    subject: "Prüfung meldet Abweichungen",
    body: [
      "",
      "",
      "Was zuletzt passiert ist (Absturz, Umzug, Wiederherstellung):",
      "",
      "",
      "---",
      "Ergebnis der Prüfung:",
      ...lines,
      `Protokolleinträge: ${facts.entries}`,
      `App-Version: ${facts.version || "unbekannt"}`,
      `System: ${facts.system}`,
    ].join("\n"),
  };
}
