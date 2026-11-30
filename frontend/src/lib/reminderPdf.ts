import { Dialogs } from "@wailsio/runtime";
import * as API from "../../bindings/papierleicht.de/core/service/invoiceservice";
import { waitForFileDialog } from "./fileDialog";

export function chooseReminderPath(title: string, filename: string, signal: AbortSignal) {
  return waitForFileDialog(
    () =>
      Dialogs.SaveFile({
        Title: title,
        Filename: filename,
        CanCreateDirectories: true,
        Filters: [{ DisplayName: "PDF", Pattern: "*.pdf" }],
      }),
    signal,
  );
}

/** Saves a reminder as PDF and records it; "" when no place was chosen. */
export async function saveReminderPDF(
  invoiceID: string,
  level: number,
  name: string,
  signal: AbortSignal,
): Promise<string> {
  const path = await chooseReminderPath(
    "Erinnerung als PDF speichern",
    `${name}.pdf`.replace(/[^\p{L}\p{N}.-]+/gu, "-"),
    signal,
  );
  if (!path) return "";
  const recorded = await API.ExportReminderPDF(invoiceID, level, path);
  return `${recorded.title} gespeichert und in der Mahnhistorie eingetragen: ${path}`;
}
