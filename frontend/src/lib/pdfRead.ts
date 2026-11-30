/** Reads the text of a PDF as lines, so Go can suggest values from it. */

export interface TextItem {
  str: string;
  x: number;
  y: number;
}

/** Puts text pieces on one line when they stand at the same height. */
export function textLines(items: TextItem[]): string[] {
  const lines: { y: number; parts: TextItem[] }[] = [];
  for (const item of items) {
    if (!item.str.trim()) continue;
    const line = lines.find((l) => Math.abs(l.y - item.y) < 3);
    if (line) line.parts.push(item);
    else lines.push({ y: item.y, parts: [item] });
  }
  return lines
    .sort((a, b) => b.y - a.y)
    .map((l) =>
      l.parts
        .sort((a, b) => a.x - b.x)
        .map((p) => p.str.trim())
        .join(" "),
    );
}

const MAX_PAGES = 5;

/** The lines of the first pages and the last one; empty for a scan. */
export async function readPDFLines(encoded: string): Promise<string[]> {
  const [{ loadPDF }, { readPageText }] = await Promise.all([
    import("./pdfViewer"),
    import("./pdfText"),
  ]);
  const task = loadPDF(encoded);
  try {
    const pdf = await task.promise;
    const pages = new Set<number>();
    for (let n = 1; n <= Math.min(pdf.numPages, MAX_PAGES - 1); n++) pages.add(n);
    pages.add(pdf.numPages);
    const lines: string[] = [];
    for (const n of pages) {
      const { items } = await readPageText(await pdf.getPage(n));
      lines.push(
        ...textLines(
          items.flatMap((i) =>
            "str" in i ? [{ str: i.str, x: i.transform[4], y: i.transform[5] }] : [],
          ),
        ),
      );
    }
    return lines;
  } finally {
    await task.destroy();
  }
}
