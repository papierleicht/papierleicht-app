/**
 * Totals, input checks and the document HTML for the browser demo.
 *
 * The markup follows `core/pdfinvoice/invoice.html` and uses the same
 * stylesheet, so the preview looks like the desktop app's. The page plan is an
 * estimate; the desktop app takes it from the PDF typesetter.
 */
import invoiceCSS from "../../../core/pdfinvoice/invoice.css?raw";
import catalog from "../../../core/catalog/invoice.json" with { type: "json" };
import type {
  Company,
  InvoiceDraft,
  InvoiceLine,
  Totals,
  ValidationIssue,
  ValidationResult,
} from "../../bindings/papierleicht.de/core/model/models";
import { accents, printedLogo } from "../lib/design";
import { cents, displayIBAN, fixed, germanDate, money, parseAmount, plainNumber } from "./money";

type Tax = { category: string; rate: string; reason: string };

export function lineTax(d: InvoiceDraft, line: InvoiceLine): Tax {
  let kind = d.taxTreatment;
  let reason = (d.taxExemptionReason ?? "").trim();
  if (kind === "mixed") {
    kind = line.taxTreatment || "standard";
    reason = (line.exemptionReason ?? "").trim();
  }
  const treatment = catalog.taxTreatments.find((t) => t.id === kind) ?? catalog.taxTreatments[0];
  const tax: Tax = { category: "S", rate: line.taxRate, reason };
  if (kind === "standard") {
    if (line.taxCategory) tax.category = line.taxCategory;
    if (parseAmount(line.taxRate) === 0 && tax.category === "S") tax.category = "Z";
  } else {
    tax.category = treatment.category;
    tax.rate = "0";
  }
  if (tax.category === "S" || tax.category === "Z") tax.reason = "";
  else if (!tax.reason) tax.reason = treatment.reason;
  return tax;
}

type TaxGroup = { category: string; rate: number; basis: number; tax: number; reason: string };

export type Calculation = {
  totals: Totals;
  lineTotals: string[];
  lineCents: number[];
  groups: TaxGroup[];
  lineSum: number;
  allowances: number;
  charges: number;
};

export function calculate(d: InvoiceDraft): Calculation {
  const groups = new Map<string, TaxGroup>();
  const group = (category: string, rate: number, reason: string) => {
    const key = `${category}/${rate}`;
    let g = groups.get(key);
    if (!g) groups.set(key, (g = { category, rate, basis: 0, tax: 0, reason }));
    return g;
  };
  const lineCents = (d.lines ?? []).map((line) => {
    const total = Math.round(parseAmount(line.quantity) * parseAmount(line.unitPrice) * 100) || 0;
    const tax = lineTax(d, line);
    group(tax.category, parseAmount(tax.rate) || 0, tax.reason).basis += total;
    return total;
  });
  let allowances = 0,
    charges = 0;
  for (const a of d.adjustments ?? []) {
    const amount = cents(a.amount) || 0;
    const category =
      d.taxTreatment === "standard" || d.taxTreatment === "mixed"
        ? a.taxCategory || "S"
        : lineTax(d, d.lines?.[0] ?? ({} as InvoiceLine)).category;
    const rate = category === "S" ? parseAmount(a.taxRate) || 0 : 0;
    group(category, rate, "").basis += a.charge ? amount : -amount;
    if (a.charge) charges += amount;
    else allowances += amount;
  }
  let net = 0,
    tax = 0;
  for (const g of groups.values()) {
    g.tax = Math.round((g.basis * g.rate) / 100);
    net += g.basis;
    tax += g.tax;
  }
  const lineSum = lineCents.reduce((sum, value) => sum + value, 0);
  const gross = net + tax;
  return {
    totals: { net: fixed(net), tax: fixed(tax), gross: fixed(gross), due: fixed(gross) },
    lineTotals: lineCents.map(fixed),
    lineCents,
    groups: [...groups.values()],
    lineSum,
    allowances,
    charges,
  };
}

function issue(field: string, message: string): ValidationIssue {
  return { stage: "input", ruleId: "INPUT", severity: "error", field, message };
}

