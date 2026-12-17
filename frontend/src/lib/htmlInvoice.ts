/** Browser adaptation of the shared PDF stylesheet. Paper dimensions remain
 * fixed; fitInvoice scales the finished pages to the available space. */
export const paperCSS = `
html { background: transparent; width:210mm; }
body { margin:0; background:transparent; transform-origin:0 0; }
* { box-sizing:border-box; }
/* htmlbag hyphenates by default; long names need that here too. */
.letterhead,.recipient { hyphens:auto; overflow-wrap:anywhere; }
/* Rules and areas belong to their cells, so they move with their row. */
table { table-layout:fixed; border-collapse:separate; border-spacing:0; }
td,th { overflow-wrap:anywhere; }
h2 { line-height:1.45; }
/* htmlbag sets images without a text baseline below them. */
img { display:block; }
.html-page { position:relative; width:210mm; height:297mm; padding:12mm 20mm 32mm; margin-bottom:24px; background:white; }
.html-content { height:253mm; display:flow-root; }
.pagefooter { position:absolute; top:264.1mm; left:20mm; right:20mm; }
.html-page-number { position:absolute; right:20mm; bottom:7mm; font-size:7pt; line-height:normal; color:var(--paper-muted); }
.html-content > :first-child { margin-top:0; }
.html-page:last-child { margin-bottom:0; }
[data-edit] { cursor:pointer; }
[data-edit]:hover { outline:1px solid var(--brand-sage); outline-offset:var(--edit-offset, 2px); }
/* The number inside the head and meta regions has its own target. */
[data-edit]:has([data-edit]:hover) { outline:none; }
[data-edit]:focus-visible { outline:2px solid var(--brand-sage); outline-offset:var(--edit-offset, 2px); }
@media print { .html-page { margin:0; break-after:page; } }
`;

/** Use the PDF typesetter's page assignment, including every split table row.
 * Browser measurements are only used to fit spacing inside those fixed pages. */
export function paginateInvoice(doc: Document) {
  const body = doc.body;
  const count = Number(body.dataset.pageCount);
  if (!Number.isInteger(count) || count < 1)
    throw new Error("Der Seitenplan fehlt. Lade die Vorschau bitte neu.");
  const footer = body.querySelector(".pagefooter");
  footer?.remove();
  const blocks = Array.from(body.children);
  body.replaceChildren();
  const contents: HTMLElement[] = [];
  for (let i = 0; i < count; i++) {
    const page = doc.createElement("section");
    page.className = "html-page";
    const content = doc.createElement("div");
    content.className = "html-content";
    page.append(content);
    contents.push(content);
    if (footer) page.append(footer.cloneNode(true));
    const number = doc.createElement("span");
    number.className = "html-page-number";
    number.textContent = "Seite " + (i + 1);
    page.append(number);
    body.append(page);
  }
  let previous = 1;
  const target = (atom: HTMLElement) => {
    const page = Number(atom.dataset.flowPage);
    if (!Number.isInteger(page) || page < previous || page > count)
      throw new Error(
        "Die Seitenzuordnung ist unvollständig. Sieh dir das PDF über „PDF öffnen“ an.",
      );
    previous = page;
    return page - 1;
  };
  for (const block of blocks) {
    const table = block as HTMLTableElement;
    if (table.tagName !== "TABLE") {
      contents[target(block as HTMLElement)].append(block);
      continue;
    }
    let current: HTMLTableElement | undefined,
      currentPage = -1;
    const rows = Array.from(table.tBodies).flatMap((b) => Array.from(b.rows));
    for (const row of rows) {
      const page = target(row);
      if (page !== currentPage) {
        current = table.cloneNode(true) as HTMLTableElement;
        Array.from(current.tBodies).forEach((b) => b.remove());
        current.createTBody();
        contents[page].append(current);
        currentPage = page;
      }
      current!.tBodies[0].append(row);
    }
  }
  for (const content of contents) {
    // Different engines have slightly different paragraph/row metrics. Tighten
    // vertical whitespace and leading, never fonts or amounts, only when needed.
    for (
      let attempt = 0;
      content.scrollHeight > content.clientHeight + 1 && attempt < 8;
      attempt++
    ) {
      const ratio = Math.min(0.96, (content.clientHeight - 2) / content.scrollHeight);
      const metrics = Array.from(content.querySelectorAll<HTMLElement>("*"))
        .map((el) => ({ el, style: doc.defaultView!.getComputedStyle(el) }))
        .map(({ el, style }) => ({
          el,
          font: parseFloat(style.fontSize),
          values: ["marginTop", "marginBottom", "paddingTop", "paddingBottom", "lineHeight"].map(
            (key) => [key, parseFloat(style[key as keyof CSSStyleDeclaration] as string)] as const,
          ),
        }));
      for (const { el, font, values } of metrics)
        for (const [key, value] of values) {
          if (!Number.isFinite(value) || value <= 0) continue;
          const next =
            key === "lineHeight"
              ? Math.min(value, Math.max(font * 1.05, value * ratio))
              : value * ratio;
          (el.style as unknown as Record<string, string>)[key] = next + "px";
        }
      content.dataset.spacingAdjusted = "true";
    }
    if (content.scrollHeight > content.clientHeight + 1)
      throw new Error(
        "Dieser Abschnitt passt nicht in den PDF-Seitenplan. Sieh dir das PDF über „PDF öffnen“ an.",
      );
  }
  alignToPDF(body);
  return count;
}

