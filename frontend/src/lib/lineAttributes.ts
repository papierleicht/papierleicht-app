import type { InvoiceLine, LineAttribute } from "../../bindings/papierleicht.de/core/model/models";

/** Shown before the e-invoice check reports BR-54. */
export const attributeIncomplete =
  "Gib bei jedem Merkmal einen Namen und einen Wert an, zum Beispiel „Seriennummer“ und „SN-1234“.";

/** A value stays on one line, as the invoice prints it. */
function oneLine(text: string): string {
  return text.replace(/\s*[\r\n]+\s*/g, " ").trim();
}

/**
 * The attributes of a line as the invoice keeps them: trimmed, one line each,
 * and without rows left empty. `incomplete` is the index of the first one with
 * a name but no value or the other way round, or -1.
 */
export function cleanAttributes(attributes: LineAttribute[] | null | undefined): {
  attributes: LineAttribute[];
  incomplete: number;
} {
  const out: LineAttribute[] = [];
  let incomplete = -1;
  (attributes ?? []).forEach((a, i) => {
    const name = oneLine(a.name ?? ""),
      value = oneLine(a.value ?? "");
    if (!name && !value) return;
    if ((!name || !value) && incomplete < 0) incomplete = i;
    out.push({ name, value });
  });
  return { attributes: out, incomplete };
}

/** The line with its attributes cleaned; the field is left out when there are none. */
export function withCleanAttributes(line: InvoiceLine): InvoiceLine {
  const { attributes } = cleanAttributes(line.attributes);
  const next = { ...line };
  if (attributes.length) next.attributes = attributes;
  else delete next.attributes;
  return next;
}