/** The desktop app's input checks (subset of `validation.InputIssues`). */
export function validate(d: InvoiceDraft, c: Company): ValidationResult {
  const issues: ValidationIssue[] = [];
  const required = (field: string, value: string | undefined, label: string) => {
    if (!(value ?? "").trim()) issues.push(issue(field, `${label} fehlt noch.`));
  };
  required("company.name", c.name, "Dein Unternehmensname");
  required("company.address.street", c.address.street, "Die Straße deines Unternehmens");
  required("company.address.postcode", c.address.postcode, "Die Postleitzahl deines Unternehmens");
  required("company.address.city", c.address.city, "Der Ort deines Unternehmens");
  if (!c.vatId.trim() && !c.taxNumber.trim())
    issues.push(issue("company.taxNumber", "Trag deine Steuernummer oder USt-IdNr. ein."));
  required("customer.name", d.customer.name, "Der Name des Rechnungsempfängers");
  required("customer.address.city", d.customer.address.city, "Der Ort des Rechnungsempfängers");
  required(
    "customer.address.country",
    d.customer.address.country,
    "Das Land des Rechnungsempfängers (z. B. DE)",
  );
  if (d.profile.startsWith("xrechnung-")) {
    required("buyerReference", d.buyerReference, "Die Käuferreferenz / Leitweg-ID für XRechnung");
    required("company.contactName", c.contactName, "Der Ansprechpartner für XRechnung");
    required("company.phone", c.phone, "Die Telefonnummer für Rückfragen");
    required("company.email", c.email, "Die Kontakt-E-Mail deines Unternehmens");
    required("company.endpoint", c.endpoint, "Die elektronische Adresse deines Unternehmens");
    required("customer.endpoint", d.customer.endpoint, "Die elektronische Adresse des Empfängers");
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(d.issueDate))
    issues.push(issue("issueDate", "Wähle ein gültiges Rechnungsdatum."));
  if (d.periodStart && d.periodEnd && d.periodEnd < d.periodStart)
    issues.push(
      issue("periodEnd", "Das Ende des Leistungszeitraums darf nicht vor dem Beginn liegen."),
    );
  if (!d.dueDate && !d.paymentTerms.trim())
    issues.push(
      issue(
        "paymentTerms",
        "Die Zahlungsangaben fehlen. Trag ein Fälligkeitsdatum oder Zahlungsbedingungen ein, z. B. „Zahlbar innerhalb von 14 Tagen“.",
      ),
    );
  if (d.kind === "corrected-invoice" && !d.precedingInvoiceNumber?.trim())
    issues.push(issue("precedingInvoiceNumber", "Die Nummer der korrigierten Rechnung fehlt."));
  const lines = d.lines ?? [];
  if (!lines.length)
    issues.push(
      issue(
        "lines",
        "Die Rechnung hat noch keine Position. Füge eine Leistung oder einen Artikel hinzu.",
      ),
    );
  lines.forEach((line, i) => {
    const label = `Position ${i + 1}: `;
    required(`lines.${i}.name`, line.name, label + "Die Bezeichnung");
    const quantity = parseAmount(line.quantity);
    if (!Number.isFinite(quantity))
      issues.push(
        issue(`lines.${i}.quantity`, label + "Die Menge muss eine Zahl sein, z. B. 19,50."),
      );
    else if (d.kind !== "corrected-invoice" && quantity <= 0)
      issues.push(issue(`lines.${i}.quantity`, label + "Die Menge muss größer als 0 sein."));
    const price = parseAmount(line.unitPrice);
    if (!Number.isFinite(price))
      issues.push(
        issue(`lines.${i}.unitPrice`, label + "Der Einzelpreis muss eine Zahl sein, z. B. 19,50."),
      );
    else if (price < 0)
      issues.push(
        issue(`lines.${i}.unitPrice`, label + "Der Einzelpreis darf nicht negativ sein."),
      );
  });
  if (issues.length) return { state: "invalid", issues };
  return { state: "valid", issues: [] };
}

const esc = (value: string | undefined | null) =>
  String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
/** Like the PDF: at least two decimals, more if the price has them. */
function price(value: string) {
  const amount = parseAmount(value);
  if (!Number.isFinite(amount)) return value;
  const decimals = Math.max(2, (value.trim().split(/[.,]/)[1] ?? "").length);
  return amount.toFixed(decimals).replace(".", ",");
}

