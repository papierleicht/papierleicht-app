import { RecordHint } from "../../bindings/papierleicht.de/e-rechnung-studio/internal/app/usageservice";
import type { HintKind } from "./hintKeys";

export { ruleKey, type HintKind } from "./hintKeys";

// What raises questions, for "Bei der Verbesserung helfen": which explanations
// people open and which hints of the invoice check they see. Only the term or
// the rule is counted, never what the invoice says; without the setting the
// app counts nothing (see UsageService.RecordHint).

/** Counts one opened explanation or one shown hint; a failure only loses the count. */
export function recordHint(kind: HintKind, id: string): void {
  if (id) RecordHint(kind, id).catch(() => {});
}
