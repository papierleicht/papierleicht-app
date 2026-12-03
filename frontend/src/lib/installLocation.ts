/** Why the updater cannot replace the app where it runs (InstallLocation.problem). */
export function installProblemText(problem: string): string {
  switch (problem) {
    case "translocated":
      return "Die App läuft noch aus dem Download-Ordner. macOS startet sie dann aus einer schreibgeschützten Kopie, und Updates lassen sich nicht installieren.";
    case "diskImage":
      return "Die App läuft direkt aus dem Installationsabbild. Dort lassen sich Updates nicht installieren.";
    case "downloads":
      return "Die App liegt noch im Download-Ordner. Dort geht sie beim Aufräumen leicht verloren, und du findest sie nicht im Startmenü.";
    case "desktop":
      return "Die App liegt direkt auf dem Desktop. In deinen Programmen ist sie besser aufgehoben, und du findest sie im Startmenü.";
    case "temporary":
      return "Die App läuft aus einem temporären Ordner, zum Beispiel direkt aus der ZIP-Datei. Updates gingen dort verloren.";
    default:
      return "Die App darf ihren Ordner nicht ändern. Updates lassen sich dort nicht installieren.";
  }
}

/** A short name for the target folder: the programs folder on every system. */
export function installTargetName(target: string): string {
  const parts = target.split(/[\\/]/).filter(Boolean);
  if (parts.includes("Applications") || parts.includes("Programs")) return "Programme";
  return parts.at(-2) ?? target;
}

const dismissedKey = "papierleicht-move-app-later";

/**
 * Whether the move dialog opens at startup: always when updates would fail,
 * and for an app that merely lies in Downloads or on the desktop until the
 * user said "Später" for that copy.
 */
export function offerMoveAtStart(location: {
  canUpdate: boolean;
  suggestMove?: boolean;
  current?: string;
}): boolean {
  if (!location.canUpdate) return true;
  if (!location.suggestMove) return false;
  try {
    return localStorage.getItem(dismissedKey) !== (location.current ?? "");
  } catch {
    return true;
  }
}

/** Remembers "Später" for this copy of the app. */
export function rememberMoveLater(current: string) {
  try {
    localStorage.setItem(dismissedKey, current);
  } catch {}
}