const units: Record<string, string> = {
  C62: "Stück",
  HUR: "Stunden",
  DAY: "Tage",
  KGM: "kg",
  MTR: "Meter",
  LS: "Pauschale",
};

function title(d: InvoiceDraft, quote: boolean) {
  if (quote) return "Angebot";
  if (d.kind === "credit-note") return "Gutschrift";
  if (d.kind === "corrected-invoice") return "Rechnungskorrektur";
  if (d.advancePayment) return "Anzahlungsrechnung";
  if (d.finalBilling?.mode === "remainder") return "Restrechnung";
  return "Rechnung";
}

function paymentLabel(code: string) {
  return code === "10"
    ? "Barzahlung"
    : code === "97"
      ? "Zahlung nach Vereinbarung"
      : code === "48"
        ? "Kartenzahlung"
        : "";
}

export type DocumentOptions = { quoteValidUntil?: string };

/** Mirrors `splitSellerName` in core/pdfinvoice/heading.go. */
function sellerHeading(name: string): { html: string; lines: number } {
  const max = 32;
  name = name.trim();
  const length = (text: string) => Array.from(text).length;
  const heading = (text: string, compact = false) =>
    `<p class="sender-name${compact ? " compact" : ""}" id="edit-company">${esc(text)}</p>`;
  if (length(name) <= max) return { html: heading(name), lines: 1 };
  for (const dash of [" – ", " — ", " - "]) {
    const at = name.indexOf(dash);
    if (at < 0) continue;
    const head = name.slice(0, at).trim();
    const rest = name.slice(at + dash.length).trim();
    if (head && rest && length(head) <= max)
      return {
        html: `${heading(head)}<p class="sender-subtitle">${esc(rest)}</p>`,
        lines: 1 + Math.ceil(length(rest) / 55),
      };
  }
  return length(name) > 2 * max
    ? { html: heading(name, true), lines: Math.ceil(length(name) / 50) }
    : { html: heading(name), lines: 2 };
}

type MetaField = { label: string; value: string; number?: boolean };

