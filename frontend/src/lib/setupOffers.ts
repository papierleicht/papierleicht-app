// The offers of the setup wizard. They follow the plan cards on
// papierleicht.de/konto, where the booking happens; `id` is its ?tarif= value.

export type SetupPlusTier = "plus" | "backup";

export const setupPlusTiers: readonly {
  id: SetupPlusTier;
  name: string;
  level: number;
  badge?: string;
  lead: string;
  items: readonly string[];
}[] = [
  {
    id: "plus",
    name: "Plus",
    level: 2,
    lead: "Spart dir Zeit und bestätigt täglich den Stand deines Protokolls.",
    items: [
      "Bank automatisch verbinden: Bankumsätze und Kontostand per Klick, ohne CSV-Export",
      "Unser Server bestätigt täglich den Stand deines Änderungsprotokolls und bewahrt die Nachweise für dich auf. Damit kannst du zum Beispiel bei einer Betriebsprüfung zeigen, dass es seitdem nicht verändert wurde",
      "Unser Server erhält dafür Prüfsummen, keine Rechnungen oder Belege",
      "Tägliche automatische Prüfung deines Protokolls",
      "Software-Support per E-Mail",
      "Bis zu 3 Geräte",
    ],
  },
  {
    id: "backup",
    name: "Plus mit Backup",
    level: 3,
    badge: "Komplett",
    lead: "Macht deinen Schutz komplett: Deine Daten sichern sich von selbst.",
    items: [
      "Alles aus Plus",
      "Automatische Sicherung, die nur du lesen kannst",
      "Alle Belege im Original, bis 25 GB",
      "Fällt dein Gerät aus, holst du deine Daten zurück",
    ],
  },
];

/** What the free month of Plus brings, in short: lines of the Plus card above. */
export const plusHighlights: readonly string[] = [0, 3, 4].map(
  (line) => setupPlusTiers[0].items[line],
);

export const setupSupportOffer = {
  name: "Community Support",
  lead: "Ohne Plus, aber mit Hilfe, wenn du sie brauchst.",
  items: [
    "Software-Support per E-Mail bei Fehlern, Einrichtung und Bedienung",
    "Die App bleibt die kostenlose Community-Version, ohne Anmeldung",
    "Später auf Plus wechseln, die bezahlte Zeit rechnen wir an",
  ],
} as const;

/** The line of the review step for the shop answer; "" without a shop. */
export function setupShopSummary(shop: string, label: (id: string) => string | undefined) {
  return shop ? `${label(shop) ?? shop}, verbinden direkt nach dem Start` : "Kein Online-Shop";
}

/** The line of the review step for the plan answer. trial is the free month's label, if it runs. */
export function setupPlanSummary(booked: "" | SetupPlusTier, trial = "") {
  if (booked)
    return `${setupPlusTiers.find((tier) => tier.id === booked)?.name}: Buchung im Browser geöffnet`;
  return trial || "Community, kostenlos";
}
