import * as API from "../../bindings/papierleicht.de/core/service/invoiceservice";
import type { TextSuggestion } from "../../bindings/papierleicht.de/core/service/models";
import { readPDFLines } from "./pdfRead";
import { isPlainPDF } from "./received";

/** Suggestions from a PDF's text, or null when it holds none (e.g. a scan). */
export async function suggestFromPDF(encoded: string): Promise<TextSuggestion | null> {
  if (!encoded) return null;
  try {
    const lines = await readPDFLines(encoded);
    if (!lines.length) return null;
    const found = await API.SuggestFromText(lines);
    return Object.values(found).some(Boolean) ? found : null;
  } catch {
    return null; // a suggestion only; the form works without it
  }
}

/** Whether a PDF carries the data of an e-invoice. */
export async function isEInvoice(name: string, encoded: string): Promise<boolean> {
  try {
    return !isPlainPDF(name, (await API.PrepareReceivedInvoice(name, encoded)).inspection);
  } catch {
    return false;
  }
}

/** The same for a received document. */
export async function suggestFromReceived(id: string): Promise<TextSuggestion | null> {
  try {
    return await suggestFromPDF(await API.ReceivedPDF(id));
  } catch {
    return null;
  }
}

/** Whether the legacy archive holds documents for this side. */
export async function legacyOffers(side: "outgoing" | "incoming"): Promise<boolean> {
  try {
    return ((await API.LegacyMatches(side, "", "")) ?? []).length > 0;
  } catch {
    return false;
  }
}

/** The same for a document of the legacy archive. */
export async function suggestFromLegacy(id: string): Promise<TextSuggestion | null> {
  try {
    return await suggestFromPDF(await API.LegacyPDF(id));
  } catch {
    return null;
  }
}