/** Mirrors core/pdfinvoice/opening.html: head, address field, title and dates. */
function openingBlocks(
  c: Company,
  recipient: string,
  title: string,
  number: string,
  quote: boolean,
  meta: MetaField[],
  references: string[],
) {
  const { layout, hideSender, logoPosition } = c.design;
  const a = c.address;
  const country = a.country !== "DE" ? ` · ${esc(a.country)}` : "";
  const lines = [a.street, a.additional, `${a.postcode} ${a.city}`].filter(Boolean).map(esc);
  const seller = sellerHeading(c.name);
  const sender = `${seller.html}<p class="sender">${lines.join("<br/>")}${country}</p>`;
  const blocks: { html: string; height: number }[] = [];
  let logo = "",
    indent = "";
  if (c.logo) {
    const size = printedLogo(c.design, pngSize(c.logo));
    const column = !hideSender && logoPosition !== "center" ? 170 * 0.46 : 170;
    const left =
      logoPosition === "left"
        ? 0
        : logoPosition === "center"
          ? (column - size.width) / 2
          : column - size.width;
    indent = `margin-left:${left}mm`;
    logo = `<img src="data:image/png;base64,${esc(c.logo)}" alt="" style="width:${size.width}mm;height:${size.height}mm"/>`;
  }
  const height = 33 + Math.max(0, seller.lines - 2) * 8;
  if (!hideSender && logo && logoPosition !== "center") {
    const cells = [
      `<td${logoPosition === "left" ? ' class="at-right"' : ""}>${sender}</td>`,
      `<td><div class="logo"><p style="${indent}">${logo}</p></div></td>`,
    ];
    const cols = [54, 46];
    if (logoPosition === "left") {
      cells.reverse();
      cols.reverse();
    }
    blocks.push({
      height,
      html: `<table class="letterhead"><colgroup>${cols.map((w) => `<col data-width="${w}*"/>`).join("")}</colgroup><tbody><tr data-flow>${cells.join("")}</tr></tbody></table>`,
    });
  } else if (logo)
    blocks.push({
      height,
      html: `<div class="letterhead" data-flow><p class="logo" style="${indent}">${logo}</p>${hideSender ? "" : `<p class="sender-line" id="edit-company">${[esc(c.name), ...lines].join(" · ")}${country}</p>`}</div>`,
    });
  else if (!hideSender)
    blocks.push({
      height,
      html: `<table class="letterhead"><colgroup><col data-width="100*"/></colgroup><tbody><tr data-flow><td>${sender}</td></tr></tbody></table>`,
    });
  else blocks.push({ height: 15, html: `<div class="head-space" data-flow><p>&nbsp;</p></div>` });

  const label = (field: MetaField) =>
    `<p class="meta-label">${field.label}</p><p class="meta-value">${field.value}</p>`;
  const heading = `<h2 id="edit-dates">${title}${layout === "modern" ? "" : " " + number}</h2>`;
  const notes = references.map((text) => `<p class="small">${text}</p>`).join("");
  if (layout === "modern") {
    const fields = [
      { label: quote ? "Angebotsnummer" : "Rechnungsnummer", value: number, number: true },
      ...meta,
    ];
    const column = (first: number) =>
      fields
        .filter((_, index) => index % 2 === first)
        .map(
          (field) =>
            `<div class="field"${field.number ? ' data-number=""' : ""}>${label(field)}</div>`,
        )
        .join("");
    blocks.push({
      height: 54,
      html: `<table class="address-row"><colgroup><col data-width="90*"/><col data-width="8*"/><col data-width="36*"/><col data-width="36*"/></colgroup><tbody><tr data-flow><td class="recipient">${recipient}</td><td></td><td class="invoice-meta panel panel-left">${column(0)}</td><td class="invoice-meta panel">${column(1)}</td></tr></tbody></table>`,
    });
    blocks.push({
      height: 18,
      html: `<div class="invoice-meta title" data-flow>${heading}${notes}</div>`,
    });
    return blocks;
  }
  blocks.push({ height: 46, html: `<div class="recipient" data-flow>${recipient}</div>` });
  if (layout === "plain") {
    blocks.push({
      height: 12,
      html: `<div class="invoice-meta title" data-flow>${heading}${notes}</div>`,
    });
    for (let i = 0; i < meta.length; i += 4)
      blocks.push({
        height: 14,
        html: `<table class="invoice-meta strip"><colgroup>${'<col data-width="25*"/>'.repeat(4)}</colgroup><tbody><tr data-flow>${[0, 1, 2, 3].map((n) => `<td>${meta[i + n] ? label(meta[i + n]) : ""}</td>`).join("")}</tr></tbody></table>`,
      });
    return blocks;
  }
  blocks.push({
    height: 10 + Math.max(2, meta.length) * 5,
    html: `<table class="invoice-meta"><colgroup><col data-width="58*"/><col data-width="42*"/></colgroup><tbody><tr data-flow><td>${heading}${notes}</td><td class="at-right">${meta.map((field) => `<p class="meta-line"><span class="meta-label">${field.label}</span> ${field.value}</p>`).join("")}</td></tr></tbody></table>`,
  });
  return blocks;
}

