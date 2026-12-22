// Names for what "Bei der Verbesserung helfen" counts about questions, see
// usageHints.ts.
export type HintKind = "begriff" | "pruefregel" | "pruefregel_empfang";

/** The rule of a hint as the statistics name it: "BR-DE-15" → "br-de-15". */
export function ruleKey(ruleId: string): string {
  return ruleId
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60)
    .replace(/-+$/, "");
}
