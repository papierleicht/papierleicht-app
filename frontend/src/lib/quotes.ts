import type {
  Company,
  Customer,
  InvoiceDraft,
  Quote,
  QuoteAdvance,
  QuoteSummary,
} from "../../bindings/papierleicht.de/core/model/models";
import { clone, defaultProfile, dueAfter, fillElectronicAddress, newLine } from "./invoiceDraft.ts";
import { companyTaxTreatment, initializePositionTaxes, invoiceTaxDefaults } from "./tax.ts";
import { invoiceFormats } from "./formats.ts";
import { withoutModuleLinks } from "./links.ts";
import { amountLabel } from "./format.ts";

/** Quotes stay valid for 30 days unless the user chooses another date. */
export const DEFAULT_QUOTE_DAYS = 30;

const statusLabels: Record<string, string> = {
  draft: "Entwurf",
  sent: "Offen",
  accepted: "Angenommen",
  partial: "Teilweise abgerechnet",
  rejected: "Abgelehnt",
  expired: "Abgelaufen",
  converted: "In Rechnung umgewandelt",
};

export function quoteStatusLabel(status: string): string {
  return statusLabels[status] ?? status;
}

/** Badge classes reuse the invoice colours: open is a warning, done is a success. */
export function quoteBadgeClass(status: string): string {
  if (status === "sent" || status === "expired") return "issued";
  if (status === "accepted" || status === "partial" || status === "converted") return "paid";
  return status;
}

/**
 * "expired" is derived from the validity; the customer may still accept. A quote
 * with an advance ("partial") gets the invoice over its rest instead.
 */
export function canConvertQuote(status: string): boolean {
  return ["sent", "expired", "accepted"].includes(status);
}

/** A new quote starts from the invoice defaults; due dates belong to invoices only. */
export function newQuote(
  base: InvoiceDraft,
  company: Company,
  today = new Date().toLocaleDateString("sv-SE"),
): Quote {
  const document = clone(base);
  document.id = "";
  document.number = "";
  document.status = "draft";
  document.kind = "invoice";
  document.issueDate = today;
  document.deliveryDate = "";
  document.dueDate = "";
  document.paymentReference = "";
  document.paymentTerms = "";
  document.notes = "";
  document.taxTreatment = companyTaxTreatment(company);
  document.taxSource = "company";
  document.taxExemptionReason = company.exemptionReason;
  document.lines = [newLine()];
  if (document.taxTreatment === "mixed")
    initializePositionTaxes(document, company.smallBusiness ? "small-business" : "standard");
  return {
    id: "",
    number: "",
    status: "draft",
    validUntil: dueAfter(today, DEFAULT_QUOTE_DAYS),
    document,
    createdAt: "",
    updatedAt: "",
  };
}

/**
 * A new quote with the customer and positions of an earlier one, dated today.
 * The links of modules stay with the earlier quote.
 */
export function quoteFromTemplate(
  source: Quote,
  today = new Date().toLocaleDateString("sv-SE"),
): Quote {
  const document = withoutModuleLinks(clone(source.document));
  document.id = "";
  document.number = "";
  document.status = "draft";
  document.issueDate = today;
  document.deliveryDate = "";
  delete document.issuerSnapshot;
  document.lines = (document.lines ?? []).map((line) => ({ ...line, id: crypto.randomUUID() }));
  return {
    id: "",
    number: "",
    status: "draft",
    validUntil: dueAfter(today, DEFAULT_QUOTE_DAYS),
    document,
    createdAt: "",
    updatedAt: "",
  };
}

/** Same customer defaults as a new invoice, so the later invoice needs no rework. */
export function applyQuoteCustomer(quote: Quote, customer: Customer, company: Company) {
  const document = quote.document;
  const defaults = customer.invoiceSettings;
  document.customer = clone(customer);
  document.customerId = customer.id;
  document.buyerReference = customer.buyerReference;
  document.profile = defaults?.profile || defaultProfile(customer);
  if (!defaults?.profile && document.profile !== "facturx-en16931")
    fillElectronicAddress(document.customer);
  document.syntax = invoiceFormats.find((f) => f.id === document.profile)?.syntax || "cii";
  Object.assign(document, invoiceTaxDefaults(company, defaults));
  if (document.taxTreatment === "mixed")
    initializePositionTaxes(document, company.smallBusiness ? "small-business" : "standard");
  document.businessProcess = defaults?.businessProcess || "";
  document.paymentMeansCode = defaults?.paymentMeansCode || "";
}

export function filterQuotes(quotes: QuoteSummary[], query: string): QuoteSummary[] {
  const q = query.trim().toLocaleLowerCase("de");
  if (!q) return quotes;
  return quotes.filter((item) =>
    `${item.number} ${item.customerName} ${item.issueDate} ${quoteStatusLabel(item.status)}`
      .toLocaleLowerCase("de")
      .includes(q),
  );
}

/** Accepted quotes that still wait for their invoice, or for the one over the rest. */
export function quotesToBill(quotes: QuoteSummary[]): QuoteSummary[] {
  return quotes.filter((q) => q.status === "accepted" || q.status === "partial");
}

/** The count above the quotes to bill, like "8 Rechnungen" above the invoices. */
export function quotesToBillLabel(count: number): string {
  return `${count} ${count === 1 ? "Angebot" : "Angebote"} angenommen, noch nicht abgerechnet`;
}

/** The payment state of an advance invoice as its quote shows it. */
export function advanceStateLabel(status: string): string {
  if (status === "draft") return "Entwurf";
  return status === "paid" ? "bezahlt" : "offen";
}

/** "Anzahlung RE-2026-0008" or, while it is a draft, "Anzahlung (Entwurf)". */
export function advanceTitle(advance: Pick<QuoteAdvance, "number">): string {
  return advance.number ? `Anzahlung ${advance.number}` : "Anzahlung (Entwurf)";
}

/**
 * What a partly billed quote says in the list: its advances with their state and
 * what is left to bill. Empty for a quote without advances.
 */
export function quoteBillingLine(
  quote: Pick<QuoteSummary, "status" | "advances" | "remaining">,
): string {
  const advances = quote.advances ?? [];
  if (quote.status !== "partial" || advances.length === 0) return "";
  const states = advances.map((a) =>
    a.number ? `${a.number} ${advanceStateLabel(a.status)}` : "Entwurf",
  );
  const head = `${advances.length === 1 ? "Anzahlung" : "Anzahlungen"} ${states.join(", ")}`;
  return `${head} · noch abzurechnen ${amountLabel(quote.remaining ?? "0")}`;
}