const pixelsPerPoint = 96 / 72;
/** Per typeface of the documents (core/pdfinvoice/fonts.go): its ascent as
 * the browser lays a line out, the height of its em box there, and where the
 * typesetter sets the first baseline below the top of a paragraph, in ems;
 * measured against the PDF, baseline for baseline. */
const typefaces: Record<string, { ascent: number; emBox: number; firstBaseline: number }> = {
  sans: { ascent: 1.125, emBox: 1.432, firstBaseline: 0.786 },
  crimsonpro: { ascent: 0.8765, emBox: 1.1455, firstBaseline: 0.786 },
};
/** The metrics of the typeface an element is set in. */
function typeface(element: Element) {
  const family = element.ownerDocument.defaultView!.getComputedStyle(element).fontFamily;
  return typefaces[family.split(",")[0].trim().replace(/["']/g, "")] ?? typefaces.sans;
}

const targetTop = (element: HTMLElement) => {
  const page = element.closest(".html-page");
  return element.dataset.top && page
    ? Number(element.dataset.top) * pixelsPerPoint + page.getBoundingClientRect().top
    : null;
};

/** How far the box of a paragraph stands from its place in the PDF, in pixels;
 * its cell, with rules and areas, stands as far. */
function boxOffset(element: HTMLElement): number | null {
  const target = targetTop(element);
  return target === null ? null : target - element.getBoundingClientRect().top;
}

/** The same for what it shows: its first baseline or, when it holds nothing
 * else, the top of its image. */
function contentOffset(element: HTMLElement): number | null {
  const target = targetTop(element);
  if (target === null) return null;
  const image = element.querySelector("img");
  if (image) return target - image.getBoundingClientRect().top;
  const doc = element.ownerDocument;
  const text = doc.createTreeWalker(element, NodeFilter.SHOW_TEXT).nextNode();
  if (!text) return null;
  const range = doc.createRange();
  range.selectNodeContents(text);
  const line = range.getClientRects()[0];
  if (!line) return null;
  const size = (node: Element) => parseFloat(doc.defaultView!.getComputedStyle(node).fontSize);
  return (
    target +
    typeface(element).firstBaseline * size(element) -
    (line.top + typeface(text.parentElement!).ascent * size(text.parentElement!))
  );
}

function move(element: HTMLElement, offset: number | null) {
  if (offset !== null && Math.abs(offset) > 0.05)
    element.style.transform = `translateY(${offset.toFixed(2)}px)`;
}

/** What you see is what you get: every block and every paragraph in it moves
 * to where the typesetter put it. Without its measurements, as in the demo,
 * the browser's own layout stays. */
function alignToPDF(body: HTMLElement) {
  const marker = (atom: Element) => atom.querySelector<HTMLElement>("[data-top]");
  // Rows first take the height they have in the PDF, so their rules fit.
  for (const section of Array.from(body.querySelectorAll("tbody"))) {
    const rows = Array.from(section.rows);
    rows.forEach((row, index) => {
      const next = rows[index + 1];
      if (!next || !marker(row)?.dataset.top || !marker(next)?.dataset.top) return;
      const height = Number(marker(next)!.dataset.top) - Number(marker(row)!.dataset.top);
      if (height > 0) row.style.height = `${height * pixelsPerPoint}px`;
    });
  }
  const atoms = Array.from(body.querySelectorAll<HTMLElement>("[data-flow-id]"));
  const shifts = atoms.map((atom) => {
    const first = marker(atom);
    return first ? boxOffset(first) : null;
  });
  // A table moves with its first row, its head included, and its rows by what
  // is left: so its own box, which shows the frame of a part while editing,
  // stays around its rows.
  const tables = new Map<Element, number>();
  atoms.forEach((atom, index) => {
    const shift = shifts[index];
    const table = atom.tagName === "TR" ? atom.closest("table") : null;
    if (!table) return move(atom, shift);
    if (!tables.has(table)) {
      tables.set(table, shift ?? 0);
      move(table, shift);
    }
    if (shift !== null) move(atom, shift - tables.get(table)!);
  });
  // A repeated head has one measurement for all its pages, so only its text
  // moves within its line.
  for (const paragraph of Array.from(body.querySelectorAll<HTMLElement>("thead p[data-top]"))) {
    const style = body.ownerDocument.defaultView!.getComputedStyle(paragraph);
    const size = parseFloat(style.fontSize);
    const { ascent, emBox, firstBaseline } = typeface(paragraph);
    const leading = (parseFloat(style.lineHeight) - emBox * size) / 2;
    move(paragraph, (firstBaseline - ascent) * size - leading);
  }
  const paragraphs = Array.from(body.querySelectorAll<HTMLElement>("[data-flow-id] [data-top]"));
  const offsets = paragraphs.map(contentOffset);
  paragraphs.forEach((paragraph, index) => move(paragraph, offsets[index]));
  // The footer stands where the standard typeface has its baselines; another
  // one moves its lines onto them.
  for (const footer of Array.from(body.querySelectorAll<HTMLElement>(".pagefooter"))) {
    const text = footer.querySelector<HTMLElement>("p, td");
    if (!text) continue;
    const style = body.ownerDocument.defaultView!.getComputedStyle(text);
    const size = parseFloat(style.fontSize);
    const baseline = ({ ascent, emBox }: { ascent: number; emBox: number }) =>
      (parseFloat(style.lineHeight) - emBox * size) / 2 + ascent * size;
    move(footer, baseline(typefaces.sans) - baseline(typeface(text)));
  }
}

/** Scales the finished pages to the width of their frame and returns the height
 * they then take. Unlike CSS zoom, a transform leaves the layout alone: WebKit
 * sets no zoomed text below 9px, so small print would grow and wrap. */
export function fitInvoice(doc: Document, width: number): number {
  const scale = Math.min(1, width / ((210 * 96) / 25.4));
  doc.body.style.transform = scale < 1 ? `scale(${scale})` : "";
  return Math.ceil(doc.body.getBoundingClientRect().height);
}

export function prepareInvoice(doc: Document, html: string, fonts: string) {
  const source = new DOMParser().parseFromString(html, "text/html");
  doc.body.style.transform = "";
  // The isolated invoice document uses the same fixed paper palette.
  const palette = getComputedStyle(document.documentElement);
  for (const token of ["--brand-sage", "--paper-muted"]) {
    doc.documentElement.style.setProperty(token, palette.getPropertyValue(token));
  }
  let style = doc.getElementById("invoice-style");
  if (!style) {
    style = doc.createElement("style");
    style.id = "invoice-style";
    doc.head.append(style);
  }
  style.textContent = fonts + source.querySelector("style")!.textContent + paperCSS;
  doc.body.className = source.body.className;
  doc.body.dataset.pageCount = source.body.dataset.pageCount;
  doc.body.replaceChildren(
    ...Array.from(source.body.childNodes).map((n) => doc.importNode(n, true)),
  );
  // htmlbag uses proportional data-width attributes, browsers use CSS widths.
  doc.querySelectorAll("colgroup").forEach((group) => {
    const cols = Array.from(group.children) as HTMLElement[];
    const total = cols.reduce((sum, col) => sum + parseFloat(col.dataset.width || "0"), 0);
    cols.forEach(
      (col) => (col.style.width = `${(parseFloat(col.dataset.width || "0") / total) * 100}%`),
    );
  });
}

/** Paragraphs set to their place in the PDF can stand out of the box of their
 * part by a few pixels; its frame keeps clear of them. */
function clearFrame(part: HTMLElement) {
  const box = part.getBoundingClientRect();
  const scale = part.offsetWidth ? box.width / part.offsetWidth : 1;
  let over = 0;
  for (const child of Array.from(part.querySelectorAll("*"))) {
    const r = child.getBoundingClientRect();
    if (r.height) over = Math.max(over, box.top - r.top, r.bottom - box.bottom);
  }
  if (over > 0.5 && scale > 0)
    part.style.setProperty("--edit-offset", `${Math.ceil(over / scale) + 2}px`);
}

export function enableInvoiceEditing(
  doc: Document,
  editable: boolean,
  edit: (part: string) => void,
  numberEditable = false,
) {
  if (!editable) return;
  // Nested targets come after their region; a click only reaches the innermost.
  const regions: [string, string, string][] = [
    [".letterhead", "company", "Absender bearbeiten"],
    [".pagefooter", "company", "Unternehmensprofil bearbeiten"],
    [".recipient", "customer", "Empfänger bearbeiten"],
    [".invoice-meta", "dates", "Rechnungsdaten bearbeiten"],
    [".positions", "lines", "Positionen bearbeiten"],
    [".document-bottom", "payment", "Zahlungsangaben bearbeiten"],
    [".payment-qr", "qr", "QR-Code bearbeiten"],
  ];
  if (numberEditable)
    regions.push([".invoice-meta h2, [data-number]", "number", "Rechnungsnummer ändern"]);
  for (const [selector, part, label] of regions) {
    doc.querySelectorAll<HTMLElement>(selector).forEach((el) => {
      el.dataset.edit = part;
      clearFrame(el);
      el.tabIndex = 0;
      el.setAttribute("role", "button");
      el.setAttribute("aria-label", label);
      el.onclick = (event) => {
        event.stopPropagation();
        if (!doc.getSelection()?.toString()) edit(part);
      };
      el.onkeydown = (event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          event.stopPropagation();
          edit(part);
        }
      };
    });
  }
}