/** Mirrors `colored` in core/pdfinvoice/colors.go. */
function colored(css: string, c: Company) {
  const plain = c.design.layout === "plain";
  if (!plain && !c.design.accent) return css;
  const accent = plain
    ? "#262b2e"
    : (accents.find((item) => item.id === c.design.accent)?.color ?? accents[0].color);
  const light = [1, 3, 5]
    .map((at) => Math.round(parseInt(accent.slice(at, at + 2), 16) * 0.09 + 255 * 0.91))
    .map((tone) => tone.toString(16).padStart(2, "0"))
    .join("");
  const colors: Record<string, string> = {
    "#293f3a": "#262b2e",
    "#397e6b": accent,
    "#586b63": "#596267",
    "#d2dbd1": "#d6dadd",
    "#edf3f2": "#" + light,
  };
  return css.replace(/#[0-9a-f]{6}/g, (color) => colors[color] ?? color);
}

/** Mirrors `styled` in core/pdfinvoice/fonts.go. */
function styled(css: string, c: Company) {
  css = colored(css, c);
  return c.design.font === "opensans"
    ? css.replaceAll("font-family: sans;", "font-family: opensans, sans;")
    : css;
}

/** Estimated height in mm of each flow atom; pages hold 253 mm of content. */
function plan(atoms: number[]): number[] {
  const pages: number[] = [];
  let page = 1,
    used = 0;
  for (const height of atoms) {
    if (used > 0 && used + height > 240) {
      page++;
      used = 0;
    }
    used += height;
    pages.push(page);
  }
  return pages;
}

const textLines = (text: string, perLine: number) =>
  text.split("\n").reduce((sum, part) => sum + Math.max(1, Math.ceil(part.length / perLine)), 0);

/** Width and height as a PNG states them. */
function pngSize(encoded: string) {
  const bytes = atob(encoded.slice(0, 32));
  const at = (offset: number) =>
    [0, 1, 2, 3].reduce((value, i) => value * 256 + bytes.charCodeAt(offset + i), 0);
  return { width: at(16), height: at(20) };
}

export function documentHTML(d: InvoiceDraft, c: Company, options: DocumentOptions = {}): string {
  const quote = options.quoteValidUntil !== undefined;
  const calc = calculate(d);
  const name = title(d, quote);
  const number = esc(d.number || (quote ? "Angebotsentwurf" : "Entwurf"));
  const a = c.address,
    b = d.customer.address;
  const accounts = [
    { iban: c.iban, bic: c.bic, name: c.bankName },
    ...(c.additionalAccounts ?? []),
  ].filter((x) => x.iban);
  const blocks: { html: string; height: number }[] = [];

  const contact = d.customer.contactName ? esc(d.customer.contactName) + "<br/>" : "";
  const recipient = `<div class="return"><p class="return-address" id="edit-customer">${esc(c.name)} · ${esc(a.street)} · ${esc(a.postcode)} ${esc(a.city)}</p></div><p class="recipient-name">${esc(d.customer.name)}</p><p class="recipient-address">${contact}${esc(b.street)}${b.additional ? "<br/>" + esc(b.additional) : ""}<br/>${esc(b.postcode)} ${esc(b.city)}<br/>${esc(b.country)}</p>${d.customer.vatId ? `<p class="small">USt-IdNr.: ${esc(d.customer.vatId)}</p>` : ""}${d.customer.email ? `<p class="small">${esc(d.customer.email)}</p>` : ""}`;
  const meta: MetaField[] = [];
  const metaField = (label: string, value: string) => meta.push({ label, value });
  metaField(quote ? "Angebotsdatum" : "Rechnungsdatum", germanDate(d.issueDate));
  if (quote && options.quoteValidUntil)
    metaField("Gültig bis", germanDate(options.quoteValidUntil));
  if (d.deliveryDate && !d.periodStart)
    metaField(
      d.advancePayment ? "Voraussichtliche Leistung" : "Leistungsdatum",
      germanDate(d.deliveryDate),
    );
  if (d.periodStart) metaField("Leistung von", germanDate(d.periodStart));
  if (d.periodEnd) metaField("Leistung bis", germanDate(d.periodEnd));
  if (!quote && d.dueDate) metaField("Fällig am", germanDate(d.dueDate));
  const references: string[] = [];
  if (d.precedingInvoiceNumber)
    references.push(
      `Bezug: Rechnung ${esc(d.precedingInvoiceNumber)}${d.precedingInvoiceDate ? " vom " + germanDate(d.precedingInvoiceDate) : ""}`,
    );
  for (const advance of d.finalBilling?.advances ?? [])
    if (advance.number)
      references.push(
        `Bezug: Anzahlungsrechnung ${esc(advance.number)}${advance.issueDate ? " vom " + germanDate(advance.issueDate) : ""}`,
      );
  if (d.buyerReference) references.push(`Kundenreferenz: ${esc(d.buyerReference)}`);
  blocks.push(...openingBlocks(c, recipient, name, number, quote, meta, references));

  const rows = (d.lines ?? []).map((line, i) => {
    const tax = lineTax(d, line);
    const details = line.description ? `<p class="description">${esc(line.description)}</p>` : "";
    const attributes = (line.attributes ?? [])
      .filter((a) => a.name.trim() && a.value.trim())
      .map((a) => `${a.name.trim()}: ${a.value.trim()}`);
    const attributeText = attributes.length
      ? `<p class="attributes">${esc(attributes.join("\n"))}</p>`
      : "";
    return {
      height:
        11 +
        (line.description ? textLines(line.description, 55) * 4 : 0) +
        (attributes.length ? textLines(attributes.join("\n"), 55) * 4 : 0),
      html: `<tr data-flow><td><p>${i + 1}</p></td><td>${line.name ? `<p><b>${esc(line.name)}</b></p>` : ""}${details}${attributeText}</td><td class="num"><p>${esc(plainNumber(line.quantity))} <span class="small">${esc(units[line.unit] ?? line.unit)}</span></p></td><td class="num"><p>${esc(price(line.unitPrice))}</p></td><td class="num"><p>${plainNumber(tax.rate)} %</p></td><td class="num"><p>${money(calc.lineCents[i])}</p></td></tr>`,
    };
  });
  blocks.push({
    height: 9 + rows.reduce((s, r) => s + r.height, 0),
    html: `<table class="positions"><colgroup><col data-width="6*"/><col data-width="40*"/><col data-width="17*"/><col data-width="14*"/><col data-width="9*"/><col data-width="14*"/></colgroup><thead><tr><th><p>Pos.</p></th><th><p id="edit-lines">Beschreibung</p></th><th class="num"><p>Menge</p></th><th class="num"><p>Preis netto</p></th><th class="num"><p>USt.</p></th><th class="num"><p>Netto</p></th></tr></thead><tbody>${rows.map((r) => r.html).join("")}</tbody></table>`,
  });

  const adjustments = d.adjustments ?? [];
  if (adjustments.length)
    blocks.push({
      height: 10 + adjustments.length * 8,
      html: `<table class="adjustments"><colgroup><col data-width="57*"/><col data-width="24*"/><col data-width="19*"/></colgroup><thead><tr><th>Nachlässe und Zuschläge</th><th class="num">USt.</th><th class="num">Netto</th></tr></thead><tbody>${adjustments
        .map(
          (x) =>
            `<tr data-flow><td><p style="margin:0">${x.charge ? "Zuschlag" : "Rabatt"}: ${esc(x.reason)}</p></td><td class="num">${plainNumber(x.taxRate || "0")} %</td><td class="num">${x.charge ? "" : "−"}${money(cents(x.amount) || 0)} ${esc(d.currency)}</td></tr>`,
        )
        .join("")}</tbody></table>`,
    });

  const notes: { caption: string; text: string }[] = [];
  for (const g of calc.groups)
    if (g.reason) notes.push({ caption: "Steuerlicher Hinweis", text: g.reason });
  if (!quote) {
    const terms =
      d.paymentTerms.trim() ||
      (d.dueDate ? `Zahlbar ohne Abzug bis ${germanDate(d.dueDate)}.` : "");
    if (terms) notes.push({ caption: "Zahlungsbedingungen", text: terms });
    const means = paymentLabel(d.paymentMeansCode || c.paymentMeansCode || "58");
    if (means) notes.push({ caption: "Zahlungsart", text: means });
    if (d.paymentReference) notes.push({ caption: "Zahlungsreferenz", text: d.paymentReference });
  }
  if (d.notes.trim()) notes.push({ caption: "Hinweis", text: d.notes.trim() });

  const totals: { label: string; amount: number; grand?: boolean }[] = [];
  if (adjustments.length) {
    totals.push({ label: "Positionssumme", amount: calc.lineSum });
    if (calc.allowances) totals.push({ label: "Nachlässe", amount: -calc.allowances });
    if (calc.charges) totals.push({ label: "Zuschläge", amount: calc.charges });
  }
  totals.push({ label: "Netto", amount: cents(calc.totals.net) });
  for (const g of calc.groups)
    totals.push({ label: `Umsatzsteuer ${plainNumber(g.rate)} %`, amount: g.tax });
  totals.push({ label: "Gesamt", amount: cents(calc.totals.gross), grand: true });
  blocks.push({
    height: 8 + totals.length * 7,
    html: `<table class="document-bottom totals"><colgroup><col data-width="50*"/><col data-width="30*"/><col data-width="20*"/></colgroup><tbody>${totals
      .map(
        (t, i) =>
          `<tr data-flow${t.grand ? ' class="grand"' : ""}><td class="gap"></td><td class="sum"><p${i === 0 ? ' id="edit-payment"' : ""}>${t.label}</p></td><td class="num sum"><p>${money(t.amount)} ${esc(d.currency)}</p></td></tr>`,
      )
      .join("")}</tbody></table>`,
  });
  if (notes.length)
    blocks.push({
      height: 7 + notes.reduce((s, n) => s + 3 + textLines(n.text, 70) * 4.6, 0),
      html: `<table class="document-bottom notes"><colgroup><col data-width="26*"/><col data-width="74*"/></colgroup><tbody>${notes
        .map(
          (n, i) =>
            `<tr data-flow><td><p class="caption">${n.caption}</p></td><td><p class="paragraph" id="edit-payment-1-${i}">${esc(n.text)}</p></td></tr>`,
        )
        .join("")}</tbody></table>`,
    });

  const footer = `<footer class="pagefooter"><table><colgroup><col data-width="33*"/><col data-width="34*"/><col data-width="33*"/></colgroup><tbody><tr><td>${esc(c.name)}<br/>${esc(a.street)}<br/>${esc(a.postcode)} ${esc(a.city)}${c.design.hideSender && a.country !== "DE" ? " · " + esc(a.country) : ""}</td><td>${accounts
    .slice(0, 2)
    .map(
      (x) =>
        `${x.name ? esc(x.name) + "<br/>" : ""}IBAN: ${esc(displayIBAN(x.iban))}${x.bic ? "<br/>BIC: " + esc(x.bic) : ""}<br/>`,
    )
    .join(
      "",
    )}</td><td>${c.contactName ? esc(c.contactName) + "<br/>" : ""}${c.email ? esc(c.email) + "<br/>" : ""}${c.phone ? esc(c.phone) + "<br/>" : ""}${c.vatId ? "USt-IdNr.: " + esc(c.vatId) : ""}${c.taxNumber ? "<br/>Steuernummer: " + esc(c.taxNumber) : ""}</td></tr></tbody></table></footer>`;

  // Rows are the atoms of the shared page plan; estimate their pages.
  let html = blocks.map((b) => b.html).join("\n");
  const heights: number[] = [];
  for (const b of blocks) {
    const count = (b.html.match(/data-flow/g) ?? []).length;
    if (b.html.startsWith('<table class="positions"'))
      heights.push(...rows.map((r, i) => r.height + (i === 0 ? 9 : 0)));
    else for (let i = 0; i < count; i++) heights.push(b.height / count);
  }
  const pages = plan(heights);
  let index = 0;
  html = html.replace(/data-flow(?=[ >])/g, () => `data-flow-page="${pages[index++]}"`);
  const pageCount = Math.max(1, ...pages);
  return `<html lang="de"><head><meta charset="utf-8"><style>${styled(invoiceCSS, c)}</style></head><body class="design-${c.design.layout ?? ""}" data-page-count="${pageCount}">${footer}${html}</body></html>`;
}

/** Same families as the desktop renderer: the standard one resolved to one
 * installed locally, Open Sans from the renderer's own files, loaded when a
 * preview first needs them. */
export async function previewFonts() {
  const [regular, bold] = await Promise.all([
    import("../../../core/pdfinvoice/fonts/OpenSans-Regular.ttf?inline"),
    import("../../../core/pdfinvoice/fonts/OpenSans-Bold.ttf?inline"),
  ]);
  return [
    [
      "sans",
      400,
      "local('Helvetica Neue'), local('Helvetica'), local('Arial'), local('Liberation Sans')",
    ],
    [
      "sans",
      700,
      "local('Helvetica Neue Bold'), local('Helvetica Bold'), local('Arial Bold'), local('Arial-BoldMT'), local('Liberation Sans Bold')",
    ],
    ["opensans", 400, `url(${regular.default})`],
    ["opensans", 700, `url(${bold.default})`],
  ]
    .map(
      ([family, weight, sources]) =>
        `@font-face{font-family:'${family}';font-weight:${weight};src:${sources}}`,
    )
    .join("\n");
}
