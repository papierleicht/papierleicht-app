/**
 * In-memory backend of the browser demo. It answers the Wails service calls
 * with the sample data from `data.ts`. Changes live only in this tab: a reload
 * starts over, nothing is stored or sent. Features that need the operating
 * system or a server (files, FinTS, SMTP, account, backup) explain that they
 * work in the desktop app.
 */
import type {
  Company,
  Customer,
  InputTaxChoice,
  InvoiceDraft,
  InvoiceSummary,
  InvoiceView,
  Product,
  Quote,
  QuoteAdvance,
  QuoteSummary,
  QuoteView,
  ReceivedInvoice,
  RecurringInvoice,
} from "../../bindings/papierleicht.de/core/model/models";
import type {
  DeletedInvoice,
  Expense,
  Income,
  InstallmentPlan,
  Payment,
  PaymentBalance,
  BookingTreatment,
  Reminder,
  ReminderProposal,
  TreatmentPart,
} from "../../bindings/papierleicht.de/core/store/models";
import type {
  BookingReview,
  FinanceEntry,
  FinanceFigure,
  FinanceReport,
  FinanceYear,
  PaymentBooking,
  QuoteAdvancePlan,
  QuoteAdvanceRequest,
  RemainderAdvance,
  RemainderTotal,
} from "../../bindings/papierleicht.de/core/service/models";
import type { Booking } from "../../bindings/papierleicht.de/e-rechnung-studio/internal/banking/models";
import type {
  BankStatement,
  BankStatementAccount,
} from "../../bindings/papierleicht.de/core/model/models";
import { monthBounds } from "../lib/bankStatements";
import * as seed from "./data";
import { calculate, documentHTML, previewFonts, validate } from "./document";
import { designExample } from "./designExample";
import { awaitsInputTaxDecision, countsForInputTax } from "../lib/received";
import { receivedAttachments } from "./attachments";
import { desktopOnly } from "./hints";
import { treatmentLabels } from "../lib/treatments";

// What a classified booking counts as, like bookingShares in the backend:
// the whole amount, or each part of a split booking with the booking's sign.
function shares(t: BookingTreatment, b: Booking) {
  if (t.kind !== "split") return [{ kind: t.kind, cents: b.data.amount, split: false }];
  const sign = b.data.amount < 0 ? -1 : 1;
  return (t.parts ?? []).map((p) => ({ kind: p.kind, cents: sign * cents(p.amount), split: true }));
}
import { inspectFile } from "./inspect";
import { legacyMatches, migrationHandlers } from "./migration";
import { callModule, editions } from "./editions";
import { droppedFile } from "./filedrop";
import {
  addDays,
  cents,
  day,
  daysBetween,
  fixed,
  germanDate,
  money,
  newID,
  parseAmount,
} from "./money";
import { emit } from "./events";
import { paymentMoney } from "../lib/paymentWorkflow";
import { supplyDateOptional } from "../lib/tax";
import { documentName, groundLabel } from "../lib/correction";
import { applyStress, stressMode } from "./stress";
import appVersion from "../../../version.txt?raw";

const db = structuredClone({
  settings: {
    automaticUpdates: false,
    improvementStatistics: false,
    // The demo never asks; it sends nothing.
    statisticsAsked: true,
    exportDirectory: "",
    appearance: "system",
  },
  company: seed.company,
  customers: seed.customers,
  products: seed.products,
  invoices: seed.invoices,
  quotes: seed.quotes,
  received: seed.received,
  bookings: seed.bookings,
  payments: seed.payments,
  /** Skonto and write-offs: no money, so they stay out of the payments. */
  adjustments: [] as Payment[],
  /** Filed bank statements; the oldest month of the demo bookings has one. */
  statements: null as BankStatement[] | null,
  treatments: seed.treatments,
  incomes: [] as Income[],
  reminders: seed.reminders,
  reminderSettings: seed.reminderSettings,
  financeSettings: seed.financeSettings,
  datevSettings: seed.datevSettings,
  mail: seed.mailSettings,
  mailLog: seed.mailLog,
  auditView: { open: false, from: "", to: "" },
  locks: [] as { id: string; from: string; to: string; at: string }[],
  procedure: [] as { version: number; at: string; appVersion: string }[],
  procedureProfile: {
    responsible: "",
    advisor: "",
    paperReceipts: "",
    cash: false,
    otherSystems: "",
    devices: "",
    backupRoutine: "",
  },
  plans: [] as InstallmentPlan[],
  deleted: [] as { entry: DeletedInvoice; draft: InvoiceDraft }[],
  counters: seed.counters,
  connection: seed.connection,
  account: seed.account,
  shopConnections: [seed.shopConnection],
  shopOrders: seed.shopOrders,
  synced: false,
});
// `?stress` makes every external text long, for layout checks (see stress.ts).
if (stressMode()) applyStress(db);

// `?setup` opens the first-run setup instead of the filled demo company.
if (new URLSearchParams(globalThis.location?.search ?? "").has("setup"))
  Object.assign(db.company, {
    name: "",
    setupCompleted: false,
    address: { street: "", additional: "", postcode: "", city: "", country: "DE" },
    ...{ email: "", phone: "", contactName: "", endpoint: "", endpointScheme: "" },
    ...{ taxNumber: "", vatId: "", iban: "", bic: "", bankName: "", additionalAccounts: [] },
  });

const now = () => new Date().toISOString();
const clone = <T>(value: T): T => structuredClone(value);
const yearOf = (iso: string) => Number((iso || day()).slice(0, 4));
const title = (kind: string) =>
  kind === "credit-note"
    ? "Gutschrift"
    : kind === "corrected-invoice"
      ? "Rechnungskorrektur"
      : "Rechnung";

function find<T extends { id: string }>(list: T[], id: string, label: string): T {
  const item = list.find((entry) => entry.id === id);
  if (!item) throw new Error(`Dieser Eintrag (${label}) ist nicht mehr vorhanden.`);
  return item;
}

// ---- Invoices -------------------------------------------------------------

function nextNumber(issueDate: string) {
  return `RE-${yearOf(issueDate)}-${String(db.counters.invoice + 1).padStart(4, "0")}`;
}

function withNumber(d: InvoiceDraft): InvoiceDraft {
  if (d.status === "draft" && d.automaticNumber !== false) d.number = nextNumber(d.issueDate);
  if (!d.paymentReference) d.paymentReference = d.number;
  return d;
}

function invoiceView(d: InvoiceDraft): InvoiceView {
  const company = d.status === "draft" ? db.company : (d.issuerSnapshot ?? db.company);
  const calc = calculate(d);
  return {
    export: { pdfPath: "", xmlPath: "" },
    draft: d,
    company,
    totals: calc.totals,
    lineTotals: calc.lineTotals,
    validation: d.status === "draft" ? validate(d, company) : { state: "valid", issues: [] },
    previewHtml: "",
  };
}

function storeDraft(d: InvoiceDraft): InvoiceDraft {
  const stored = clone(d);
  stored.updatedAt = now();
  if (!stored.id) {
    stored.id = newID("inv");
    stored.createdAt = stored.updatedAt;
    db.invoices.push(stored);
  } else {
    const index = db.invoices.findIndex((item) => item.id === stored.id);
    if (index < 0) db.invoices.push(stored);
    else if (db.invoices[index].status !== "draft")
      throw new Error("Diese Rechnung ist schon ausgestellt und lässt sich nicht mehr ändern.");
    else db.invoices[index] = stored;
  }
  return stored;
}

function summaries(): InvoiceSummary[] {
  return [...db.invoices]
    .sort((a, b) => (b.issueDate + b.number).localeCompare(a.issueDate + a.number))
    .map((d) => {
      const gross = calculate(d).totals.gross;
      const balance = d.status === "draft" ? null : balanceOf("outgoing", d.id);
      const sent = db.mailLog.find((entry) => entry.documentId === d.id && entry.status === "sent");
      return {
        id: d.id,
        // Like the app: a draft's number is only a preview.
        number: d.status === "draft" ? "" : d.number,
        customerId: d.customerId,
        customerName: d.customer.name,
        issueDate: d.issueDate,
        status: d.status === "draft" ? "draft" : balance?.state === "bezahlt" ? "paid" : "issued",
        gross,
        updatedAt: d.updatedAt,
        kind: d.kind || "invoice",
        name: documentName(d),
        ...(d.correctionPurpose ? { purpose: d.correctionPurpose } : {}),
        ...(d.precedingInvoiceNumber ? { precedingInvoiceNumber: d.precedingInvoiceNumber } : {}),
        ...(d.quoteNumber ? { quoteNumber: d.quoteNumber } : {}),
        ...(sent
          ? { sentAt: sent.sentAt, sentVia: "mail" }
          : d.markedSentAt
            ? { sentAt: d.markedSentAt, sentVia: "manual" }
            : {}),
      };
    });
}

function lists() {
  return { customers: clone(db.customers), products: clone(db.products), invoices: summaries() };
}

function newDraft(): InvoiceDraft {
  const d = seed.blankDraft();
  d.number = nextNumber(d.issueDate);
  return d;
}

function referencedInvoice(d: InvoiceDraft): InvoiceDraft | undefined {
  const number = (d.precedingInvoiceNumber ?? "").trim();
  if (!number) return undefined;
  const name = (value: string) => value.trim().toLocaleLowerCase("de");
  const found = db.invoices.filter(
    (c) =>
      c.id !== d.id &&
      c.status !== "draft" &&
      (c.kind || "invoice") === "invoice" &&
      c.number === number &&
      (c.customerId && d.customerId
        ? c.customerId === d.customerId
        : name(c.customer.name) === name(d.customer.name)) &&
      (!d.precedingInvoiceDate || c.issueDate === d.precedingInvoiceDate) &&
      (c.currency || "EUR") === (d.currency || "EUR") &&
      (!c.finalBilling || c.finalBilling.mode === "remainder"),
  );
  return found.length === 1 ? found[0] : undefined;
}

function issue(input: InvoiceDraft): InvoiceView {
  // "Fehler beheben": the Stornorechnung of the faulty invoice is issued first.
  if (input.replacesInvoiceId && (input.kind || "invoice") === "invoice") {
    const faulty = find(db.invoices, input.replacesInvoiceId, "Rechnung");
    const done = db.invoices.some(
      (d) =>
        d.status !== "draft" &&
        d.kind === "credit-note" &&
        d.correctsInvoiceId === faulty.id &&
        d.correctionPurpose === "replace",
    );
    if (!done) {
      if (invoiceView(withNumber(clone(input))).validation.state !== "valid")
        throw new Error(
          "Die Rechnung lässt sich noch nicht ausstellen. Behebe zuerst die angezeigten Hinweise.",
        );
      const storno = creditFor(faulty, "replace");
      storno.notes = `Storno der Rechnung ${faulty.number} vom ${germanDay(faulty.issueDate)}. Sie wird durch eine neue Rechnung ersetzt.`;
      storno.paymentTerms = "Wird mit der neuen Rechnung verrechnet.";
      issueOne(storno);
    }
  }
  return issueOne(input);
}

function issueOne(input: InvoiceDraft): InvoiceView {
  const view = invoiceView(withNumber(clone(input)));
  if (view.validation.state !== "valid")
    throw new Error(
      "Die Rechnung hat noch markierte Angaben. Korrigiere sie, bevor du die Rechnung ausstellst.",
    );
  const d = view.draft;
  if (d.automaticNumber === false && d.number) {
    const taken = numberTaken(d.number, d.id);
    if (taken) throw new Error(`Die Rechnungsnummer ${d.number} ist schon vergeben.`);
  } else {
    db.counters.invoice++;
    d.number = `RE-${yearOf(d.issueDate)}-${String(db.counters.invoice).padStart(4, "0")}`;
  }
  d.paymentReference = input.paymentReference || d.number;
  // Like the app (referencedInvoice): a credit note naming an issued invoice of
  // the same customer is set off against it, as one from "Stornieren oder korrigieren".
  if (d.kind === "credit-note" && !d.correctsInvoiceId) {
    const original = referencedInvoice(d);
    if (original) d.correctsInvoiceId = original.id;
  }
  delete d.markedSentAt;
  d.status = "issued";
  d.issuedAt = now();
  d.issuerSnapshot = clone(db.company);
  d.lastValidationState = "valid";
  const stored = storeIssued(d);
  if (stored.quoteId && !stored.advancePayment) {
    const quote = db.quotes.find((q) => q.id === stored.quoteId);
    if (quote)
      Object.assign(quote, { status: "converted", invoiceId: stored.id, convertedAt: now() });
  }
  const result = invoiceView(stored);
  result.export = { pdfPath: `Live-Demo/${stored.number}.pdf`, xmlPath: "" };
  return result;
}

// The draft of a credit note over all of an issued invoice, as in the app.
function creditFor(source: InvoiceDraft, purpose: string): InvoiceDraft {
  const d = clone(source);
  Object.assign(d, {
    id: "",
    number: "",
    automaticNumber: true,
    kind: "credit-note",
    status: "draft",
    issueDate: day(),
    correctsInvoiceId: source.id,
    precedingInvoiceNumber: source.number,
    precedingInvoiceDate: source.issueDate,
    paymentReference: "",
    paymentTerms: "Erstattung oder Verrechnung nach Vereinbarung.",
    issuerSnapshot: null,
    issuedAt: "",
    paidAt: "",
    dueDate: "",
    correctionPurpose: purpose,
  });
  delete d.correctionGround;
  delete d.replacesInvoiceId;
  delete d.quoteId;
  delete d.quoteNumber;
  delete d.recurringId;
  // The credit note of a remainder invoice takes over no advances itself.
  // Unchanged it cancels the invoice; the user may mark it as a cut instead.
  if (source.finalBilling?.mode === "remainder") d.remainderEffect = "cancel";
  else delete d.remainderEffect;
  delete d.finalBilling;
  return d;
}

// A new invoice to the customer of an issued one that names it (BT-25).
function followingInvoice(source: InvoiceDraft): InvoiceDraft {
  const d = creditFor(source, "");
  d.kind = "invoice";
  d.correctionPurpose = "";
  delete d.correctsInvoiceId;
  delete d.remainderEffect;
  d.advancePayment = false;
  // Same customer, same terms; the due date moves with today.
  d.paymentTerms = source.paymentTerms;
  if (source.dueDate && source.issueDate) {
    const days = (Date.parse(source.dueDate) - Date.parse(source.issueDate)) / 86400000;
    d.dueDate = days >= 0 ? new Date(Date.now() + days * 86400000).toISOString().slice(0, 10) : "";
  }
  delete d.markedSentAt;
  return d;
}

function germanDay(value: string): string {
  const [y, m, d] = value.split("-");
  return d ? `${d}.${m}.${y}` : value;
}

function storeIssued(d: InvoiceDraft): InvoiceDraft {
  d.updatedAt = now();
  if (!d.id) {
    d.id = newID("inv");
    d.createdAt = d.updatedAt;
  }
  db.invoices = db.invoices.filter((item) => item.id !== d.id);
  db.invoices.push(clone(d));
  return clone(d);
}

// ---- Invoice numbers and deletion -----------------------------------------
// A small version of the desktop rules: unique numbers, deletion only while
// nobody has the invoice, and a log that keeps every deleted invoice.

const numberPattern = /^[A-Za-z0-9\-/_.:+]{1,36}$/;

function numberTaken(number: string, id = "") {
  const key = number.toLowerCase();
  return (
    db.invoices.find(
      (d) => d.id !== id && d.status !== "draft" && d.number.toLowerCase() === key,
    ) ?? db.deleted.find((x) => x.entry.number.toLowerCase() === key)?.entry
  );
}

function nextFree(number: string) {
  const match = /^(.*?)(\d+)(\D*)$/.exec(number);
  if (!match) return "";
  let n = Number(match[2]);
  let candidate = number;
  do candidate = match[1] + String(++n).padStart(match[2].length, "0") + match[3];
  while (numberTaken(candidate));
  return candidate;
}

function checkNumber(d: InvoiceDraft, input: string) {
  const number = input.trim();
  const result = {
    number,
    state: "ok",
    message: "Die Nummer ist frei.",
    hints: [] as string[],
    series: "",
    pattern: "",
    counter: 0,
    next: number ? nextFree(number) : "",
    canContinue: false,
  };
  if (!numberPattern.test(number)) {
    result.state = "invalid";
    result.message = number
      ? "Verwende Buchstaben ohne Umlaute, Ziffern und „-“, „/“, „_“, „.“, „:“ oder „+“ (höchstens 36 Zeichen)."
      : "Gib eine Rechnungsnummer ein.";
  } else if (numberTaken(number, d.id)) {
    result.state = "taken";
    result.message = "Die Nummer ist schon vergeben.";
  }
  return result;
}

function deletionCheck(id: string) {
  const d = find(db.invoices, id, "Rechnung");
  const blockers: string[] = [];
  if (db.mailLog.some((entry) => entry.documentId === id && entry.status === "sent"))
    blockers.push("Du hast sie per E-Mail verschickt.");
  if (d.markedSentAt) blockers.push("Sie ist als verschickt markiert.");
  if (db.payments.some((p) => p.invoiceId === id && p.direction === "outgoing"))
    blockers.push("Für sie sind Zahlungen erfasst.");
  if (db.reminders.some((r) => r.invoiceId === id))
    blockers.push("Es gibt schon Zahlungserinnerungen oder Mahnungen dazu.");
  if (db.invoices.some((x) => x.correctsInvoiceId === id))
    blockers.push("Es gibt eine Korrektur dazu.");
  return { allowed: !blockers.length, number: d.number, kind: d.kind, blockers, files: [] };
}

function draftFromDeleted(id: string) {
  const source = db.deleted.find((x) => x.entry.id === id);
  if (!source) throw new Error("Die gelöschte Rechnung wurde nicht gefunden.");
  const d = clone(source.draft);
  Object.assign(d, {
    id: "",
    number: "",
    automaticNumber: true,
    status: "draft",
    issueDate: day(),
    paymentReference: d.paymentReference === d.number ? "" : d.paymentReference,
    issuerSnapshot: null,
    issuedAt: "",
    paidAt: "",
  });
  delete d.markedSentAt;
  return invoiceView(storeDraft(withNumber(d)));
}

// ---- Payments -------------------------------------------------------------

function partyOf(direction: string, id: string) {
  if (direction === "outgoing") {
    const d = find(db.invoices, id, "Rechnung");
    const gross = calculate(d).totals.gross;
    const negative = d.kind === "credit-note";
    return {
      number: d.number,
      partner: d.customer.name,
      iban: "",
      currency: d.currency,
      dueDate: d.dueDate,
      gross: negative ? fixed(-cents(gross)) : gross,
    };
  }
  const r = find(db.received, id, "Eingangsrechnung");
  return {
    number: r.inspection.invoiceNumber || r.filename,
    partner: r.inspection.sellerName || r.filename,
    iban: r.inspection.iban,
    currency: r.inspection.currency || "EUR",
    dueDate: r.inspection.dueDate,
    gross: r.inspection.totals.gross || "0.00",
  };
}

/** Payment means the invoice names, as the store reads it. */
function meansOf(direction: string, id: string): string {
  if (direction === "outgoing") {
    const d = db.invoices.find((x) => x.id === id);
    if (!d) return "";
    return d.paymentMeansCode || (d.issuerSnapshot ?? db.company).paymentMeansCode || "58";
  }
  return db.received.find((x) => x.id === id)?.inspection.paymentMeansCode ?? "";
}

/** Mirrors store.PaymentCash: the recorded method wins, older entries are derived. */
function methodOf(p: Payment) {
  if (p.method === "cash" || p.method === "noncash" || p.method === "offset")
    return { cash: p.method === "cash", offset: p.method === "offset", derived: false };
  return {
    cash: p.source === "manual" && meansOf(p.direction, p.invoiceId) === "10",
    offset: false,
    derived: true,
  };
}

/**
 * Cash limits like InvoiceService.CashLimit, for the invoice alone: from
 * 10.000 € a GwG hint until 09.07.2027, above 10.000 € the Art. 80 warning from
 * 10.07.2027 on. The demo does not follow linked documents.
 */
function cashLimit(direction: string, id: string, extra?: Payment) {
  const list = [...db.payments, ...(extra ? [extra] : [])]
    .filter((p) => p.invoiceId === id && p.direction === direction && !p.revokedAt)
    .filter((p) => p.currency === "EUR" && methodOf(p).cash)
    .sort((a, b) => a.date.localeCompare(b.date) || a.createdAt.localeCompare(b.createdAt));
  for (const received of [true, false]) {
    const flow = list.filter(
      (p) => ((direction === "outgoing") === cents(p.amount) > 0) === received,
    );
    const total = flow.reduce((sum, p) => sum + Math.abs(cents(p.amount)), 0);
    let running = 0;
    for (const p of flow) {
      running += Math.abs(cents(p.amount));
      const ban = p.date >= "2027-07-10";
      if (ban ? running > 1_000_000 : running >= 1_000_000) {
        return cashNotice("Zu dieser Rechnung", received, total, p.date, p.id);
      }
    }
  }
  return null;
}

/** The notice of CashLimit and ExpenseCashLimit, worded for the documents. */
function cashNotice(scope: string, received: boolean, total: number, date: string, id: string) {
  const ban = date >= "2027-07-10";
  const amount = paymentMoney(fixed(total));
  const way = received ? "bar erhalten" : "bar geleistet";
  const day = date.split("-").reverse().join(".");
  const general = ban
    ? "Seit dem 10.07.2027 dürfen Unternehmen Barzahlungen über 10.000 € nach EU-Recht weder entgegennehmen noch leisten, auch nicht verteilt auf verbundene Vorgänge. Es gibt Ausnahmen, etwa für Zahlungen zwischen Privatpersonen oder Einzahlungen in den Räumen einer Bank. Ob das Verbot für dich gilt, prüft papierleicht nicht."
    : "Für Händler von Gütern gelten bei Barzahlungen ab 10.000 € Sorgfaltspflichten nach dem Geldwäschegesetz, etwa die Identifizierung des Vertragspartners. Es gibt Ausnahmen und Besonderheiten. Ob die Pflichten für dich gelten, prüft papierleicht nicht.";
  return {
    rule: ban ? "ban" : "due-diligence",
    received,
    total: fixed(total),
    date,
    paymentId: id,
    invoices: 1,
    title: ban ? "Barzahlung über 10.000 €" : "Barzahlungen ab 10.000 €",
    message: ban
      ? `${scope} hast du ${amount} ${way}, mehr als 10.000 € ab der Zahlung vom ${day}. ${general}`
      : `${scope} hast du ${amount} ${way}, die Schwelle von 10.000 € ist mit der Zahlung vom ${day} erreicht. ${general}`,
    general,
  };
}

/** The invoices of the audit data view. */
function invoiceTable() {
  return {
    name: "ausgangsrechnungen",
    title: "Ausgangsrechnungen",
    columns: ["Rechnungsnummer", "Rechnungsdatum", "Kunde", "Brutto"],
    numeric: [false, false, false, true],
    rows: db.invoices
      .filter((d) => d.status !== "draft")
      .map((d) => [
        d.number,
        d.issueDate.split("-").reverse().join("."),
        d.customer.name,
        calculate(d).totals.gross.replace(".", ","),
      ]),
  };
}

/** The payments of the audit data view, with their way like the export. */
function paymentTable() {
  const way = (p: Payment) => {
    const m = methodOf(p);
    if (m.offset) return "verrechnet";
    return (m.cash ? "bar" : "nicht bar") + (m.derived ? " (abgeleitet)" : "");
  };
  return {
    name: "zahlungen",
    title: "Zahlungen",
    columns: ["Zahlungs_ID", "Richtung", "Betrag", "Zahlungsdatum", "Quelle", "Zahlungsweg"],
    numeric: [false, false, true, false, false, false],
    rows: db.payments.map((p) => [
      p.id,
      p.direction === "incoming" ? "Ausgang" : "Eingang",
      p.amount.replace(".", ","),
      p.date.split("-").reverse().join("."),
      p.source,
      way(p),
    ]),
  };
}

/** Like InvoiceService.ExpenseCashLimit: a receipt paid in cash, alone. */
function expenseCashLimit(x: Expense) {
  const total = cents(String(x.gross ?? ""));
  if (x.paidWith !== "cash" || !x.paidDate || !(total > 0)) return null;
  const ban = x.paidDate >= "2027-07-10";
  if (ban ? total <= 1_000_000 : total < 1_000_000) return null;
  return cashNotice("Zu dieser Ausgabe", false, total, x.paidDate, x.id || "preview");
}

/** An issued credit note: settled against its invoice like in the app, amounts positive. */
function creditNoteOf(direction: string, id: string): InvoiceDraft | undefined {
  if (direction !== "outgoing") return undefined;
  const d = db.invoices.find((x) => x.id === id);
  return d?.kind === "credit-note" ? d : undefined;
}

/** What is open on an invoice or credit note before credit notes are set off, in cents. */
function unsettledCents(direction: string, id: string): number {
  const party = partyOf(direction, id);
  const gross = creditNoteOf(direction, id) ? -cents(party.gross) : cents(party.gross);
  const done = [...db.payments, ...db.adjustments]
    .filter((p) => p.invoiceId === id && p.direction === direction && !p.revokedAt)
    .reduce((sum, p) => sum + cents(p.amount), 0);
  return gross - done;
}

/** Like creditSettlements in the store: credit notes net their invoice, oldest first. */
function creditSettlements(): Map<string, number> {
  const settled = new Map<string, number>();
  const credits = db.invoices
    .filter((d) => d.status !== "draft" && d.kind === "credit-note" && d.correctsInvoiceId)
    .sort((a, b) => (a.issueDate + a.number).localeCompare(b.issueDate + b.number));
  for (const credit of credits) {
    const original = db.invoices.find((d) => d.id === credit.correctsInvoiceId);
    if (!original || original.status === "draft") continue;
    const open = unsettledCents("outgoing", original.id) - (settled.get(original.id) ?? 0);
    const amount = Math.min(unsettledCents("outgoing", credit.id), open);
    if (amount <= 0) continue;
    settled.set(credit.id, (settled.get(credit.id) ?? 0) + amount);
    settled.set(original.id, (settled.get(original.id) ?? 0) + amount);
  }
  // Like the app: unpaid, an invoice from outside the app takes the whole
  // credit of its correction; nothing is refunded.
  for (const credit of db.invoices) {
    if (credit.status === "draft" || credit.kind !== "credit-note") continue;
    if (credit.correctsInvoiceId || !credit.setOffPreceding) continue;
    const rest = unsettledCents("outgoing", credit.id);
    if (rest > 0) settled.set(credit.id, rest);
  }
  // Like the app: a Stornorechnung of a faulty invoice passes what was paid on
  // it to the invoice that replaces it.
  for (const credit of credits) {
    if (credit.correctionPurpose !== "replace") continue;
    const replacement = db.invoices.find(
      (d) => d.status !== "draft" && d.replacesInvoiceId === credit.correctsInvoiceId,
    );
    if (!replacement) continue;
    const rest = unsettledCents("outgoing", credit.id) - (settled.get(credit.id) ?? 0);
    const due = unsettledCents("outgoing", replacement.id) - (settled.get(replacement.id) ?? 0);
    const amount = Math.min(rest, due);
    if (amount <= 0) continue;
    settled.set(credit.id, (settled.get(credit.id) ?? 0) + amount);
    settled.set(replacement.id, (settled.get(replacement.id) ?? 0) + amount);
  }
  return settled;
}

function balanceOf(direction: string, id: string): PaymentBalance {
  const creditNote = creditNoteOf(direction, id);
  const party = creditNote
    ? { ...partyOf(direction, id), gross: fixed(-cents(partyOf(direction, id).gross)) }
    : partyOf(direction, id);
  const credited = direction === "outgoing" ? (creditSettlements().get(id) ?? 0) : 0;
  const paid = db.payments
    .filter((p) => p.invoiceId === id && p.direction === direction && !p.revokedAt)
    .reduce((sum, p) => sum + cents(p.amount), 0);
  const adjusted = db.adjustments
    .filter((p) => p.invoiceId === id && p.direction === direction && !p.revokedAt)
    .reduce((sum, p) => sum + cents(p.amount), 0);
  const writtenOff = db.adjustments
    .filter((p) => p.invoiceId === id && p.direction === direction && !p.revokedAt)
    .filter((p) => p.method === "writeoff")
    .reduce((sum, p) => sum + cents(p.amount), 0);
  const remaining = cents(party.gross) - paid - adjusted - credited;
  let state = remaining <= 0 ? "bezahlt" : paid > 0 ? "teilbezahlt" : "offen";
  if (remaining <= 0 && credited > 0) state = "verrechnet";
  if (remaining <= 0 && writtenOff > 0) state = "ausgebucht";
  if (remaining > 0 && party.dueDate && party.dueDate < day()) state = "überfällig";
  const plan = db.plans.find((p) => p.invoiceId === id && p.active);
  const next = plan?.rates?.find((rate) => rate.date >= day());
  const overdue = (plan?.rates ?? [])
    .filter((rate) => rate.date < day())
    .reduce((sum, rate) => sum + cents(rate.amount), 0);
  const replacing =
    direction === "outgoing" && !creditNote
      ? db.invoices.find((d) => d.id === id && d.replacesInvoiceId)
      : undefined;
  return {
    id,
    direction,
    credit: Boolean(creditNote),
    ...party,
    credited: credited ? fixed(credited) : undefined,
    correctsNumber: creditNote?.precedingInvoiceNumber || undefined,
    replacesNumber: replacing?.precedingInvoiceNumber || undefined,
    paid: fixed(paid),
    adjusted: adjusted ? fixed(adjusted) : undefined,
    writtenOff: writtenOff ? fixed(writtenOff) : undefined,
    remaining: fixed(Math.max(remaining, 0)),
    overpaid: fixed(Math.max(-remaining, 0)),
    state,
    installments: Boolean(plan),
    nextDate: next?.date ?? "",
    nextAmount: next?.amount ?? "",
    overdueAmount: plan
      ? fixed(Math.max(0, Math.min(overdue - paid + cents(plan.baselinePaid), remaining)))
      : "",
    planNeedsReview: false,
    meansCode: meansOf(direction, id),
  };
}

function overview() {
  const invoices = [
    ...db.invoices.filter((d) => d.status !== "draft").map((d) => balanceOf("outgoing", d.id)),
    ...db.received.filter((r) => r.status !== "misimport").map((r) => balanceOf("incoming", r.id)),
  ];
  const methods = Object.fromEntries(db.payments.map((p) => [p.id, methodOf(p)]));
  return { invoices, payments: clone(db.payments), adjustments: clone(db.adjustments), methods };
}

function paymentBooking(b: Booking): PaymentBooking {
  return {
    id: b.id,
    accountId: b.accountId,
    source: "fints",
    data: clone(b.data),
    duplicate: false,
  };
}

// Like core/service.BankStatements: months before this one with a booking
// day that no statement (still filed) covers.
function bankStatements(): BankStatementAccount[] {
  const key = (db.account.data.iban ?? "").replace(/\s+/g, "").toUpperCase();
  const days = db.bookings.map((b) => b.data.booking_date.slice(0, 10)).sort();
  if (db.statements === null) {
    const [from, to] = monthBounds(days[0]?.slice(0, 7) ?? "2026-01");
    db.statements = [
      {
        id: "demo-statement-1",
        account: key,
        from,
        to,
        filename: "Kontoauszug_" + from.slice(0, 7) + ".pdf",
        size: 48211,
        source: "fints",
        bankYear: Number(from.slice(0, 4)),
        bankNumber: Number(from.slice(5, 7)),
        addedAt: now(),
      },
    ];
  }
  const thisMonth = new Date().toISOString().slice(0, 7);
  const covered = (day: string) =>
    db.statements!.some((st) => !st.withdrawn && st.from <= day && day <= st.to);
  const missing = [
    ...new Set(
      days.filter((d) => d.slice(0, 7) < thisMonth && !covered(d)).map((d) => d.slice(0, 7)),
    ),
  ].sort((a, b) => b.localeCompare(a));
  const statements = db.statements
    .filter((st) => st.account === key)
    .sort((a, b) => b.from.localeCompare(a.from));
  return [{ account: key, statements: clone(statements), missing }];
}

function reconcile() {
  const open = overview().invoices.filter((b) => b.state !== "bezahlt" && b.state !== "ausgebucht");
  const used = new Set(
    db.payments.filter((p) => !p.revokedAt && p.bookingId).map((p) => p.bookingId),
  );
  const treated = new Map(db.treatments.filter((t) => t.kind).map((t) => [t.bookingId, t]));
  const pending: BookingReview[] = [];
  for (const b of db.bookings) {
    if (used.has(b.id) || treated.has(b.id)) continue;
    const taken = db.incomes
      .filter((x) => x.bookingId === b.id && !x.cancelledAt)
      .reduce((sum, x) => sum + cents(x.gross), 0);
    if (taken && taken >= Math.abs(b.data.amount)) continue;
    const direction = b.data.amount > 0 ? "outgoing" : "incoming";
    const amount = Math.abs(b.data.amount) - taken; // FinTS amounts are in cents
    const text = `${b.data.description ?? ""} ${b.data.counterparty_name ?? ""}`.toLowerCase();
    const suggestions = open
      .filter((invoice) => invoice.direction === direction)
      .map((invoice) => {
        const reasons: string[] = [];
        if (invoice.number && text.includes(invoice.number.toLowerCase()))
          reasons.push("Rechnungsnummer");
        if (cents(invoice.remaining) === amount) reasons.push("Betrag");
        if (invoice.partner && text.includes(invoice.partner.toLowerCase().split(" ")[0]))
          reasons.push("Geschäftspartner");
        return { invoice, reasons, certain: reasons.length >= 2 };
      })
      .filter((s) => s.reasons.length > 0)
      .sort((a, b) => b.reasons.length - a.reasons.length);
    pending.push({
      booking: paymentBooking(b),
      remaining: fixed(Math.sign(b.data.amount) * amount),
      suggestions,
      expenses: [],
      incomes: db.incomes
        .filter(
          (x) =>
            b.data.amount > 0 &&
            !x.bookingId &&
            !x.cancelledAt &&
            (x.paidWith || "bank") === "bank" &&
            cents(x.gross) <= amount,
        )
        .map((x) => ({
          id: x.id,
          number: x.number,
          documentNumber: x.documentNumber ?? "",
          partner: x.partner,
          date: x.date,
          gross: x.gross,
          reasons: cents(x.gross) === amount ? ["Betrag"] : [],
        })),
      // As in the backend: payments entered by hand that this booking can carry.
      recorded: db.payments
        .filter((p) => {
          const way = methodOf(p);
          const days = Math.abs(Date.parse(b.data.booking_date) - Date.parse(p.date)) / 86_400_000;
          return (
            p.source === "manual" &&
            !p.bookingId &&
            !p.revokedAt &&
            !way.cash &&
            !way.offset &&
            !["discount", "writeoff"].includes(p.method ?? "") &&
            p.direction === direction &&
            cents(p.amount) <= amount &&
            days <= 45
          );
        })
        .map((p) => {
          const party = partyOf(p.direction, p.invoiceId);
          const reasons: string[] = [];
          if (party.number && text.includes(party.number.toLowerCase()))
            reasons.push("Rechnungsnummer");
          if (cents(p.amount) === amount) reasons.push("Betrag");
          if (party.partner && text.includes(party.partner.toLowerCase().split(" ")[0]))
            reasons.push("Geschäftspartner");
          return {
            paymentId: p.id,
            invoiceId: p.invoiceId,
            direction: p.direction,
            number: party.number,
            partner: party.partner,
            date: p.date,
            amount: p.amount,
            currency: p.currency,
            reasons,
          };
        })
        .sort((a, b) => b.reasons.length - a.reasons.length),
    });
  }
  const other = db.bookings
    .filter((b) => treated.has(b.id))
    .map((b) => ({ booking: paymentBooking(b), treatment: treated.get(b.id)! }));
  return { other, automatic: 0, pending, incomes: [...db.incomes], overview: overview() };
}

// The journal of the demo, from the same data as the lists.
function journal(from: string, to: string) {
  const inside = (date: string) => date >= from && date <= to;
  const balances = new Map(overview().invoices.map((b) => [b.id, b]));
  const account = (id?: string) => db.bookings.find((b) => b.id === id)?.accountId ?? "";
  const base = {
    text: "",
    number: "",
    currency: "EUR",
    parts: null as { refId: string; number: string; partner: string; amount: string }[] | null,
    proof: "document",
    refId: "",
    direction: "",
    bookingId: "",
    account: "",
  };
  // The payments of one bank booking are one movement of money.
  const payment = (p: Payment) => {
    const b = balances.get(p.invoiceId);
    const out = p.direction === "incoming";
    const amount = fixed((out ? -1 : 1) * cents(p.amount));
    return {
      ...base,
      key: `payment:${p.id}`,
      kind: "payment",
      id: p.id,
      refId: p.invoiceId,
      direction: p.direction,
      bookingId: p.bookingId ?? "",
      account: account(p.bookingId),
      date: p.date,
      partner: b?.partner ?? "",
      number: b?.number ?? "",
      text: p.reason,
      group: out ? "out" : "in",
      category: out ? "Eingangsrechnung" : "Kundenrechnung",
      amount,
      currency: p.currency,
      parts: [{ refId: p.invoiceId, number: b?.number ?? "", partner: b?.partner ?? "", amount }],
    };
  };
  const merged = new Map<string, ReturnType<typeof payment>>();
  const payments: ReturnType<typeof payment>[] = [];
  for (const p of db.payments.filter((p) => !p.revokedAt && inside(p.date))) {
    const entry = payment(p);
    const first = p.bookingId ? merged.get(`${p.bookingId}|${p.direction}`) : undefined;
    if (!first) {
      if (p.bookingId) merged.set(`${p.bookingId}|${p.direction}`, entry);
      payments.push(entry);
      continue;
    }
    first.amount = fixed(cents(first.amount) + cents(entry.amount));
    first.parts.push(...entry.parts);
    first.text = `auf ${first.parts.length} Rechnungen aufgeteilt`;
    if (!first.number.split(", ").includes(entry.number)) first.number += `, ${entry.number}`;
    if (!first.partner.split(", ").includes(entry.partner)) first.partner += `, ${entry.partner}`;
  }
  return [
    ...payments,
    ...db.incomes
      .filter((x) => !x.cancelledAt && inside(x.date))
      .map((x) => ({
        ...base,
        key: `income:${x.id}`,
        kind: "income",
        id: x.id,
        bookingId: x.bookingId,
        account: account(x.bookingId) || (x.paidWith === "cash" ? "bar" : "per Bank"),
        date: x.date,
        partner: x.partner,
        number: x.documentNumber || x.number,
        text: x.note ?? "",
        group: x.kind === "refund" || x.kind === "return" ? "out" : "in",
        category: "Einnahme ohne Rechnung",
        amount: x.gross,
        proof: x.fileSum || x.legacyId ? "document" : x.selfProof ? "self" : "",
      })),
    ...db.treatments
      .filter((t) => t.kind)
      .map((t) => ({ t, b: db.bookings.find((b) => b.id === t.bookingId) }))
      .filter(({ b }) => b && inside(b.data.booking_date))
      .flatMap(({ t, b }) =>
        shares(t, b!).map((x, i) => ({
          ...base,
          key: x.split ? `booking:${b!.id}#${i + 1}` : `booking:${b!.id}`,
          kind: "treatment",
          id: b!.id,
          bookingId: b!.id,
          account: b!.accountId,
          date: b!.data.booking_date,
          partner: b!.data.counterparty_name ?? "",
          text:
            (x.split ? `Teil von ${fixed(Math.abs(b!.data.amount)).replace(".", ",")} €. ` : "") +
            (t.note || b!.data.description || ""),
          group: x.kind === "vat" ? (x.cents > 0 ? "in" : "out") : "other",
          category: treatmentLabels[x.kind] ?? "Sonstiges",
          amount: fixed(x.cents),
          proof: "statement",
        })),
      ),
    ...reconcile()
      .pending.filter((r) => inside(r.booking.data.booking_date))
      .map((r) => ({
        ...base,
        key: `booking:${r.booking.id}`,
        kind: "open",
        id: r.booking.id,
        bookingId: r.booking.id,
        account: r.booking.accountId,
        date: r.booking.data.booking_date,
        partner: r.booking.data.counterparty_name ?? "",
        text: r.booking.data.description ?? "",
        group: "open",
        category: "Nicht zugeordnet",
        amount: r.remaining,
        proof: "",
      })),
  ].sort((a, b) => (a.date < b.date ? 1 : a.date > b.date ? -1 : 0));
}

// Incomes without an invoice live in the demo's memory only.
function saveIncome(upload: { income: Income }): Income {
  const x = upload.income;
  const booking = db.bookings.find((b) => b.id === x.bookingId);
  if (x.bookingId && (!booking || booking.data.amount <= 0))
    throw new Error("Bankumsatz nicht gefunden.");
  const date = booking?.data.booking_date ?? x.date;
  if (!date) throw new Error("Gib an, wann das Geld kam.");
  const gross = Number(x.gross);
  const rate = { "19": 19, "7": 7 }[x.taxRate] ?? 0;
  const net = Math.round((gross * 10000) / (100 + rate)) / 100;
  const stored: Income = {
    ...x,
    id: newID("inc"),
    number: `E-2026-${String(db.incomes.length + 1).padStart(4, "0")}`,
    date,
    taxDate: x.taxDate || date,
    gross: gross.toFixed(2),
    net: net.toFixed(2),
    tax: (gross - net).toFixed(2),
    bookingAmount: booking ? (booking.data.amount / 100).toFixed(2) : "",
    fileSum: x.attachmentName ? "demo" : "",
    createdAt: now(),
  };
  db.incomes.unshift(stored);
  return stored;
}

function recordPayment(p: Payment): Payment {
  const amount = parseAmount(p.amount);
  if (!Number.isFinite(amount) || amount === 0)
    throw new Error("Der Betrag ist ungültig. Gib eine Zahl ungleich 0 ein.");
  const booking = db.bookings.find((b) => b.id === p.bookingId);
  const stored: Payment = {
    id: newID("pay"),
    invoiceId: p.invoiceId,
    direction: p.direction,
    amount: amount.toFixed(2),
    currency: p.currency || "EUR",
    date: p.date || booking?.data.booking_date || day(),
    source: p.source || "manual",
    method:
      p.method ||
      ((p.source || "manual") === "manual" && meansOf(p.direction, p.invoiceId) === "10"
        ? "cash"
        : "noncash"),
    bookingId: p.bookingId || "",
    reason: p.reason || "",
    createdAt: now(),
    revokedAt: "",
    revocationReason: "",
  };
  db.payments.push(stored);
  return clone(stored);
}

/** Like InvoiceService.RecordAdjustment: a Skonto or a write-off settles the open rest without money; only an issued invoice is written off. */
function recordAdjustment(
  direction: string,
  kind: string,
  invoiceID: string,
  amountText: string,
  date: string,
  reason: string,
): Payment {
  if (kind !== "discount" && kind !== "writeoff") throw new Error("Wähle Skonto oder Ausbuchung.");
  if (direction !== "outgoing" && direction !== "incoming")
    throw new Error("Ungültige Rechnungsart.");
  if (direction === "incoming" && kind === "writeoff")
    throw new Error(
      "Eine Verbindlichkeit lässt sich nicht ausbuchen. Erfasse ein Skonto, wenn du weniger gezahlt hast.",
    );
  const balance = balanceOf(direction, invoiceID);
  const open = cents(balance.remaining);
  const amount = amountText.trim() ? Math.round(parseAmount(amountText) * 100) : open;
  if (!Number.isFinite(amount) || amount <= 0) throw new Error("Gib einen Betrag über null ein.");
  if (amount > open)
    throw new Error("Der Betrag ist höher als der noch offene Betrag der Rechnung.");
  if (!reason.trim()) throw new Error("Gib einen Buchungsgrund an.");
  const stored: Payment = {
    id: newID("pay"),
    invoiceId: invoiceID,
    direction,
    amount: fixed(amount),
    currency: balance.currency || "EUR",
    date: date || day(),
    source: "manual",
    method: kind,
    bookingId: "",
    reason: reason.trim(),
    createdAt: now(),
    revokedAt: "",
    revocationReason: "",
  };
  db.adjustments.push(stored);
  return clone(stored);
}

// ---- Reminders ------------------------------------------------------------

function fillTemplate(text: string, values: Record<string, string>) {
  return text.replace(/\{([^{}]+)\}/g, (match, name: string) => values[name.trim()] ?? match);
}

function proposal(id: string): ReminderProposal {
  const d = find(db.invoices, id, "Rechnung");
  const balance = balanceOf("outgoing", id);
  const history = db.reminders.filter((r) => r.invoiceId === id);
  const last = history.at(-1) ?? null;
  const level = Math.min(history.length + 1, 3);
  const settings = db.reminderSettings.levels![level - 1];
  const today = day();
  const daysOverdue = d.dueDate ? Math.max(0, daysBetween(d.dueDate, today)) : 0;
  const nextDate = last
    ? addDays(last.paymentDue, settings.waitDays)
    : d.dueDate
      ? addDays(d.dueDate, settings.waitDays)
      : "";
  const fee = cents(settings.fee) || 0;
  const overdue = d.dueDate !== "" && d.dueDate < today;
  const eligible =
    d.status !== "draft" && overdue && cents(balance.remaining) > 0 && history.length < 3;
  return {
    today,
    invoiceId: id,
    number: d.number,
    partner: d.customer.name,
    currency: d.currency,
    eligible,
    reason: eligible
      ? ""
      : history.length >= 3
        ? "Alle drei Mahnstufen sind schon erstellt."
        : cents(balance.remaining) > 0
          ? "Die Rechnung ist noch nicht fällig."
          : "Die Rechnung ist komplett bezahlt.",
    due: eligible && nextDate !== "" && nextDate <= today,
    complete: cents(balance.remaining) <= 0,
    level,
    title: settings.title,
    amount: balance.remaining,
    remaining: balance.remaining,
    fee: fixed(fee),
    interest: "0.00",
    total: fixed(cents(balance.remaining) + fee),
    dueSince: d.dueDate,
    daysOverdue,
    nextDate,
    paymentDue: addDays(today, settings.paymentDays),
    installment: false,
    last,
  };
}

function reminderTexts(p: ReminderProposal) {
  const d = find(db.invoices, p.invoiceId, "Rechnung");
  const level = db.reminderSettings.levels![p.level - 1];
  const values = {
    rechnungsnummer: d.number,
    rechnungsdatum: germanDate(d.issueDate),
    betrag: money(cents(p.total)) + " €",
    faelligkeit: germanDate(d.dueDate),
    frist: germanDate(p.paymentDue),
    firma: db.company.name,
    kunde: d.customer.name,
  };
  return { subject: fillTemplate(level.subject, values), text: fillTemplate(level.text, values) };
}

function recordReminder(id: string, channel: string): Reminder {
  const p = proposal(id);
  if (!p.eligible) throw new Error("Für diese Rechnung gibt es keine weitere Erinnerung.");
  const texts = reminderTexts(p);
  const reminder: Reminder = {
    id: newID("rem"),
    invoiceId: id,
    number: p.number,
    level: p.level,
    title: p.title,
    date: p.today,
    currency: p.currency,
    amount: p.remaining,
    fee: p.fee,
    interest: p.interest,
    total: p.total,
    dueSince: p.dueSince,
    paymentDue: p.paymentDue,
    installment: false,
    channel,
    ...texts,
    fileName: `${p.number}-${p.title.replace(/\W+/g, "-")}.pdf`,
    documentSha256: "",
    createdAt: now(),
  };
  db.reminders.push(reminder);
  return clone(reminder);
}

// ---- Quotes ---------------------------------------------------------------

function quoteView(q: Quote): QuoteView {
  const calc = calculate(q.document);
  const invoice = q.invoiceId ? db.invoices.find((d) => d.id === q.invoiceId) : undefined;
  const validation =
    q.status === "draft"
      ? validate({ ...q.document, dueDate: q.document.dueDate || q.validUntil }, db.company)
      : { state: "valid", issues: [] };
  return {
    quote: q,
    company: db.company,
    totals: calc.totals,
    lineTotals: calc.lineTotals,
    validation,
    ...(invoice && invoice.status !== "draft" ? { invoiceNumber: invoice.number } : {}),
    ...billingOf(q, calc.totals.gross),
  };
}

/** The billing of a sent quote for its view: the derived status goes into the quote. */
function billingOf(q: Quote, gross: string) {
  if (q.status === "draft") return {};
  const { status, ...billing } = quoteBilling(q.status, gross, q.id);
  if (status) q.status = status;
  return billing;
}

function quoteNumber(q: Quote) {
  if (
    q.status === "draft" &&
    q.automaticNumber !== false &&
    !db.quotes.some((x) => x.id === q.id && x.number === q.number && q.number)
  )
    q.number = `AN-${yearOf(q.document.issueDate)}-${String(db.counters.quote + 1).padStart(4, "0")}`;
  q.document.number = q.number;
  return q;
}

function saveQuote(input: Quote): QuoteView {
  const q = clone(input);
  q.updatedAt = now();
  if (!q.id) {
    db.counters.quote++;
    q.id = newID("quo");
    q.number =
      q.automaticNumber === false && q.number
        ? q.number
        : `AN-${yearOf(q.document.issueDate)}-${String(db.counters.quote).padStart(4, "0")}`;
    q.status = "draft";
    q.createdAt = q.updatedAt;
    db.quotes.push(q);
  } else {
    const index = db.quotes.findIndex((x) => x.id === q.id);
    if (index >= 0 && db.quotes[index].status !== "draft")
      throw new Error("Dieses Angebot ist schon versendet und lässt sich nicht mehr ändern.");
    if (index < 0) db.quotes.push(q);
    else db.quotes[index] = q;
  }
  q.document.number = q.number;
  return quoteView(clone(q));
}

function quoteSummaries(): QuoteSummary[] {
  return [...db.quotes]
    .sort((a, b) => b.number.localeCompare(a.number))
    .map((q) => ({
      id: q.id,
      number: q.number,
      customerId: q.document.customerId,
      customerName: q.document.customer.name,
      issueDate: q.document.issueDate,
      validUntil: q.validUntil,
      status: q.status,
      gross: calculate(q.document).totals.gross,
      invoiceId: q.invoiceId ?? "",
      invoiceNumber:
        db.invoices.find((d) => d.id === q.invoiceId && d.status !== "draft")?.number ?? "",
      updatedAt: q.updatedAt,
      ...quoteBilling(q.status, calculate(q.document).totals.gross, q.id),
    }));
}

// ---- Quote billing (like core/service/quote_billing.go) --------------------

/** The advance invoices made from a quote, oldest first; cancelled ones no longer count. */
function quoteAdvances(quoteId: string): QuoteAdvance[] {
  return db.invoices
    .filter(
      (d) =>
        d.quoteId === quoteId &&
        d.advancePayment &&
        (d.kind || "invoice") === "invoice" &&
        !db.invoices.some(
          (c) => c.kind === "credit-note" && c.status !== "draft" && c.correctsInvoiceId === d.id,
        ),
    )
    .sort((a, b) => (a.createdAt || "").localeCompare(b.createdAt || ""))
    .map((d) => ({
      id: d.id,
      number: d.status === "draft" ? "" : d.number,
      issueDate: d.issueDate,
      gross: calculate(d).totals.gross,
      status:
        d.status === "draft"
          ? "draft"
          : balanceOf("outgoing", d.id).state === "bezahlt"
            ? "paid"
            : "issued",
    }));
}

/** An accepted quote with advances is partly billed: its advances and what is left. */
function quoteBilling(status: string, gross: string, quoteId: string) {
  const advances = quoteAdvances(quoteId);
  if (status === "converted" || !advances.length) return {};
  const rest = advances.reduce((sum, a) => sum - cents(a.gross), cents(gross));
  return {
    status: status === "accepted" ? "partial" : status,
    advances,
    remaining: fixed(Math.max(0, rest)),
  };
}

function billedQuote(id: string): Quote {
  const q = find(db.quotes, id, "Angebot");
  if (q.status === "converted")
    throw new Error("Das Angebot wurde bereits in eine Rechnung umgewandelt.");
  if (q.status !== "accepted")
    throw new Error("Das Angebot ist noch nicht angenommen. Markiere es zuerst als angenommen.");
  return q;
}

/** The quote's tax groups, highest rate first, amounts in cents. */
function quoteGroups(q: Quote) {
  return calculate(q.document).groups.sort((a, b) => b.rate - a.rate);
}

const grossOf = (net: number, rate: number) => net + Math.round((net * rate) / 100);

function netFor(target: number, rate: number): number {
  const start = Math.round((target * 100) / (100 + rate));
  let best = start;
  for (let step = -3; step <= 3; step++) {
    const n = start + step;
    if (n >= 0 && Math.abs(grossOf(n, rate) - target) < Math.abs(grossOf(best, rate) - target))
      best = n;
  }
  return best;
}

function advanceNets(
  groups: ReturnType<typeof quoteGroups>,
  request: QuoteAdvanceRequest,
  value: number,
): number[] {
  if (request.mode === "percent") return groups.map((g) => Math.round((g.basis * value) / 100));
  const total = groups.reduce((sum, g) => sum + g.basis + g.tax, 0);
  const amount = Math.round(value * 100);
  // Split the cents like the gross per rate, then find the net amounts.
  const exact = groups.map((g) => (amount * (g.basis + g.tax)) / total);
  const targets = exact.map(Math.floor);
  let rest = amount - targets.reduce((a, b) => a + b, 0);
  [...exact.keys()]
    .sort((a, b) => exact[b] - targets[b] - (exact[a] - targets[a]))
    .forEach((i) => {
      if (rest-- > 0) targets[i]++;
    });
  const nets = groups.map((g, i) => netFor(targets[i], g.rate));
  const sum = () => nets.reduce((acc, n, i) => acc + grossOf(n, groups[i].rate), 0);
  for (let step = 1; step <= 3 && sum() !== amount; step++)
    for (let i = 0; i < nets.length && sum() !== amount; i++)
      for (const sign of [1, -1]) {
        const before = nets[i];
        nets[i] = before + sign * step;
        if (nets[i] >= 0 && sum() === amount) break;
        nets[i] = before;
      }
  return nets;
}

function quoteAdvance(id: string, request: QuoteAdvanceRequest) {
  const q = billedQuote(id);
  const groups = quoteGroups(q);
  const quoteNet = groups.reduce((sum, g) => sum + g.basis, 0);
  const quoteGross = groups.reduce((sum, g) => sum + g.basis + g.tax, 0);
  const value = parseAmount(request.value);
  if (!(value > 0))
    throw new Error(
      request.mode === "amount"
        ? "Gib den Betrag der Anzahlung an."
        : "Gib den Anteil der Anzahlung in Prozent an.",
    );
  if (request.mode === "percent" && value > 100)
    throw new Error("Die Anzahlung kann höchstens 100 % des Angebots sein.");
  if (request.mode === "amount" && Math.round(value * 100) > quoteGross)
    throw new Error("Die Anzahlung darf nicht höher sein als das Angebot.");
  if (request.mode !== "percent" && request.mode !== "amount")
    throw new Error("Wähle, wie hoch die Anzahlung ist.");
  const nets = advanceNets(groups, request, value);
  const earlier = quoteAdvances(id).reduce((sum, a) => sum + cents(a.gross), 0);
  const label = request.mode === "percent" ? `${String(value).replace(".", ",")} % ` : "";
  const description = `Anzahlung ${label}gemäß Angebot ${q.number} vom ${germanDate(q.document.issueDate)}`;
  const d = clone(q.document);
  const lines = groups.flatMap((g, i) => {
    if (nets[i] <= 0) return [];
    const template = (q.document.lines ?? []).find(
      (line) => (parseAmount(line.taxRate) || 0) === g.rate,
    );
    return [
      {
        id: "",
        productId: "",
        name: description,
        description:
          groups.length > 1
            ? g.category === "S"
              ? `Leistungen mit ${String(g.rate).replace(".", ",")} % Umsatzsteuer`
              : "Leistungen ohne Umsatzsteuer"
            : "",
        quantity: "1",
        unit: "C62",
        unitPrice: fixed(nets[i]),
        taxRate: template?.taxRate ?? String(g.rate),
        taxCategory: template?.taxCategory ?? g.category,
        ...(template?.taxTreatment ? { taxTreatment: template.taxTreatment } : {}),
        ...(template?.exemptionReason ? { exemptionReason: template.exemptionReason } : {}),
      },
    ];
  });
  if (!lines.length) throw new Error("Die Anzahlung ist zu klein für eine Rechnung.");
  lines.forEach((line, i) => (line.id = String(i + 1)));
  Object.assign(d, {
    id: "",
    number: "",
    automaticNumber: true,
    kind: "invoice",
    status: "draft",
    advancePayment: true,
    issueDate: day(),
    dueDate: addDays(day(), d.customer.paymentTermDays ?? 14),
    paymentReference: "",
    notes: "",
    lines,
    adjustments: [],
    quoteId: q.id,
    quoteNumber: q.number,
    issuerSnapshot: null,
  });
  const calc = calculate(d);
  if (earlier + cents(calc.totals.gross) > quoteGross)
    throw new Error(
      `Die Anzahlung ist höher als der Rest des Angebots. Offen sind noch ${money(quoteGross - earlier)} €.`,
    );
  const plan: QuoteAdvancePlan = {
    description,
    quoteNet: fixed(quoteNet),
    quoteGross: fixed(quoteGross),
    earlier: fixed(earlier),
    net: calc.totals.net,
    tax: calc.totals.tax,
    gross: calc.totals.gross,
    groups: groups.map((g) => {
      const built = calc.groups.find((b) => b.category === g.category && b.rate === g.rate);
      return {
        category: g.category,
        rate: String(g.rate),
        quoteNet: fixed(g.basis),
        net: fixed(built?.basis ?? 0),
        tax: fixed(built?.tax ?? 0),
        gross: fixed((built?.basis ?? 0) + (built?.tax ?? 0)),
      };
    }),
  };
  return { plan, draft: d };
}

/** An advance invoice as the choice of a Restrechnung shows it. */
function remainderOption(d: InvoiceDraft): RemainderAdvance {
  const calculation = calculate(d);
  const gross = Number(calculation.totals.gross);
  const received = db.payments
    .filter((p) => p.invoiceId === d.id && p.direction === "outgoing" && !p.revokedAt)
    .reduce((sum, p) => sum + Number(p.amount), 0);
  return {
    id: d.id,
    number: d.number,
    issueDate: d.issueDate,
    gross: gross.toFixed(2),
    received: Math.min(gross, received).toFixed(2),
    open: Math.max(0, gross - received).toFixed(2),
    groups: calculation.groups.map((g) => ({
      category: g.category,
      rate: g.rate.toFixed(2),
      basis: (g.basis / 100).toFixed(2),
      tax: (g.tax / 100).toFixed(2),
    })),
  };
}

/** The positions of a Restrechnung: the supply per rate less what the advances received. */
function remainderLines(ids: string[], totals: RemainderTotal[]) {
  const received = new Map<string, number>();
  for (const id of ids) {
    const option = remainderOption(find(db.invoices, id, "Rechnung"));
    const share = Number(option.gross) > 0 ? Number(option.received) / Number(option.gross) : 0;
    for (const g of option.groups ?? []) {
      const key = `${g.category}|${Number(g.rate)}`;
      received.set(key, (received.get(key) ?? 0) + Math.round(cents(g.basis) * share));
    }
  }
  const lines = totals
    .map((t) => ({
      t,
      rest: cents(t.net) - (received.get(`${t.category}|${Number(t.rate)}`) ?? 0),
    }))
    .filter(({ rest }) => rest > 0)
    .map(({ t, rest }, i) => ({
      id: String(i + 1),
      productId: "",
      name: "Restliches Entgelt",
      description: "Gesamtleistung abzüglich der Anzahlungen",
      quantity: "1",
      unit: "C62",
      unitPrice: fixed(rest),
      taxRate: String(Number(t.rate)),
      taxCategory: t.category,
    }));
  if (!lines.length)
    throw new Error(
      "Die Anzahlungen decken die Leistung schon ganz. Dann bleibt keine Restrechnung.",
    );
  return lines;
}

function quoteRemainderAdvances(id: string): RemainderAdvance[] {
  billedQuote(id);
  const own = quoteAdvances(id);
  if (own.some((a) => a.status === "draft"))
    throw new Error(
      "Eine Anzahlungsrechnung zu diesem Angebot ist noch ein Entwurf. Stell sie aus oder lösche sie, bevor du die Restrechnung schreibst.",
    );
  if (!own.length)
    throw new Error(
      "Das Angebot hat keine Anzahlung. Schreib die Rechnung über das ganze Angebot.",
    );
  const taken = new Set(
    db.invoices
      .filter((d) => d.status !== "draft")
      .flatMap((d) => (d.finalBilling?.advances ?? []).map((a) => a.invoiceId)),
  );
  const advances = own
    .filter((a) => !taken.has(a.id))
    .map((a) => remainderOption(find(db.invoices, a.id, "Rechnung")));
  if (!advances.length)
    throw new Error("Die Anzahlungen dieses Angebots hat schon eine andere Rechnung abgerechnet.");
  return advances;
}

// ---- Dashboard & finance --------------------------------------------------

function bucket(items: PaymentBalance[]) {
  return {
    count: items.length,
    amount: fixed(items.reduce((sum, b) => sum + cents(b.remaining), 0)),
    foreign: 0,
  };
}

function quarter() {
  const today = new Date();
  const q = Math.floor(today.getMonth() / 3);
  const from = new Date(today.getFullYear(), q * 3, 1, 12).toLocaleDateString("sv-SE");
  const to = new Date(today.getFullYear(), q * 3 + 3, 0, 12).toLocaleDateString("sv-SE");
  return { label: `Q${q + 1} ${today.getFullYear()}`, from, to };
}

function dashboard() {
  const all = overview().invoices.filter((b) => b.state !== "bezahlt" && b.state !== "ausgebucht");
  const receivable = all.filter((b) => b.direction === "outgoing");
  const payable = all.filter((b) => b.direction === "incoming");
  const q = quarter();
  return {
    today: day(),
    receivable: bucket(receivable),
    receivableOverdue: bucket(receivable.filter((b) => b.state === "überfällig")),
    payable: bucket(payable),
    payableOverdue: bucket(payable.filter((b) => b.state === "überfällig")),
    nextDue: [...all]
      .filter((b) => b.dueDate)
      .sort((a, b) => a.dueDate.localeCompare(b.dueDate))
      .slice(0, 5),
    unassignedBookings: reconcile().pending.length,
    receivedToReview: db.received.filter(
      (r) => r.status === "active" && awaitsInputTaxDecision(r.inspection),
    ).length,
    plansToReview: 0,
    refundsToCredit: 0,
    taxProfileMissing: false,
    filing: "self",
    smallBusiness: db.company.smallBusiness,
    financeLabel: q.label,
    financeFrom: q.from,
    financeTo: q.to,
    financeIssues: [],
  };
}

function figure(
  label: string,
  area: string,
  explanation: string,
  items: (Omit<FinanceEntry, "date"> & { date?: string })[],
  amount?: number,
): FinanceFigure {
  const entries = items.map((e) => ({ date: "", ...e }));
  const sum = amount ?? entries.reduce((total, e) => total + cents(e.amount), 0);
  return {
    label,
    area,
    explanation,
    amount: fixed(sum),
    available: true,
    incomplete: false,
    entries,
  };
}

function financeReport(from: string, to: string): FinanceReport {
  if (!from || !to || to < from)
    throw new Error("Der Zeitraum ist ungültig. Wähle einen gültigen Zeitraum.");
  const inRange = (date: string) => date >= from && date <= to;
  const label = (p: Payment) => {
    const party = partyOf(p.direction, p.invoiceId);
    return `Zahlung zu ${party.number} · ${party.partner}`;
  };
  const active = db.payments.filter((p) => !p.revokedAt && inRange(p.date));
  const inflows = active
    .filter((p) => p.direction === "outgoing")
    .map((p) => ({ kind: "payment", id: p.id, date: p.date, label: label(p), amount: p.amount }));
  const outflows = active
    .filter((p) => p.direction === "incoming")
    .map((p) => ({
      kind: "payment",
      id: p.id,
      date: p.date,
      label: label(p),
      amount: fixed(-cents(p.amount)),
    }));
  // As in the backend, a split booking counts once per part.
  const classified = db.treatments
    .filter((t) => t.kind)
    .map((t) => ({ t, b: db.bookings.find((b) => b.id === t.bookingId)! }))
    .filter(({ b }) => b && inRange(b.data.booking_date))
    .flatMap(({ t, b }) => shares(t, b).map((x) => ({ ...x, b })));
  const other = classified.map(({ b, cents: amount }) => ({
    kind: "booking",
    id: b.id,
    date: b.data.booking_date,
    label: b.data.counterparty_name || b.data.description || "Bankumsatz",
    amount: fixed(amount),
  }));
  // As in the backend, payments to the tax office count as expenses, refunds as income.
  const vatMovements = classified
    .filter((x) => x.kind === "vat")
    .map(({ b, cents: amount }) => ({
      kind: "vat",
      id: b.id,
      date: b.data.booking_date,
      label: b.data.counterparty_name || b.data.description || "Finanzamt",
      amount: fixed(amount),
      note: "Umsatzsteuer (Finanzamt)",
    }));
  const open = overview().invoices.filter((b) => b.state !== "bezahlt" && b.state !== "ausgebucht");
  const receivables = open
    .filter((b) => b.direction === "outgoing")
    .map((b) => ({
      kind: "invoice",
      id: b.id,
      date: b.dueDate,
      label: `${b.number} · ${b.partner}`,
      amount: b.remaining,
    }));
  const payables = open
    .filter((b) => b.direction === "incoming")
    .map((b) => ({
      kind: "received",
      id: b.id,
      date: b.dueDate,
      label: `${b.number} · ${b.partner}`,
      amount: b.remaining,
    }));
  const issued = db.invoices.filter((d) => d.status !== "draft" && inRange(d.issueDate));
  const rates = new Map<string, { category: string; percent: string; net: number; tax: number }>();
  const outputEntries: FinanceEntry[] = [];
  for (const d of issued) {
    const calc = calculate(d);
    outputEntries.push({
      kind: "invoice",
      id: d.id,
      date: d.issueDate,
      label: `${d.number} · ${d.customer.name}`,
      amount: calc.totals.tax,
    });
    for (const g of calc.groups) {
      const key = `${g.category}/${g.rate}`;
      const line = rates.get(key) ?? {
        category: g.category,
        percent: String(g.rate),
        net: 0,
        tax: 0,
      };
      line.net += g.basis;
      line.tax += g.tax;
      rates.set(key, line);
    }
  }
  const countable = db.received.filter(
    (r) =>
      r.status !== "misimport" &&
      r.inspection.issueDate &&
      r.inspection.totals.tax &&
      countsForInputTax(r.inspection),
  );
  const paidEntries = countable.filter(countsOnPayment).flatMap((r) =>
    active
      .filter((p) => p.direction === "incoming" && p.invoiceId === r.id)
      .map((p) => ({
        kind: "payment",
        id: p.id,
        date: p.date,
        label: label(p),
        amount: fixed(
          (cents(r.inspection.totals.tax) * cents(p.amount)) / cents(r.inspection.totals.gross),
        ),
        note: "Mit der Zahlung",
      })),
  );
  const inputEntries = countable
    .filter((r) => !countsOnPayment(r) && inRange(r.inspection.issueDate))
    .map<FinanceEntry>((r) => ({
      kind: "received",
      id: r.id,
      date: r.inspection.issueDate,
      label: `${r.inspection.invoiceNumber} · ${r.inspection.sellerName}`,
      amount: countedInputTax(r),
    }))
    .concat(paidEntries);
  const income = figure(
    "Betriebseinnahmen",
    "euer",
    "Alle Zahlungseingänge im Zeitraum (Zuflussprinzip), brutto inklusive Umsatzsteuer. Ob jeder Eingang steuerlich eine Betriebseinnahme ist, prüft die App nicht.",
    inflows.concat(vatMovements.filter((e) => cents(e.amount) > 0)),
  );
  const expenses = figure(
    "Betriebsausgaben",
    "euer",
    "Alle bezahlten Eingangsrechnungen im Zeitraum (Abflussprinzip), brutto inklusive Vorsteuer, dazu Umsatzsteuer-Zahlungen ans Finanzamt. Ob und in welcher Höhe du sie abziehen kannst, prüft die App nicht.",
    outflows.concat(vatMovements.filter((e) => cents(e.amount) < 0)),
  );
  const result = cents(income.amount) + cents(expenses.amount);
  const outputTax = figure(
    "Umsatzsteuer",
    "ust",
    db.financeSettings.taxBasis === "ist"
      ? "Umsatzsteuer aus den Kundenrechnungen, die du im Zeitraum bezahlt bekommen hast, weil du nach Zahlung versteuerst (Ist)."
      : "Umsatzsteuer aus deinen Kundenrechnungen, berechnet nach Leistungsdatum, weil du nach Leistung versteuerst (Soll).",
    outputEntries,
  );
  const inputTax = figure(
    "Vorsteuer",
    "ust",
    "Steuer deiner Eingangsrechnungen und erfassten Belege nach Rechnungsdatum, Anzahlungen nach Zahlung, wie die App sie vorschlägt oder du sie im Beleg festgelegt hast. Ob du sie abziehen darfst, prüft die App nicht.",
    inputEntries,
  );
  const vatPayable = cents(outputTax.amount) - cents(inputTax.amount);
  const balance = db.account.balance?.booked.amount ?? 0;
  const bankBalance = figure(
    "Kontostand",
    "liquiditaet",
    "Je Konto der neueste Stand, entweder von der Bank abgerufen oder von dir eingetragen. Er zeigt das Guthaben auf dem Konto, nicht dein Ergebnis.",
    [
      {
        kind: "balance",
        id: db.account.id,
        date: db.account.balance?.booked.date ?? "",
        label: `${db.connection.label} · Geschäftskonto`,
        amount: fixed(balance),
      },
    ],
  );
  const vatReserve = Math.max(vatPayable, 0);
  const percent = parseAmount(db.financeSettings.reservePercent) || 0;
  const byPercent =
    (db.financeSettings.reserveMode || (percent ? "percent" : "tariff")) === "percent";
  // What a profit in cents adds to the reserve, like the backend's two ways.
  const reserveFor = (profit: number) =>
    byPercent ? Math.max(0, Math.round((profit * percent) / 100)) : estimateIncomeTax(profit);
  const reserveLabel = byPercent ? `${percent} % vom Gewinn` : "Schätzung nach Tarif";
  const incomeReserve = reserveFor(result);
  const payablesFigure = figure(
    "Anstehende Zahlungen",
    "zahlungen",
    "Offene Restbeträge aus deinen Eingangsrechnungen und auszuzahlende Gutschriften, Stand heute.",
    payables,
  );
  // As in the backend: money recorded as moved through the bank that the
  // balance does not show yet. The demo's balance comes from the bank, so a
  // payment of its day counts; arrived but unassigned bookings are not matched.
  const since = db.account.balance?.booked.date ?? "";
  const moving = since
    ? db.payments.filter(
        (p) =>
          p.source === "manual" &&
          !p.bookingId &&
          !p.revokedAt &&
          (p.method || "noncash") === "noncash" &&
          p.date >= since,
      )
    : [];
  const transitEntry = (p: Payment) => ({
    kind: "payment",
    id: p.id,
    date: p.date,
    label: label(p),
    amount: fixed(Math.abs(cents(p.amount))),
    note: "von Hand erfasst, noch ohne Bankumsatz",
  });
  const inTransitOut = figure(
    "Bezahlt, noch nicht abgebucht",
    "liquiditaet",
    "Per Bank bezahlte Belege und von Hand erfasste Zahlungen, die dein Kontostand noch nicht zeigt.",
    moving.filter((p) => p.direction === "incoming").map(transitEntry),
  );
  const inTransitIn = figure(
    "Bezahlt, noch nicht gutgeschrieben",
    "liquiditaet",
    "Von Hand als per Bank bezahlt erfasste Rechnungen und Einnahmen, die dein Kontostand noch nicht zeigt.",
    [
      ...moving.filter((p) => p.direction === "outgoing").map(transitEntry),
      ...(since ? db.incomes : [])
        .filter(
          (x) =>
            !x.cancelledAt && !x.bookingId && (x.paidWith || "bank") === "bank" && x.date >= since,
        )
        .map((x) => ({
          kind: "income",
          id: x.id,
          date: x.date,
          label: `Einnahme ${x.partner}`,
          amount: x.gross,
          note: "per Bank, noch ohne Bankumsatz",
        })),
    ],
  );
  const available =
    balance -
    cents(inTransitOut.amount) -
    cents(payablesFigure.amount) -
    vatReserve -
    incomeReserve;
  // A rough stand-in for the backend's estimate: the reserve rate on the net of
  // open customer invoices less open supplier invoices, taken at 19 %.
  const openNet = (list: { amount: string }[]) =>
    list.reduce((sum, e) => sum + cents(e.amount), 0) / (db.company.smallBusiness ? 1 : 1.19);
  const pendingNet = Math.max(0, openNet(receivables) - openNet(payables));
  const pendingReserve = Math.max(0, reserveFor(result + pendingNet) - incomeReserve);
  // As in the backend: bank bookings of the period without invoice or treatment.
  const used = new Set(db.payments.filter((p) => !p.revokedAt).map((p) => p.bookingId));
  const treated = new Set(db.treatments.filter((t) => t.kind).map((t) => t.bookingId));
  const unassigned = db.bookings
    .filter((b) => !used.has(b.id) && !treated.has(b.id) && inRange(b.data.booking_date))
    .map((b) => ({
      kind: "booking",
      id: b.id,
      date: b.data.booking_date,
      label: b.data.counterparty_name || b.data.description || "Bankumsatz",
      amount: fixed(b.data.amount),
      note: "nicht zugeordnet",
    }));
  const issues = unassigned.length
    ? [
        {
          code: "unassigned_bookings",
          area: "zahlungen",
          message:
            "Bankumsätze ohne Rechnung oder Einordnung. Sie fehlen in den Zahlungen und in der EÜR.",
          entries: unassigned,
        },
      ]
    : [];
  return {
    from,
    to,
    today: day(),
    taxBasis: db.financeSettings.taxBasis,
    smallBusiness: db.company.smallBusiness,
    complete: issues.length === 0,
    inflows: figure(
      "Zahlungseingänge",
      "zahlungen",
      "Zahlungen auf deine Kundenrechnungen, nach Zahlungsdatum. Auszahlungen zu Gutschriften sind abgezogen.",
      inflows,
    ),
    outflows: figure(
      "Zahlungsausgänge",
      "zahlungen",
      "Zahlungen auf deine Eingangsrechnungen, nach Zahlungsdatum.",
      outflows,
    ),
    other: figure(
      "Sonstige Geldbewegungen",
      "zahlungen",
      "Bankumsätze ohne Rechnung, die du eingeordnet hast, z. B. Privatentnahmen, Umbuchungen oder Steuerzahlungen. Sie zählen nicht zu Einnahmen oder Ausgaben.",
      other,
    ),
    receivables: figure(
      "Offene Forderungen",
      "zahlungen",
      "Restbeträge aus deinen Kundenrechnungen, Stand heute. Teilzahlungen sind abgezogen.",
      receivables,
    ),
    payables: payablesFigure,
    inTransitOut,
    inTransitIn,
    pendingTax: figure(
      "Steuern auf offene Rechnungen",
      "liquiditaet",
      "Was die offenen Rechnungen dem Steuer-Topf hinzufügen, sobald sie bezahlt sind. Eine Schätzung nach deiner Rücklage, keine Steuerberechnung.",
      pendingReserve
        ? [
            {
              kind: "figure",
              id: "pendingReserve",
              label: `Rücklage Einkommensteuer: ${reserveLabel}`,
              amount: fixed(pendingReserve),
              note: "auf die offenen Rechnungen netto, offene Ausgaben abgezogen",
            },
          ]
        : [],
    ),
    income,
    expenses,
    result: figure(
      "Ergebnis",
      "euer",
      "",
      [
        { kind: "figure", id: "income", label: "Betriebseinnahmen", amount: income.amount },
        { kind: "figure", id: "expenses", label: "Betriebsausgaben", amount: expenses.amount },
      ],
      result,
    ),
    outputTax,
    outputTaxRates: [...rates.values()].map((r) => ({
      category: r.category,
      percent: r.percent,
      net: fixed(r.net),
      tax: fixed(r.tax),
    })),
    inputTax,
    vatPayable: figure(
      "Zahllast",
      "ust",
      "",
      [
        { kind: "figure", id: "outputTax", label: "Umsatzsteuer", amount: outputTax.amount },
        {
          kind: "figure",
          id: "inputTax",
          label: "Vorsteuer",
          amount: fixed(-cents(inputTax.amount)),
        },
      ],
      vatPayable,
    ),
    bankBalance,
    // The demo brings no module that keeps cash, like the program without one.
    cashBalance: {
      ...figure(
        "Bargeld in der Kasse",
        "liquiditaet",
        "Je Kasse der zuletzt gemeldete Bestand.",
        [],
      ),
      available: false,
    },
    vatReserve: figure(
      "Offene Umsatzsteuer",
      "liquiditaet",
      "Umsatzsteuer, die noch ans Finanzamt geht. In der Demo: die Zahllast des Zeitraums.",
      [{ kind: "figure", id: "vatPayable", label: "Zahllast", amount: fixed(vatPayable) }],
      vatReserve,
    ),
    incomeTaxReserve: figure(
      "Rücklage Einkommensteuer",
      "liquiditaet",
      "",
      [
        {
          kind: "figure",
          id: "incomeTax",
          label: `Einkommensteuer ${day().slice(0, 4)}: ${reserveLabel}`,
          amount: fixed(incomeReserve),
          note: `Gewinn ${fixed(result).replace(".", ",")} €`,
        },
      ],
      incomeReserve,
    ),
    // The demo sets nothing aside for the Gewerbesteuer.
    tradeTaxReserve: {
      ...figure("Rücklage Gewerbesteuer", "liquiditaet", "", []),
      available: false,
    },
    available: figure(
      "Frei verfügbar",
      "liquiditaet",
      "Kontostand abzüglich bezahlter, noch nicht abgebuchter Beträge, anstehender Zahlungen, offener Umsatzsteuer und Rücklage. Offene Forderungen zählen nicht mit, weil das Geld noch nicht da ist.",
      [
        { kind: "figure", id: "bankBalance", label: "Kontostand", amount: fixed(balance) },
        {
          kind: "figure",
          id: "inTransitOut",
          label: "Bezahlt, noch nicht abgebucht",
          amount: fixed(-cents(inTransitOut.amount)),
        },
        {
          kind: "figure",
          id: "payables",
          label: "Anstehende Zahlungen",
          amount: fixed(-cents(payablesFigure.amount)),
        },
        {
          kind: "figure",
          id: "vatReserve",
          label: "Offene Umsatzsteuer",
          amount: fixed(-vatReserve),
        },
        {
          kind: "figure",
          id: "incomeTaxReserve",
          label: "Rücklage Einkommensteuer",
          amount: fixed(-incomeReserve),
        },
      ],
      available,
    ),
    notCovered: [
      "Die 10-Tage-Regel und nur zum Teil abziehbare Ausgaben wie Bewirtung: Beides berücksichtigt die EÜR unter „Steuern“",
      "Die Rücklage für die Einkommensteuer ist eine Schätzung: Kinderfreibeträge, außergewöhnliche Belastungen, Lohnersatzleistungen und andere Besonderheiten kennt sie nicht",
    ],
    // The demo knows the running year only.
    taxYears: [
      {
        year: Number(day().slice(0, 4)),
        running: true,
        profit: fixed(result),
        incomeTax: fixed(incomeReserve),
        incomeTaxPaid: "0.00",
        incomeTaxReserve: fixed(incomeReserve),
        incomeTaxSettled: false,
        tradeTax: false,
        tradeTaxAmount: "0.00",
        tradeTaxPaid: "0.00",
        tradeTaxReserve: "0.00",
        tradeTaxSettled: false,
      },
    ],
    notes: [],
    issues,
  };
}

// A stand-in for the backend's estimate with the tariff of 2026 (§ 32a EStG):
// what a profit in cents adds to Einkommensteuer, Solidaritätszuschlag and
// Kirchensteuer, with the details from the settings.
function estimateIncomeTax(profitCents: number): number {
  const f = db.financeSettings;
  const joint = !!f.jointAssessment;
  const tariff = (x: number) => {
    if (x <= 12348) return 0;
    if (x <= 17799) return Math.floor((914.51 * ((x - 12348) / 1e4) + 1400) * ((x - 12348) / 1e4));
    if (x <= 69878)
      return Math.floor((173.1 * ((x - 17799) / 1e4) + 2397) * ((x - 17799) / 1e4) + 1034.87);
    return Math.floor(x <= 277825 ? 0.42 * x - 11135.63 : 0.45 * x - 19470.38);
  };
  const tax = (income: number) => {
    const taxable = Math.max(0, Math.floor(income - (parseAmount(f.taxDeductions ?? "") || 0)));
    return joint ? 2 * tariff(Math.floor(taxable / 2)) : tariff(taxable);
  };
  const soli = (t: number) => {
    const free = joint ? 40700 : 20350;
    return t <= free ? 0 : Math.min(t * 0.055, (t - free) * 0.119);
  };
  const other = parseAmount(f.otherIncome ?? "") || 0;
  const withProfit = tax(other + profitCents / 100);
  const without = tax(other);
  if (withProfit <= without) return 0;
  const church = ((withProfit - without) * (Number(f.churchTax) || 0)) / 100;
  return Math.round((withProfit - without + soli(withProfit) - soli(without) + church) * 100);
}

// Like the backend: each month is the regular report for that month.
function financeYear(year: number): FinanceYear {
  const today = day();
  const months = Array.from({ length: 12 }, (_, i) => {
    const from = `${year}-${String(i + 1).padStart(2, "0")}-01`;
    const to = `${year}-${String(i + 1).padStart(2, "0")}-${new Date(year, i + 1, 0).getDate()}`;
    if (from > today)
      return {
        month: i + 1,
        from,
        to,
        income: "0.00",
        expenses: "0.00",
        vat: "0.00",
        result: "0.00",
        incomplete: false,
        future: true,
      };
    const r = financeReport(from, to);
    const vat = (r.expenses.entries ?? [])
      .filter((e) => e.kind === "vat")
      .reduce((sum, e) => sum + Math.abs(cents(e.amount)), 0);
    return {
      month: i + 1,
      from,
      to,
      income: r.income.amount,
      expenses: fixed(Math.abs(cents(r.expenses.amount))),
      vat: fixed(vat),
      result: r.result.amount,
      incomplete: r.income.incomplete || r.expenses.incomplete,
      future: false,
    };
  });
  return { year, today, months };
}

const datevCharts: Record<string, typeof seed.datevSettings.accounts> = {
  SKR03: seed.datevSettings.accounts,
  SKR04: {
    revenue: {
      standard19: "4400",
      reduced7: "4300",
      zeroRated: "4290",
      exempt: "4100",
      export: "4120",
      intraCommunity: "4125",
      reverseCharge: "4337",
      reverseChargeEU: "4336",
      outOfScope: "4338",
      smallBusiness: "4184",
      margin: "4138",
    },
    expense: "6850",
    bank: "1800",
    cashReceived: "",
    cashPaid: "",
    offset: "",
    debtor: "10000",
    creditor: "70000",
  },
};

function datevAccounts(chart: string, length: number) {
  const base = datevCharts[chart];
  if (!base) throw new Error("Wähle SKR03 oder SKR04.");
  if (length < 4 || length > 8)
    throw new Error("Die Sachkontenlänge muss zwischen 4 und 8 liegen.");
  const pad = (s: string) => s.padEnd(length, "0");
  const revenue = Object.fromEntries(
    Object.entries(base.revenue).map(([k, v]) => [k, pad(v)]),
  ) as unknown as typeof base.revenue;
  return {
    revenue,
    expense: pad(base.expense),
    bank: pad(base.bank),
    cashReceived: "",
    cashPaid: "",
    offset: "",
    debtor: "1" + "0".repeat(length),
    creditor: "7" + "0".repeat(length),
  };
}

/** Account totals of the demo export. Unlike the app, it books every invoice at 19 %. */
function datevTotals(
  invoices: typeof db.invoices,
  received: typeof db.received,
  settings: typeof db.datevSettings,
) {
  const a = settings.accounts;
  const taxAccounts = settings.chart === "SKR04" ? ["3806", "1406"] : ["1776", "1576"];
  const [outputTax, inputTax] = taxAccounts.map((v) => v.padEnd(settings.accountLength, "0"));
  const lines = new Map<
    string,
    { account: string; label: string; kind: string; d: number; c: number }
  >();
  const post = (account: string, label: string, kind: string, side: "S" | "H", amount: number) => {
    const line = lines.get(account) ?? { account, label, kind, d: 0, c: 0 };
    if (side === "S") line.d += amount;
    else line.c += amount;
    lines.set(account, line);
  };
  for (const d of invoices) {
    const t = calculate(d).totals;
    const [gross, tax] = [cents(t.gross), cents(t.tax)];
    const [side, other] = d.kind === "credit-note" ? (["H", "S"] as const) : (["S", "H"] as const);
    post(a.debtor, "Kunden (Debitoren)", "debtor", side, gross);
    post(a.revenue.standard19, "Erlöse 19 % USt", "ledger", other, gross - tax);
    if (tax) post(outputTax, "Umsatzsteuer 19 %", "tax", other, tax);
  }
  for (const r of received) {
    const [gross, tax] = [
      cents(r.inspection.totals.gross || "0"),
      cents(r.inspection.totals.tax || "0"),
    ];
    post(a.creditor, "Lieferanten (Kreditoren)", "creditor", "H", gross);
    post(a.expense, "Aufwand ohne Kategorie", "ledger", "S", gross - tax);
    if (tax) post(inputTax, "Vorsteuer 19 %", "tax", "S", tax);
  }
  const person = (kind: string) => (kind === "debtor" || kind === "creditor" ? 1 : 0);
  const accounts = [...lines.values()]
    .sort((x, y) => person(x.kind) - person(y.kind) || x.account.localeCompare(y.account))
    .map((l) => ({
      account: l.account,
      label: l.label,
      kind: l.kind,
      count: person(l.kind),
      debit: fixed(l.d),
      credit: fixed(l.c),
      balance: fixed(Math.abs(l.d - l.c)),
      side: l.d > l.c ? "S" : l.d < l.c ? "H" : "",
    }));
  const sum = (f: "d" | "c") => fixed([...lines.values()].reduce((n, l) => n + l[f], 0));
  return { accounts, debit: sum("d"), credit: sum("c"), notes: [] };
}

function datevPreview(from: string, to: string) {
  const inRange = (date: string) => date >= from && date <= to;
  const invoices = db.invoices.filter((d) => d.status !== "draft" && inRange(d.issueDate));
  const received = db.received.filter(
    (r) => r.status === "active" && r.inspection.issueDate && inRange(r.inspection.issueDate),
  );
  const inPeriod = db.payments.filter((p) => !p.revokedAt && inRange(p.date));
  const settings = clone(db.datevSettings);
  // Cash goes to the cash account of its direction, or stays out with a note.
  const cashOut = inPeriod.filter((p) => {
    if (!methodOf(p).cash) return false;
    const received = (p.direction === "outgoing") === Number(p.amount) > 0;
    return !(received ? settings.accounts.cashReceived : settings.accounts.cashPaid);
  });
  const cashIn = inPeriod.filter((p) => methodOf(p).cash && !cashOut.includes(p));
  const offsetEntry = (p: Payment) => ({ ...cashEntry(p), note: "manuell erfasst, verrechnet" });
  // Offsets moved no money: their own account, or no booking with a note.
  const offsets = inPeriod.filter((p) => methodOf(p).offset);
  const payments =
    inPeriod.length - cashOut.length - (settings.accounts.offset ? 0 : offsets.length);
  const cashEntry = (p: Payment) => ({
    kind: "payment",
    id: p.id,
    date: p.date,
    label: `Zahlung zu ${partyOf(p.direction, p.invoiceId).number}`,
    amount: p.amount,
    note: "manuell erfasst, bar",
  });
  const cashIssues = settings.includePayments
    ? [
        ...(cashOut.length
          ? [
              {
                code: "payment_cash",
                severity: "review",
                message:
                  "Bar bezahlte Rechnungen und bare Einnahmen stehen ohne Zahlungsbuchung im Export, weil das Geld nicht über das Bankkonto lief. Deine Kanzlei bucht sie aus den Kassenaufzeichnungen oder auf Privat. Soll der Export sie buchen, trage mit deiner Kanzlei ein Gegenkonto für Barzahlungen ein.",
                entries: cashOut.map(cashEntry),
              },
            ]
          : []),
        ...(cashIn.length
          ? [
              {
                code: "payment_cash_account",
                severity: "review",
                message:
                  "Barzahlungen sind gegen das Gegenkonto für bar erhaltene oder bar geleistete Zahlungen aus deinen Einstellungen gebucht, nicht gegen das Bankkonto. Ob das Konto passt und ob die Kanzlei sie nicht schon aus den Kassenaufzeichnungen bucht, klärst du mit ihr.",
                entries: cashIn.map(cashEntry),
              },
            ]
          : []),
        ...(offsets.length
          ? [
              settings.accounts.offset
                ? {
                    code: "payment_offset_account",
                    severity: "review",
                    message:
                      "Verrechnete Zahlungen sind gegen das Gegenkonto für verrechnete Zahlungen aus deinen Einstellungen gebucht, nicht gegen das Bankkonto. Ob das Konto passt und ob die Kanzlei die Verrechnung nicht schon selbst bucht, klärst du mit ihr.",
                    entries: offsets.map(offsetEntry),
                  }
                : {
                    code: "payment_offset",
                    severity: "review",
                    message:
                      "Verrechnete Zahlungen stehen ohne Zahlungsbuchung im Export, weil kein Geld geflossen ist: Der Betrag wurde mit einer Gegenforderung oder einer Gegenleistung ausgeglichen. Deine Kanzlei bucht die Verrechnung. Soll der Export sie buchen, trage mit deiner Kanzlei ein Gegenkonto für verrechnete Zahlungen ein.",
                    entries: offsets.map(offsetEntry),
                  },
            ]
          : []),
      ]
    : [];
  const issues =
    settings.consultantNumber && settings.clientNumber
      ? cashIssues
      : [
          {
            code: "numbers",
            severity: "blocking",
            message:
              "Trag deine Berater- und Mandantennummer ein. Beide bekommst du von deiner Steuerkanzlei.",
            entries: [],
          },
        ];
  return {
    from,
    to,
    fiscalYearStart: `${from.slice(0, 4)}-${String(settings.fiscalYearStartMonth).padStart(2, "0")}-01`,
    ready: !issues.some((i) => i.severity === "blocking"),
    bookings: invoices.length + received.length + (settings.includePayments ? payments : 0),
    invoices: invoices.filter((d) => d.kind !== "credit-note").length,
    creditNotes: invoices.filter((d) => d.kind === "credit-note").length,
    received: received.length,
    payments: settings.includePayments ? payments : 0,
    documents: settings.includeDocuments ? invoices.length + received.length : 0,
    newAccounts: 0,
    issues,
    totals: datevTotals(invoices, received, settings),
    notCovered: [
      "Anlagevermögen und Abschreibungen",
      "Lohnbuchhaltung",
      "Bankumsätze ohne Rechnung",
    ],
    settings,
  };
}

// ---- Received invoices ----------------------------------------------------

function receivedID(filename: string, encoded: string) {
  let hash = 0;
  for (let i = 0; i < encoded.length; i += 7) hash = (hash * 31 + encoded.charCodeAt(i)) | 0;
  return `rcv-${filename.length}-${(hash >>> 0).toString(16)}`;
}

/** Whether the Vorsteuer of a receipt follows its payments instead of its date. */
function countsOnPayment(r: ReceivedInvoice) {
  const status = r.inspection.inputTax;
  return status?.choice ? status.choice.mode === "payment" : !!status?.onPayment;
}

/** The Vorsteuer of a receipt in the figures: the user's decision, or else the app's suggestion. */
function countedInputTax(r: ReceivedInvoice) {
  const status = r.inspection.inputTax;
  if (status?.choice?.mode === "amount") return status.choice.amount ?? "0.00";
  if (status?.choice) return r.inspection.totals.tax;
  return status?.tax ?? r.inspection.totals.tax;
}

function kindOf(filename: string) {
  return /\.pdf$/i.test(filename) ? "pdf" : "xml";
}

// ---- Mail -----------------------------------------------------------------

function mailDraft(documentType: string, id: string, level?: number) {
  const account = db.mail.account;
  const templates: Record<string, { subject: string; body: string }> = {
    invoice: {
      subject: "Rechnung {Rechnungsnummer} von {Firma}",
      body: "Guten Tag,\n\nanbei erhalten Sie unsere Rechnung {Rechnungsnummer} über {Betrag}.\nSie ist am {Fälligkeit} fällig.\n\nBei Fragen antworten Sie einfach auf diese E-Mail.\n\nMit freundlichen Grüßen\n{Firma}",
    },
    quote: {
      subject: "Angebot {Angebotsnummer} von {Firma}",
      body: "Guten Tag,\n\nanbei erhalten Sie unser Angebot {Angebotsnummer} über {Betrag}.\nDas Angebot gilt bis {Gültig bis}.\n\nBei Fragen antworten Sie einfach auf diese E-Mail.\n\nMit freundlichen Grüßen\n{Firma}",
    },
  };
  let customer: Customer, values: Record<string, string>, filename: string, docTitle: string;
  let template = {
    ...(templates[documentType] ?? templates.invoice),
    ...(db.mail.templates?.[documentType] ?? {}),
  };
  if (documentType === "quote") {
    const q = find(db.quotes, id, "Angebot");
    customer = q.document.customer;
    values = {
      Angebotsnummer: q.number,
      Betrag: money(cents(calculate(q.document).totals.gross)) + " €",
      "Gültig bis": germanDate(q.validUntil),
      Kunde: customer.name,
      Firma: db.company.name,
    };
    filename = `${q.number}.pdf`;
    docTitle = `Angebot ${q.number}`;
  } else if (documentType === "reminder") {
    const d = find(db.invoices, id, "Rechnung");
    const p = proposal(id);
    const texts = reminderTexts({ ...p, level: level || p.level });
    customer = d.customer;
    template = { subject: texts.subject, body: texts.text };
    values = {};
    filename = `${d.number}-mahnung.pdf`;
    docTitle = `${p.title} zu ${d.number}`;
  } else {
    const d = find(db.invoices, id, "Rechnung");
    customer = d.customer;
    values = {
      Rechnungsnummer: d.number,
      Betrag: money(cents(calculate(d).totals.gross)) + " €",
      Fälligkeit: germanDate(d.dueDate),
      Kunde: customer.name,
      Firma: db.company.name,
    };
    filename = `${d.number}.pdf`;
    docTitle = `${title(d.kind)} ${d.number}`;
  }
  const attachment = { filename, contentType: "application/pdf", size: 48_000 };
  return {
    customer,
    attachment,
    title: docTitle,
    subject: fillTemplate(template.subject, values),
    body: fillTemplate(template.body, values),
    from: account.fromAddress
      ? `${account.fromName || db.company.name} <${account.fromAddress}>`
      : "",
    replyTo: account.replyTo,
    bccSelf: account.bccSelf,
    configured: Boolean(account.host && account.fromAddress),
    hasPassword: db.mail.hasPassword,
    log: db.mailLog.filter((entry) => entry.documentId === id),
  };
}

let recurring: RecurringInvoice[] = [];
const newRecurringID = () => `rec-${Date.now()}`;
const stored = (id?: string) => recurring.find((item) => item.id === id);
const recurringMonths: Record<string, number> = {
  monthly: 1,
  "every-2-months": 2,
  quarterly: 3,
  "half-yearly": 6,
  yearly: 12,
};
const recurringDays: Record<string, number> = {
  weekly: 7,
  "every-2-weeks": 14,
  "every-4-weeks": 28,
};
function addMonths(date: string, months: number) {
  const [year, month, dayOfMonth] = date.split("-").map(Number);
  const last = new Date(Date.UTC(year, month + months, 0)).getUTCDate();
  return new Date(Date.UTC(year, month - 1 + months, Math.min(dayOfMonth, last)))
    .toISOString()
    .slice(0, 10);
}
function withRecurringPeriod(r: RecurringInvoice) {
  const days = recurringDays[r.interval];
  const end = new Date(
    days
      ? new Date(`${r.periodStart}T00:00:00Z`).getTime() + days * 86_400_000
      : addMonths(r.periodStart, recurringMonths[r.interval] ?? 1) + "T00:00:00Z",
  );
  end.setUTCDate(end.getUTCDate() - 1);
  r.periodEnd = end.toISOString().slice(0, 10);
  return r;
}
const mailHint = () => desktopOnly("der Versand über dein eigenes E-Mail-Postfach (SMTP)");
const shopHint = () => desktopOnly("die Anbindung deines Online-Shops");

// ---- Service table --------------------------------------------------------

type Handler = (...args: any[]) => unknown;

const handlers: Record<string, Handler> = {
  ...migrationHandlers,
  // InvoiceService: master data and invoices
  "InvoiceService.Bootstrap": () => ({
    settings: clone(db.settings),
    company: clone(db.company),
    ...lists(),
    draft: newDraft(),
  }),
  "InvoiceService.ApplicationLists": lists,
  "WindowService.SetUnsavedChanges": () => undefined,
  // The demo is the app without editions, so it has no modules either.
  "EditionService.Editions": editions,
  "EditionService.DroppedFile": droppedFile,
  "InvoiceService.CallModule": callModule,
  "InvoiceService.CompleteSetup": (c: Company) => (db.company = { ...c, setupCompleted: true }),
  "InvoiceService.SaveCompany": (c: Company) => {
    if (!c.name.trim()) throw new Error("Der Name deines Unternehmens fehlt. Trag ihn ein.");
    return (db.company = c);
  },
  "InvoiceService.ValidateCompanyStep": (c: Company, step: string) => {
    const issues =
      validate({ ...seed.blankDraft(), customer: { ...seed.customers[0] } }, c).issues ?? [];
    // Like the app: missing details can wait, only what is filled in is checked.
    const filled: Record<string, string> =
      step === "tax"
        ? { "company.taxNumber": c.taxNumber, "company.vatId": c.vatId }
        : { "company.iban": c.iban, "company.bic": c.bic };
    return issues.filter((i) => Boolean(filled[i.field ?? ""]?.trim()));
  },
  "InvoiceService.SaveAppSettings": (v) => (db.settings = { ...v, automaticUpdates: false }),
  "InvoiceService.SaveSettings": (v, company: Company | null) => {
    db.settings = { ...v, automaticUpdates: false };
    if (company) db.company = company;
    return { settings: db.settings, company: db.company };
  },
  "InvoiceService.PrepareCompanyLogo": async (encoded: string) => {
    const image = new Image();
    image.src = `data:image/*;base64,${encoded}`;
    await image.decode();
    const scale = Math.min(1, 900 / image.naturalWidth, 360 / image.naturalHeight);
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(image.naturalWidth * scale);
    canvas.height = Math.round(image.naturalHeight * scale);
    canvas.getContext("2d")!.drawImage(image, 0, 0, canvas.width, canvas.height);
    const logo = canvas.toDataURL("image/png").split(",")[1];
    return { logo, width: canvas.width, height: canvas.height, warning: "" };
  },
  "InvoiceService.SaveCustomer": (c: Customer) => {
    if (!c.name.trim()) throw new Error("Der Name des Kunden fehlt. Trag ihn ein.");
    const stored = { ...c, updatedAt: now() };
    if (!stored.id) {
      stored.id = newID("cus");
      stored.createdAt = stored.updatedAt;
      db.customers.push(stored);
    } else db.customers = db.customers.map((x) => (x.id === stored.id ? stored : x));
    db.customers.sort((a, b) => a.name.localeCompare(b.name, "de"));
    return stored;
  },
  "InvoiceService.DeleteCustomer": (id: string) => {
    if (db.invoices.some((d) => d.customerId === id && d.status !== "draft"))
      throw new Error(
        "Dieser Kunde hat ausgestellte Rechnungen. Du kannst ihn deshalb nicht löschen.",
      );
    db.customers = db.customers.filter((c) => c.id !== id);
  },
  // The demo brings no modules, so nothing refers to a record.
  "InvoiceService.UsedBy": () => [],
  "InvoiceService.SaveProduct": (p: Product) => {
    if (!p.name.trim()) throw new Error("Die Bezeichnung des Artikels fehlt. Trag sie ein.");
    const stored = { ...p, updatedAt: now() };
    if (!stored.id) {
      stored.id = newID("prd");
      stored.createdAt = stored.updatedAt;
      db.products.push(stored);
    } else db.products = db.products.map((x) => (x.id === stored.id ? stored : x));
    return stored;
  },
  "InvoiceService.DeleteProduct": (id: string) => {
    db.products = db.products.filter((p) => p.id !== id);
  },
  "InvoiceService.PreviewInvoice": (d: InvoiceDraft) => invoiceView(withNumber(d)),
  "InvoiceService.ValidateInvoice": (d: InvoiceDraft) => invoiceView(withNumber(d)),
  "InvoiceService.InvoiceDocumentHTML": (d: InvoiceDraft) => {
    const stored = d.id ? db.invoices.find((x) => x.id === d.id) : undefined;
    if (stored && stored.status !== "draft")
      return documentHTML(stored, stored.issuerSnapshot ?? db.company);
    return documentHTML(withNumber(d), db.company);
  },
  "InvoiceService.InvoicePreviewFonts": () => previewFonts(),
  // The demo typesets no PDF: an issued invoice shows as HTML.
  "InvoiceService.IssuedInvoicePDF": () => "",
  "InvoiceService.DesignExample": (company: Company, own: boolean) =>
    designExample(company, own, newDraft()),
  "InvoiceService.SaveInvoice": (d: InvoiceDraft) => invoiceView(storeDraft(withNumber(d))),
  "InvoiceService.IssueInvoice": issue,
  "InvoiceService.OpenInvoice": (id: string) => {
    const d = clone(find(db.invoices, id, "Rechnung"));
    if (d.status === "draft") return invoiceView(withNumber(d));
    // Like the app, an invoice paid in full is "paid", as the list says too.
    if (d.status === "issued" && balanceOf("outgoing", d.id).state === "bezahlt") d.status = "paid";
    return invoiceView(d);
  },
  "InvoiceService.DeleteDraft": (id: string) => {
    const d = find(db.invoices, id, "Rechnung");
    if (d.status !== "draft")
      throw new Error("Diese Rechnung ist ausgestellt. Du kannst sie nicht mehr löschen.");
    db.invoices = db.invoices.filter((x) => x.id !== id);
    // Like the app: deleting the invoice of a quote gives the quote back.
    for (const q of db.quotes)
      if (q.status === "converted" && q.invoiceId === id)
        Object.assign(q, { status: "accepted", invoiceId: "", convertedAt: "" });
  },
  "InvoiceService.CreateCorrectionDraft": (id: string) => {
    const d = creditFor(find(db.invoices, id, "Rechnung"), "");
    d.notes = `Rechnungskorrektur zu Rechnung ${d.precedingInvoiceNumber} vom ${d.precedingInvoiceDate}.`;
    return invoiceView(storeDraft(withNumber(d)));
  },
  // Like the app: the draft for what "Stornieren oder korrigieren" was chosen for.
  "InvoiceService.CorrectInvoice": (id: string, purpose: string, ground: string) => {
    const source = find(db.invoices, id, "Rechnung");
    const reference = `Rechnung ${source.number} vom ${germanDay(source.issueDate)}`;
    if (purpose === "cancel" || purpose === "reduce") {
      const d = creditFor(source, purpose);
      if (purpose === "reduce") {
        d.correctionGround = ground || "discount";
        d.notes = `Rechnungskorrektur zu ${reference}: ${groundLabel(d.correctionGround)}.`;
      } else d.notes = `Storno der ${reference}.`;
      const b = balanceOf("outgoing", source.id);
      const paid = cents(b.paid);
      const open = cents(b.remaining);
      d.paymentTerms =
        paid > 0 && open > 0
          ? `Wird mit dem offenen Betrag der Rechnung ${source.number} verrechnet, der Rest wird erstattet.`
          : paid > 0
            ? "Der Betrag wird erstattet."
            : `Wird mit Rechnung ${source.number} verrechnet.`;
      return invoiceView(storeDraft(withNumber(d)));
    }
    const d = followingInvoice(source);
    if (purpose === "charge") {
      d.correctionPurpose = "charge";
      const first = source.lines?.[0];
      d.lines = [
        {
          ...(first ?? {}),
          id: newID("line"),
          productId: "",
          name: "",
          description: "",
          quantity: "1",
          unit: "C62",
          unitPrice: "0",
        } as NonNullable<InvoiceDraft["lines"]>[number],
      ];
      d.adjustments = [];
      d.notes = `Nachberechnung zu ${reference}.`;
    } else if (purpose === "replace") {
      d.replacesInvoiceId = source.id;
      d.notes = `Ersetzt ${reference}.${source.notes ? "\n" + source.notes : ""}`;
    } else throw new Error("Wähle, was mit der Rechnung passieren soll.");
    return invoiceView(storeDraft(withNumber(d)));
  },
  // The demo knows the advance invoices of a customer and what was paid on them.
  "InvoiceService.RemainderAdvances": (id: string) => {
    const first = find(db.invoices, id, "Rechnung");
    const taken = new Set(
      db.invoices.flatMap((d) => (d.finalBilling?.advances ?? []).map((a) => a.invoiceId)),
    );
    return db.invoices
      .filter(
        (d) =>
          d.status !== "draft" &&
          d.advancePayment &&
          !taken.has(d.id) &&
          d.customerId === first.customerId,
      )
      .sort((a, b) => Number(b.id === id) - Number(a.id === id))
      .map(remainderOption);
  },
  "InvoiceService.RemainderDraft": (
    ids: string[],
    totals: { category: string; rate: string; net: string }[],
  ) => {
    const first = find(db.invoices, ids[0], "Rechnung");
    const d = clone(first);
    // Like the core: what is left after the advances received their part.
    const lines = remainderLines(ids, totals);
    // Like the core: the day the advances recorded as supplied, the latest.
    const supplied = ids
      .map((id) => find(db.invoices, id, "Rechnung").suppliedOn ?? "")
      .reduce((a, b) => (b > a ? b : a), "");
    Object.assign(d, {
      id: "",
      number: "",
      automaticNumber: true,
      kind: "invoice",
      status: "draft",
      issueDate: day(),
      deliveryDate: supplied || first.deliveryDate,
      advancePayment: false,
      suppliedOn: "",
      paymentReference: "",
      issuerSnapshot: null,
      issuedAt: "",
      paidAt: "",
      lines,
      finalBilling: {
        mode: "remainder",
        advances: ids.map((id) => {
          const advance = find(db.invoices, id, "Rechnung");
          return { invoiceId: id, number: advance.number, issueDate: advance.issueDate };
        }),
      },
    });
    // Advances of one accepted quote: the remainder is that quote's invoice.
    const quote = db.quotes.find((q) => q.id === first.quoteId && q.status === "accepted");
    const same = ids.every((id) => find(db.invoices, id, "Rechnung").quoteId === first.quoteId);
    if (quote && same) {
      Object.assign(d, {
        quoteId: quote.id,
        quoteNumber: quote.number,
        notes: `Gemäß Angebot ${quote.number} vom ${germanDate(quote.document.issueDate)}.`,
      });
      const stored = storeDraft(withNumber(d));
      Object.assign(quote, { status: "converted", invoiceId: stored.id, convertedAt: now() });
      return invoiceView(stored);
    }
    delete d.quoteId;
    delete d.quoteNumber;
    return invoiceView(storeDraft(withNumber(d)));
  },
  "InvoiceService.InvoiceNumberOptions": (d: InvoiceDraft) => {
    const last = [...db.invoices]
      .filter((x) => x.status !== "draft")
      .sort((a, b) => b.number.localeCompare(a.number))[0];
    return {
      options: [
        {
          value: "",
          kind: "standard",
          label: "Standard",
          series: "RE-{JJJJ}-{NNNN}",
          pattern: "RE-JJJJ-NNNN",
          next: nextNumber(d.issueDate),
          ...(last ? { last: { number: last.number, issueDate: last.issueDate } } : {}),
        },
      ],
      selected: d.automaticNumber === false && d.number ? "manual" : "",
      customerId: d.customerId,
      customerName: d.customer.name,
      customerSeries: "",
    };
  },
  "InvoiceService.CheckInvoiceNumber": checkNumber,
  "InvoiceService.StartNumberSeries": () => {
    throw desktopOnly("das Anlegen eigener Nummernkreise");
  },
  "InvoiceService.InvoiceNumberSettings": () => ({
    series: "RE-{JJJJ}-{NNNN}",
    pattern: "RE-JJJJ-NNNN",
    next: nextNumber(day()),
    nextValue: db.counters.invoice + 1,
    minValue: db.counters.invoice + 1,
    customers: [],
  }),
  "InvoiceService.PreviewNumberSeries": () => {
    throw desktopOnly("ein eigenes Format für Rechnungsnummern");
  },
  "InvoiceService.SaveInvoiceNumberSettings": () => {
    throw desktopOnly("ein eigenes Format für Rechnungsnummern");
  },
  "InvoiceService.RemoveCustomerNumberSeries": () => {
    throw desktopOnly("eigene Nummernkreise für Kunden");
  },
  "InvoiceService.MarkInvoiceSent": (id: string, sent: boolean) => {
    const d = find(db.invoices, id, "Rechnung");
    if (d.status === "draft")
      throw new Error("Nur ausgestellte Rechnungen kannst du als verschickt markieren.");
    if (sent) d.markedSentAt = now();
    else delete d.markedSentAt;
  },
  "InvoiceService.SetInvoiceSupplied": (id: string, on: string) => {
    const d = find(db.invoices, id, "Rechnung");
    if (d.status === "draft" || !d.advancePayment)
      throw new Error(
        "Wann die Leistung ausgeführt ist, trägst du nur bei ausgestellten Anzahlungsrechnungen ein.",
      );
    d.suppliedOn = on;
    d.suppliedRecordedAt = on ? now() : "";
  },
  "InvoiceService.SetPurchasePrices": (
    id: string,
    prices: Record<
      string,
      { price: string; source?: { kind: string; id: string; label?: string } | null }
    >,
  ) => {
    const d = find(db.invoices, id, "Rechnung");
    if (d.status === "draft")
      throw new Error("Einkaufspreise eines Entwurfs trägst du in den Positionen ein.");
    for (const line of d.lines ?? []) {
      const next = prices[line.id];
      if (!next) continue;
      line.purchasePrice = next.price.replace(",", ".") || undefined;
      if (next.source?.kind && next.source.id) line.purchaseLink = next.source;
      else delete line.purchaseLink;
    }
  },
  // Receipts a purchase price can come from, with the invoices using them.
  "InvoiceService.PurchaseDocuments": () => {
    const uses: Record<string, string[]> = {};
    for (const d of db.invoices)
      for (const line of d.lines ?? [])
        if (line.purchaseLink)
          (uses[`${line.purchaseLink.kind}:${line.purchaseLink.id}`] ??= []).push(
            d.status === "draft" ? "Entwurf" : d.number,
          );
    // The demo records no receipts; two sample purchases show how linking works.
    return [
      ["demo-ankauf-2", "B-2026-0012", "Ankauf von Privat · Jana Weber", "2026-10-28", "3800.00"],
      ["demo-ankauf-1", "B-2026-0009", "Ankauf von Privat · Tom Schulz", "2026-10-14", "950.00"],
    ].map(([id, number, partner, date, gross]) => ({
      link: { kind: "expense", id, label: `Beleg ${number} · ${partner}` },
      number,
      partner,
      date,
      gross,
      usedBy: uses[`expense:${id}`] ?? [],
    }));
  },
  "InvoiceService.InvoiceDeletionCheck": deletionCheck,
  "InvoiceService.DeleteIssuedInvoice": (id: string, reason: string) => {
    const check = deletionCheck(id);
    if (!check.allowed)
      throw new Error(
        `Die Rechnung kann nicht gelöscht werden. ${check.blockers.join(" ")} Storniere sie stattdessen mit einer Korrekturgutschrift.`,
      );
    if (!reason.trim()) throw new Error("Gib an, warum du die Rechnung löschst.");
    const d = find(db.invoices, id, "Rechnung");
    const entry: DeletedInvoice = {
      id,
      number: d.number,
      kind: d.kind,
      customerName: d.customer.name,
      issueDate: d.issueDate,
      issuedAt: d.issuedAt,
      gross: calculate(d).totals.gross,
      currency: d.currency,
      reason: reason.trim(),
      deletedAt: now(),
    };
    db.deleted.unshift({ entry, draft: clone(d) });
    db.invoices = db.invoices.filter((x) => x.id !== id);
    for (const quote of db.quotes)
      if (quote.invoiceId === id)
        Object.assign(quote, { status: "accepted", invoiceId: "", convertedAt: "" });
    return { invoice: clone(entry), removedFiles: [], keptFiles: [] };
  },
  "InvoiceService.DeletedInvoices": () => db.deleted.map((x) => clone(x.entry)),
  "InvoiceService.DeletedInvoiceHTML": (id: string) => {
    const source = db.deleted.find((x) => x.entry.id === id);
    if (!source) throw new Error("Die gelöschte Rechnung wurde nicht gefunden.");
    return documentHTML(source.draft, source.draft.issuerSnapshot ?? db.company);
  },
  "InvoiceService.DraftFromDeletedInvoice": draftFromDeleted,
  "InvoiceService.SetPaid": (id: string, paid: boolean) => {
    const balance = balanceOf("outgoing", id);
    if (paid && cents(balance.remaining) > 0)
      recordPayment({
        invoiceId: id,
        direction: "outgoing",
        amount: balance.remaining,
        date: day(),
        source: "manual",
        reason: "Als bezahlt markiert",
      } as Payment);
    if (!paid)
      db.payments.forEach((p) => {
        if (p.invoiceId === id && p.direction === "outgoing" && !p.revokedAt) {
          p.revokedAt = now();
          p.revocationReason = "Wieder als offen markiert";
        }
      });
  },
  "InvoiceService.DashboardSummary": dashboard,

  // Files and the operating system
  "InvoiceService.ExportInvoicePDF": () => {
    throw desktopOnly("das Speichern der PDF-Datei");
  },
  "InvoiceService.ExportInvoiceXML": () => {
    throw desktopOnly("das Speichern der XML-Datei");
  },
  "InvoiceService.ExportIssuedInvoice": (id: string) => ({
    pdfPath: `Live-Demo/${find(db.invoices, id, "Rechnung").number}.pdf`,
    xmlPath: "",
  }),
  "InvoiceService.OpenInvoicePDF": () => {
    throw desktopOnly("das Öffnen der fertigen PDF-Datei");
  },
  "InvoiceService.ExportQuotePDF": () => {
    throw desktopOnly("das Speichern des Angebots als PDF");
  },
  "InvoiceService.OpenQuotePDF": () => {
    throw desktopOnly("das Öffnen des Angebots als PDF");
  },
  "InvoiceService.OpenReceivedPDF": () => {
    throw desktopOnly("das Öffnen der Originaldatei");
  },
  "InvoiceService.SaveReceivedOriginal": () => {
    throw desktopOnly("das Speichern der Originaldatei");
  },
  "InvoiceService.ExportReminderPDF": (id: string) => recordReminder(id, "manual-export"),
  "InvoiceService.ExportStoredReminderPDF": () => {
    throw desktopOnly("das erneute Speichern des Schreibens");
  },
  "InvoiceService.ExportDatev": () => {
    throw desktopOnly("der DATEV-Export als Datei");
  },
  "InvoiceService.OpenDatevExportFolder": () => {
    throw desktopOnly("das Öffnen des Exportordners");
  },
  "InvoiceService.ShowExport": () => {
    throw desktopOnly("das Öffnen des Exportordners");
  },

  // Recurring invoices. The demo keeps them, but its dates never come due.
  "InvoiceService.ListRecurringInvoices": () => clone(recurring).map(withRecurringPeriod),
  "InvoiceService.RecurringFromInvoice": (id: string) => {
    const d = clone(find(db.invoices, id, "Rechnung"));
    const planned = stored(d.recurringId);
    if (planned) return withRecurringPeriod({ ...clone(planned), template: d });
    const next = addMonths(d.issueDate, 1);
    return withRecurringPeriod({
      id: "",
      name: d.lines?.[0]?.name || d.customer.name,
      interval: "monthly",
      nextDate: next,
      periodStart: d.periodStart || `${d.issueDate.slice(0, 7)}-01`,
      endDate: "",
      paused: false,
      template: d,
      gross: invoiceView(d).totals.gross,
      status: "active",
      openDrafts: 0,
    } as RecurringInvoice);
  },
  "InvoiceService.RecurringPreview": (r: RecurringInvoice) => withRecurringPeriod(clone(r)),
  "InvoiceService.SaveRecurringInvoice": (r: RecurringInvoice) => {
    const saved = withRecurringPeriod({ ...clone(r), id: r.id || newRecurringID() });
    recurring = [...recurring.filter((item) => item.id !== saved.id), saved];
    return clone(saved);
  },
  "InvoiceService.SetRecurringPaused": (id: string, paused: boolean) => {
    const plan = find(recurring, id, "Dauerrechnung");
    plan.paused = paused;
    plan.status = paused ? "paused" : "active";
    return clone(plan);
  },
  "InvoiceService.DeleteRecurringInvoice": (id: string) => {
    recurring = recurring.filter((item) => item.id !== id);
  },
  "InvoiceService.RunRecurringInvoices": () => ({ created: 0, failed: [] }),
  // Quotes
  "InvoiceService.ListQuotes": quoteSummaries,
  "InvoiceService.OpenQuote": (id: string) => quoteView(clone(find(db.quotes, id, "Angebot"))),
  "InvoiceService.PreviewQuote": (q: Quote) => quoteView(quoteNumber(q)),
  "InvoiceService.SaveQuote": saveQuote,
  "InvoiceService.QuoteDocumentHTML": (q: Quote) =>
    documentHTML(quoteNumber(q).document, db.company, { quoteValidUntil: q.validUntil }),
  "InvoiceService.MarkQuoteSent": (input: Quote) => {
    const view = input.status === "draft" ? saveQuote(input) : quoteView(input);
    const q = find(db.quotes, view.quote.id, "Angebot");
    Object.assign(q, { status: "sent", sentAt: now(), updatedAt: now() });
    return quoteView(clone(q));
  },
  "InvoiceService.SetQuoteStatus": (id: string, status: string) => {
    const q = find(db.quotes, id, "Angebot");
    if (q.status === "accepted" && quoteAdvances(id).length)
      throw new Error(
        "Das Angebot hat schon eine Anzahlungsrechnung und bleibt deshalb angenommen.",
      );
    Object.assign(q, {
      status,
      decidedAt: status === "accepted" || status === "rejected" ? now() : q.decidedAt,
      updatedAt: now(),
    });
    return quoteView(clone(q));
  },
  "InvoiceService.DeleteQuote": (id: string) => {
    db.quotes = db.quotes.filter((q) => q.id !== id);
  },
  "InvoiceService.ConvertQuoteToInvoice": (id: string) => {
    const q = find(db.quotes, id, "Angebot");
    if (quoteAdvances(id).length)
      throw new Error(
        "Das Angebot hat schon eine Anzahlung. Schreib die Restrechnung, dann zieht die App die Anzahlung ab.",
      );
    const d = clone(q.document);
    Object.assign(d, {
      id: "",
      number: "",
      automaticNumber: true,
      status: "draft",
      issueDate: day(),
      deliveryDate: supplyDateOptional(d) ? "" : day(),
      dueDate: addDays(day(), d.customer.paymentTermDays ?? 14),
      quoteId: q.id,
      quoteNumber: q.number,
      notes:
        d.notes || `Gemäß unserem Angebot ${q.number} vom ${germanDate(q.document.issueDate)}.`,
    });
    const stored = storeDraft(withNumber(d));
    Object.assign(q, { status: "converted", invoiceId: stored.id, convertedAt: now() });
    return invoiceView(stored);
  },
  "InvoiceService.PlanQuoteAdvance": (id: string, request: QuoteAdvanceRequest) =>
    quoteAdvance(id, request).plan,
  "InvoiceService.CreateQuoteAdvance": (id: string, request: QuoteAdvanceRequest) =>
    invoiceView(storeDraft(withNumber(quoteAdvance(id, request).draft))),
  "InvoiceService.QuoteRemainder": (id: string) => ({
    advances: quoteRemainderAdvances(id),
    totals: quoteGroups(find(db.quotes, id, "Angebot")).map((g) => ({
      category: g.category,
      rate: String(g.rate),
      net: fixed(g.basis),
    })),
  }),
  "InvoiceService.QuoteRemainderDraft": (id: string, totals: RemainderTotal[]) => {
    const advances = quoteRemainderAdvances(id);
    return handlers["InvoiceService.RemainderDraft"](
      advances.map((a) => a.id),
      totals,
    );
  },

  // Received invoices
  "InvoiceService.ListReceivedInvoices": () =>
    [...db.received].sort((a, b) => b.importedAt.localeCompare(a.importedAt)),
  "InvoiceService.InspectInvoiceFile": async (filename: string, encoded: string) =>
    (await inspectFile(filename, encoded)).inspection,
  "InvoiceService.PrepareReceivedInvoice": async (filename: string, encoded: string) => {
    const { inspection } = await inspectFile(filename, encoded);
    const id = receivedID(filename, encoded);
    return {
      inspection,
      pdf: kindOf(filename) === "pdf" ? encoded : "",
      previewError: "",
      duplicate: db.received.find((r) => r.id === id) ?? null,
    };
  },
  "InvoiceService.ImportReceivedInvoice": async (filename: string, encoded: string) => {
    const id = receivedID(filename, encoded);
    const existing = db.received.find((r) => r.id === id);
    if (existing) return { invoice: existing, duplicate: true };
    const { inspection } = await inspectFile(filename, encoded);
    const item: ReceivedInvoice = {
      id,
      filename,
      kind: kindOf(filename),
      importedAt: now(),
      size: Math.floor((encoded.length * 3) / 4),
      status: "active",
      history: [],
      inspection,
    };
    db.received.push(item);
    return { invoice: item, duplicate: false };
  },
  "InvoiceService.RecheckReceivedInvoice": (id: string) =>
    find(db.received, id, "Eingangsrechnung").inspection,
  "InvoiceService.ChangeReceivedStatus": (id: string, status: string, reason: string) => {
    const r = find(db.received, id, "Eingangsrechnung");
    r.status = status;
    r.history = [...(r.history ?? []), { action: status, reason, at: now() }];
    return r;
  },
  "InvoiceService.DeleteReceivedMisimport": (id: string) => {
    db.received = db.received.filter((r) => r.id !== id);
  },
  "InvoiceService.DeleteReceived": (id: string) => {
    db.received = db.received.filter((r) => r.id !== id);
  },
  "InvoiceService.ExpenseCategories": () => [
    { id: "buero", label: "Büro und Material", hint: "", zeile: "", kz: "" },
    { id: "software", label: "Software und Lizenzen", hint: "", zeile: "", kz: "" },
    {
      id: "waren",
      label: "Waren & Material",
      hint: "Einkauf zum Weiterverkauf, Material für Aufträge",
      zeile: "27",
      kz: "100",
    },
    { id: "sonstige", label: "Sonstige Betriebsausgaben", hint: "", zeile: "", kz: "" },
  ],
  "InvoiceService.ReceivedCategories": () => ({}),
  "InvoiceService.Expenses": () => [],
  "InvoiceService.TaxSetup": () => ({
    smallBusiness: db.company.smallBusiness,
    vatPeriod: "month",
    vatExtension: false,
    specialPrepayment: "0.00",
    taxBasis: db.financeSettings.taxBasis,
    filing: "self",
    activity: db.financeSettings.activity ?? "",
  }),
  "InvoiceService.SaveInputTaxChoice": (c: InputTaxChoice) => {
    const r = find(db.received, c.receivedId, "Eingangsrechnung");
    const amount = c.mode === "amount" ? (c.amount ?? "").replace(",", ".") : "";
    if (c.mode === "amount" && !(Number(amount) >= 0 && amount !== "")) {
      throw new Error("Gib die Vorsteuer als Betrag ab 0 Euro an, zum Beispiel 94,20.");
    }
    r.inspection.inputTax = {
      allowed: false,
      ...r.inspection.inputTax,
      choice: { ...c, amount: amount && Number(amount).toFixed(2), decidedAt: now() },
    };
    return r.inspection;
  },
  "InvoiceService.ClearInputTaxChoice": (id: string) => {
    const r = find(db.received, id, "Eingangsrechnung");
    if (r.inspection.inputTax) delete r.inspection.inputTax.choice;
    return r.inspection;
  },
  "InvoiceService.ReceivedAttachments": (id: string) => receivedAttachments[id] ?? [],
  "InvoiceService.OpenReceivedAttachment": () => {
    throw desktopOnly("das Öffnen eines Anhangs");
  },
  "InvoiceService.SaveReceivedAttachment": () => {
    throw desktopOnly("das Speichern eines Anhangs");
  },

  // Payments and bank reconciliation
  "InvoiceService.Payments": overview,
  "InvoiceService.Journal": journal,
  "InvoiceService.JournalTasks": () =>
    journal("0001-01-01", "9999-12-31").filter(
      (e) => e.kind === "open" || (!e.proof && e.kind === "income"),
    ),
  "InvoiceService.SaveIncome": saveIncome,
  "InvoiceService.JournalSince": () =>
    Math.min(
      ...[...db.invoices.map((d) => d.issueDate), ...db.bookings.map((b) => b.data.booking_date)]
        .filter(Boolean)
        .map((date) => Number(String(date).slice(0, 4))),
      new Date().getFullYear(),
    ),
  "InvoiceService.IncomeCashLimit": () => null,
  "InvoiceService.BookingsForIncome": (id: string) => {
    const x = find(db.incomes, id, "Einnahme");
    return reconcile()
      .pending.filter((r) => r.booking.data.amount > 0 && r.remaining === x.gross)
      .map((r) => r.booking);
  },
  "InvoiceService.LinkBookingToPayment": (bookingId: string, id: string) => {
    find(db.bookings, bookingId, "Bankumsatz");
    const p = find(db.payments, id, "Zahlung");
    if (p.bookingId || p.revokedAt) throw new Error("Diese Zahlung hat schon einen Bankumsatz.");
    return Object.assign(p, { bookingId, method: p.method || "noncash" });
  },
  "InvoiceService.AssignBookingToIncome": (bookingId: string, id: string) => {
    const booking = find(db.bookings, bookingId, "Bankumsatz");
    return Object.assign(find(db.incomes, id, "Einnahme"), {
      bookingId,
      bookingAmount: (booking.data.amount / 100).toFixed(2),
      date: booking.data.booking_date,
    });
  },
  "InvoiceService.Incomes": () => [...db.incomes],
  "InvoiceService.CancelIncome": (id: string, reason: string) => {
    const x = find(db.incomes, id, "Einnahme");
    x.cancelledAt = now();
    x.cancelReason = reason;
    return x;
  },
  "InvoiceService.AttachIncomeFile": (id: string, name: string, type: string) =>
    Object.assign(find(db.incomes, id, "Einnahme"), {
      attachmentName: name,
      attachmentType: type,
      fileSum: "demo",
    }),
  "InvoiceService.OpenIncomeFile": () => {
    throw desktopOnly("das Öffnen gespeicherter Belege");
  },
  "InvoiceService.ConfirmIncomeProof": (id: string, note: string, reason: string) => {
    const x = find(db.incomes, id, "Einnahme");
    return Object.assign(x, {
      note: x.note || note,
      selfProof: true,
      proofReason: reason,
      proofAt: now(),
    });
  },
  "InvoiceService.ReadMail": () => {
    throw desktopOnly("das Lesen von E-Mails");
  },
  "InvoiceService.MailInvoice": () => {
    throw desktopOnly("das Lesen von E-Mails");
  },
  "InvoiceService.LegacyPDF": () => "",
  "InvoiceService.ReceivedPDF": () => "",
  "InvoiceService.SuggestFromText": () => ({
    number: "",
    date: "",
    partner: "",
    gross: "",
    taxRate: "",
    side: "",
  }),
  "InvoiceService.LegacyMatches": (side: string, _booking: string, query: string) =>
    legacyMatches(side, query),
  "InvoiceService.ReconcilePayments": reconcile,
  "InvoiceService.PaymentBookings": () => db.bookings.map(paymentBooking),
  "InvoiceService.BankStatements": bankStatements,
  "InvoiceService.AddBankStatement": (
    account: string,
    from: string,
    to: string,
    filename: string,
    encoded: string,
  ) => {
    if (!atob(encoded.slice(0, 8)).startsWith("%PDF-")) {
      throw new Error(
        "Die Datei ist kein PDF. Lege den Kontoauszug als PDF aus dem Online-Banking ab.",
      );
    }
    if (!from || !to || to < from) throw new Error("Das Ende des Zeitraums ist ungültig.");
    bankStatements();
    const statement: BankStatement = {
      id: "demo-statement-" + (db.statements!.length + 1),
      account,
      from,
      to,
      filename: filename.split(/[\\/]/).pop() || "Kontoauszug.pdf",
      size: Math.round((encoded.length * 3) / 4),
      source: "upload",
      addedAt: now(),
    };
    db.statements!.push(statement);
    return clone(statement);
  },
  "InvoiceService.WithdrawBankStatement": (id: string, reason: string) => {
    bankStatements();
    const st = find(db.statements!, id, "Kontoauszug");
    if (!reason.trim()) throw new Error("Gib einen Grund an.");
    st.withdrawn = { at: now(), reason: reason.trim() };
  },
  "InvoiceService.OpenBankStatement": () => {
    throw desktopOnly("das Öffnen abgelegter Kontoauszüge");
  },
  "InvoiceService.RecordPayment": recordPayment,
  "InvoiceService.RecordAdjustment": recordAdjustment,
  "InvoiceService.CashLimit": (direction: string, id: string) => cashLimit(direction, id),
  "InvoiceService.CashLimitPreview": (p: Payment) =>
    p.method === "cash" && p.date && Number(p.amount)
      ? cashLimit(p.direction, p.invoiceId, {
          ...p,
          id: "preview",
          createdAt: "9999",
          revokedAt: "",
          amount: String(p.amount),
        })
      : null,
  "InvoiceService.RevokePayment": (id: string, reason: string) => {
    const p = db.adjustments.find((x) => x.id === id) ?? find(db.payments, id, "Zahlung");
    p.revokedAt = now();
    p.revocationReason = reason;
  },
  "InvoiceService.SetBookingTreatment": (id: string, kind: string, note: string) => {
    db.treatments = db.treatments.filter((t) => t.bookingId !== id);
    if (kind) db.treatments.push({ bookingId: id, kind, note, at: now() });
  },
  "InvoiceService.SetBookingSplit": (id: string, parts: TreatmentPart[], note: string) => {
    const b = db.bookings.find((x) => x.id === id);
    if (!b) throw new Error("Bankumsatz nicht gefunden.");
    const sum = parts.reduce((total, p) => total + cents(p.amount), 0);
    if (parts.length < 2 || sum !== Math.abs(b.data.amount))
      throw new Error("Die Teile ergeben nicht den Betrag des Umsatzes.");
    db.treatments = db.treatments.filter((t) => t.bookingId !== id);
    db.treatments.push({
      bookingId: id,
      kind: "split",
      note,
      parts: parts.map((p) => ({ ...p, amount: fixed(cents(p.amount)) })),
      at: now(),
    });
  },
  "InvoiceService.SetBookingTaxYear": (id: string, year: number) => {
    const t = db.treatments.find((x) => x.bookingId === id);
    if (t) t.taxYear = year;
  },
  "InvoiceService.SetTaxYearSettled": (tax: string, year: number, settled: boolean) => {
    const key = tax === "trade" ? "tradeTaxSettled" : "incomeTaxSettled";
    const years = (db.financeSettings[key] ?? []).filter((y) => y !== year);
    db.financeSettings[key] = settled ? [...years, year].sort() : years;
  },
  "InvoiceService.PreviewPaymentCSV": () => {
    throw desktopOnly("der Import von Kontoauszügen als CSV-Datei");
  },
  "InvoiceService.ImportPaymentCSV": () => {
    throw desktopOnly("der Import von Kontoauszügen als CSV-Datei");
  },
  "InvoiceService.ImportPaymentCSVWith": () => {
    throw desktopOnly("der Import von Kontoauszügen als CSV-Datei");
  },
  "InvoiceService.RemovePaymentBooking": () => {
    throw desktopOnly("das Entfernen importierter Bankumsätze");
  },
  "InvoiceService.ExpenseCashLimit": expenseCashLimit,
  "InvoiceService.BookingsForExpense": () => [],
  "InvoiceService.SimilarExpenses": () => [],
  "InvoiceService.InstallmentPlan": (id: string) =>
    db.plans.find((p) => p.invoiceId === id) ?? {
      invoiceId: id,
      currency: "EUR",
      baselinePaid: "0.00",
      rates: [],
      note: "",
      at: "",
      active: false,
    },
  "InvoiceService.PreviewInstallments": (id: string, rate: string, first: string) => {
    const balance = balanceOf("outgoing", id);
    const step = cents(rate);
    if (!(step > 0)) throw new Error("Die Rate muss größer als 0 sein. Gib einen Betrag ein.");
    let rest = cents(balance.remaining);
    const rates = [];
    for (let i = 0; rest > 0 && i < 60; i++) {
      const amount = Math.min(step, rest);
      const [y, m, d] = (first || day()).split("-").map(Number);
      rates.push({
        date: new Date(y, m - 1 + i, d, 12).toLocaleDateString("sv-SE"),
        amount: fixed(amount),
      });
      rest -= amount;
    }
    return {
      invoiceId: id,
      currency: balance.currency,
      baselinePaid: balance.paid,
      rates,
      note: "",
      at: "",
      active: true,
    };
  },
  "InvoiceService.SaveInstallmentPlan": (p: InstallmentPlan) => {
    db.plans = db.plans.filter((x) => x.invoiceId !== p.invoiceId);
    if (p.active) db.plans.push({ ...p, at: now() });
  },

  // Reminders
  "InvoiceService.InvoiceReminders": (id: string) => {
    const p = proposal(id);
    return {
      proposal: p,
      history: db.reminders.filter((r) => r.invoiceId === id),
      ...reminderTexts(p),
    };
  },
  "InvoiceService.DueReminders": () =>
    db.invoices
      .filter((d) => d.status !== "draft")
      .map((d) => proposal(d.id))
      .filter((p) => p.due),
  "InvoiceService.ReminderSettings": () => db.reminderSettings,
  "InvoiceService.DefaultReminderSettings": () => seed.reminderSettings,
  "InvoiceService.SaveReminderSettings": (v) => (db.reminderSettings = v),

  // Finance and DATEV
  "InvoiceService.FinanceReport": financeReport,
  "InvoiceService.FinanceYear": financeYear,
  "InvoiceService.FinanceSettings": () => db.financeSettings,
  "InvoiceService.SaveFinanceSettings": (f) => (db.financeSettings = { ...f, updatedAt: now() }),
  "InvoiceService.DatevSettings": () => db.datevSettings,
  "InvoiceService.SaveDatevSettings": (v) => (db.datevSettings = { ...v, updatedAt: now() }),
  "InvoiceService.DatevDefaultAccounts": datevAccounts,
  "InvoiceService.DatevExportPreview": datevPreview,

  // MailService
  "MailService.Settings": () => db.mail,
  "MailService.Presets": () => [
    {
      id: "gmail",
      label: "Gmail / Google Workspace",
      host: "smtp.gmail.com",
      port: 587,
      security: "starttls",
      hint: "Google lässt andere Programme nur mit einem eigenen App-Passwort zu. Dein normales Google-Passwort klappt hier nicht.",
      steps: [
        "Schalte in deinem Google-Konto die Bestätigung in zwei Schritten ein, falls sie noch aus ist.",
        "Öffne bei Google die Seite „App-Passwörter“ und gib als Namen „papierleicht“ ein.",
        "Kopiere das Passwort, das Google dir zeigt, in das Feld unten.",
      ],
      passwordLabel: "App-Passwort von Google",
      linkUrl: "https://myaccount.google.com/apppasswords",
      linkLabel: "App-Passwörter bei Google öffnen",
    },
    {
      id: "outlook",
      label: "Outlook.com / Hotmail",
      host: "smtp-mail.outlook.com",
      port: 587,
      security: "starttls",
      hint: "Microsoft lässt bei privaten Outlook- und Hotmail-Adressen keine Anmeldung mit Passwort mehr zu. Nimm eine Adresse bei einem anderen Anbieter, oder verschicke deine Rechnungen selbst.",
      unsupported: true,
    },
    {
      id: "ionos",
      label: "IONOS",
      host: "smtp.ionos.de",
      port: 587,
      security: "starttls",
      hint: "Gemeint ist das Passwort deines Postfachs, nicht das deines IONOS-Kundenkontos.",
      passwordLabel: "Passwort deines Postfachs",
    },
    {
      id: "strato",
      label: "Strato",
      host: "smtp.strato.de",
      port: 465,
      security: "tls",
      hint: "Gemeint ist das Passwort deines Postfachs, nicht das deines Strato-Kundenkontos.",
      passwordLabel: "Passwort deines Postfachs",
    },
    {
      id: "gmx",
      label: "GMX",
      host: "mail.gmx.net",
      port: 587,
      security: "starttls",
      hint: "Bei GMX musst du den Zugriff für andere Programme einmal einschalten.",
      steps: [
        "Melde dich im Browser bei GMX an und öffne in den E-Mail-Einstellungen „POP3/IMAP Abruf“.",
        "Setze den Haken bei „POP3 und IMAP Zugriff erlauben“ und speichere.",
        "Trage unten dein GMX-Passwort ein. Nutzt du bei GMX die Zwei-Faktor-Anmeldung, brauchst du ein anwendungsspezifisches Passwort.",
      ],
      passwordLabel: "GMX-Passwort",
      linkUrl: "https://www.gmx.net",
      linkLabel: "GMX öffnen",
    },
  ],
  "MailService.DetectProvider": (address: string) =>
    ({ "gmail.com": "gmail", "gmx.de": "gmx", "outlook.com": "outlook" })[
      address.split("@").pop() ?? ""
    ] ?? "",
  "MailService.Placeholders": (type: string) =>
    type === "quote"
      ? ["Angebotsnummer", "Betrag", "Gültig bis", "Kunde", "Firma"]
      : ["Rechnungsnummer", "Betrag", "Fälligkeit", "Kunde", "Firma"],
  // The password is never kept; the demo only remembers that one was entered.
  "MailService.SaveSettings": (v, password: string) =>
    (db.mail = { ...v, hasPassword: db.mail.hasPassword || Boolean(password) }),
  "MailService.ForgetPassword": () => (db.mail = { ...db.mail, hasPassword: false }),
  "MailService.SendTestMail": () => {
    throw mailHint();
  },
  "AuditService.Status": () => ({
    entries: auditEntries().length,
    plan: true,
    anchors: 1,
    firstAnchor: "2026-10-29T08:00:00Z",
    lastAnchor: "2026-10-29T08:00:00Z",
    health: {
      checkedAt: "2026-10-29T08:00:00Z",
      ok: true,
      problems: 0,
      comparedAt: "2026-10-29T08:00:00Z",
      matched: 1,
      restored: 0,
      conflicts: 0,
      stale: false,
    },
    view: { ...db.auditView },
    locks: db.locks,
    procedure: db.procedure.map(({ version, at, appVersion }) => ({ version, at, appVersion })),
  }),
  "AuditService.Verify": () => ({
    ok: true,
    entries: auditEntries().length,
    objects: db.invoices.length,
    files: 0,
    head: "",
    anchors: 1,
    replaced: 0,
    checkedAt: now(),
    lastAnchor: "2026-10-29T08:00:00Z",
    problems: [],
  }),
  "AuditService.Entries": (f: { query: string }) =>
    auditEntries().filter((e) => e.label.toLowerCase().includes((f.query ?? "").toLowerCase())),
  "AuditService.LockPeriod": (from: string, to: string) => {
    const lock = { id: `lock-${db.locks.length + 1}`, from, to, at: now() };
    db.locks.push(lock);
    return lock;
  },
  "AuditService.Findings": () => [
    {
      level: "warning",
      title: "Ausgaben ohne Belegdatei",
      detail: "Jede Buchung braucht einen Beleg.",
      items: ["B-2026-0003 Tankstelle"],
    },
  ],
  "AuditService.Tables": () => [
    { name: "ausgangsrechnungen", title: "Ausgangsrechnungen", rows: db.invoices.length },
    { name: "zahlungen", title: "Zahlungen", rows: db.payments.length },
  ],
  "AuditService.Table": (name: string) => (name === "zahlungen" ? paymentTable() : invoiceTable()),
  "AuditService.SaveTable": () => {
    throw desktopOnly("das Speichern von Dateien");
  },
  "AuditService.Export": () => {
    throw desktopOnly("der Prüfer-Export");
  },
  "AuditService.OpenView": (from: string, to: string) => (db.auditView = { open: true, from, to }),
  "AuditService.CloseView": () => {
    db.auditView = { open: false, from: "", to: "" };
  },
  "AuditService.ProcedureProfile": () => db.procedureProfile,
  "AuditService.SaveProcedureProfile": (p: typeof db.procedureProfile) => {
    db.procedureProfile = p;
  },
  "AuditService.CreateProcedure": () => {
    const version = { version: db.procedure.length + 1, at: now(), appVersion: "1.0.0" };
    db.procedure.unshift(version);
    return version;
  },
  "AuditService.SaveProcedure": () => {
    throw desktopOnly("das Speichern von Dateien");
  },
  "MailService.InvoiceMailLog": (id: string) =>
    db.mailLog.filter((entry) => entry.documentId === id),
  "MailService.PrepareInvoiceMail": (id: string) => {
    const m = mailDraft("invoice", id);
    const d = find(db.invoices, id, "Rechnung");
    return {
      invoiceId: id,
      number: d.number,
      customerId: m.customer.id,
      customerName: m.customer.name,
      to: m.customer.email,
      canSaveEmail: Boolean(m.customer.id),
      subject: m.subject,
      body: m.body,
      from: m.from,
      replyTo: m.replyTo,
      bccSelf: m.bccSelf,
      xrechnung: d.profile.startsWith("xrechnung-"),
      includePdf: true,
      attachments: [m.attachment],
      pdfAttachment: m.attachment,
      configured: m.configured,
      hasPassword: m.hasPassword,
      log: m.log,
    };
  },
  "MailService.PrepareDocumentMail": (type: string, id: string, level: number) => {
    const m = mailDraft(type, id, level);
    return {
      documentType: type,
      documentId: id,
      level,
      title: m.title,
      customerId: m.customer.id,
      customerName: m.customer.name,
      to: m.customer.email,
      canSaveEmail: Boolean(m.customer.id),
      subject: m.subject,
      body: m.body,
      from: m.from,
      replyTo: m.replyTo,
      bccSelf: m.bccSelf,
      attachments: [m.attachment],
      configured: m.configured,
      hasPassword: m.hasPassword,
      log: m.log,
    };
  },
  "MailService.SendInvoiceMail": () => {
    throw mailHint();
  },
  "MailService.SendDocumentMail": () => {
    throw mailHint();
  },

  // ShopService: the demo shows one connected shop; changes need the desktop app.
  "ShopService.Overview": () => ({
    connections: db.shopConnections,
    orders: db.shopOrders,
    syncing: false,
  }),
  "ShopService.Connect": () => {
    throw shopHint();
  },
  "ShopService.Sync": () => {
    throw shopHint();
  },
  "ShopService.SetEnabled": () => {
    throw shopHint();
  },
  "ShopService.Disconnect": () => {
    throw shopHint();
  },
  "ShopService.CreateInvoice": () => {
    throw shopHint();
  },

  // BankingService: the demo account is read-only; a sync adds one booking.
  "AccountService.Prices": () => [
    { plan: "support", interval: "monthly", currency: "EUR", value: "4.90" },
    { plan: "support", interval: "yearly", currency: "EUR", value: "49.00" },
    { plan: "plus", interval: "monthly", currency: "EUR", value: "9.40" },
    { plan: "plus", interval: "yearly", currency: "EUR", value: "94.00" },
  ],
  "BankingService.Overview": () => ({
    connections: [db.connection],
    accounts: [db.account],
    productSource: "",
    csvLabels: {},
  }),
  "BankingService.Bookings": (id: string) => db.bookings.filter((b) => !id || b.accountId === id),
  "BankingService.RemoveAccount": () => {
    throw desktopOnly("das Entfernen eines Bankkontos");
  },
  "BankingService.SetAccountLabel": (id: string, label: string) => {
    if (db.account.id === id) db.account.label = label.trim();
  },
  "BankingService.Connect": () => {
    throw desktopOnly("die Verbindung zu deiner Bank über FinTS");
  },
  "BankingService.Sync": (accountID: string) => {
    const op = {
      id: newID("op"),
      connectionId: db.connection.id,
      status: "done",
      message: "",
      methods: [],
      media: [],
      added: 0,
    };
    if (!db.synced) {
      db.synced = true;
      const target = db.invoices.find((d) => d.id === "inv-4");
      const amount = target ? cents(calculate(target).totals.gross) : 10_000;
      db.bookings.push({
        id: "bk-sync",
        accountId: accountID || db.account.id,
        data: {
          booking_date: day(),
          value_date: day(),
          amount,
          currency: "EUR",
          counterparty_name: "Lea Brandt",
          counterparty_iban: "DE75512108001245126199",
          description: `Cafe Morgenrot ${target?.number ?? ""}`,
        },
      });
      db.account.balance!.booked = {
        amount: db.account.balance!.booked.amount + amount,
        currency: "EUR",
        date: day(),
      };
      op.added = 1;
    }
    db.account.lastSync = now();
    op.message = op.added
      ? "Live-Demo: 1 neuer Umsatz simuliert. In der Desktop-App ruft die App deine Umsätze per FinTS bei der Bank ab."
      : "Live-Demo: keine neuen Umsätze.";
    return op;
  },
  "BankingService.Status": (id: string) => ({
    id,
    connectionId: db.connection.id,
    status: "done",
    message: "",
    methods: [],
    media: [],
    added: 0,
  }),
  "BankingService.SubmitTAN": () => undefined,
  "BankingService.Cancel": () => undefined,
  "BankingService.ForgetPIN": () => undefined,
  "BankingService.SetProductID": () => {
    throw desktopOnly("die eigene FinTS-Produktregistrierung");
  },

  // AccountService and BackupService (papierleicht Plus)
  "AccountService.Status": () => accountStatus(),
  "AccountService.Refresh": () => accountStatus(),
  "AccountService.Devices": () => [],
  "AccountService.RequestCode": (email: string) => {
    if (!trialDemo) throw desktopOnly("die Anmeldung bei papierleicht Plus");
    Object.assign(trialDemo, { codePending: true, pendingEmail: email });
    return accountStatus();
  },
  "AccountService.SignIn": (code: string) => {
    if (!trialDemo) throw desktopOnly("die Anmeldung bei papierleicht Plus");
    if (code.trim() !== "12345678")
      throw new Error(
        "Der Code ist falsch oder abgelaufen. Versuche es noch einmal oder fordere einen neuen Code an.",
      );
    Object.assign(trialDemo, {
      state: "signed-in",
      email: trialDemo.pendingEmail,
      codePending: false,
      pendingEmail: "",
    });
    return accountStatus();
  },
  "AccountService.CancelCode": () => {
    if (trialDemo) Object.assign(trialDemo, { codePending: false, pendingEmail: "" });
    return accountStatus();
  },
  // The free month needs the account server; `?trial` plays it through.
  "AccountService.TrialOffer": () => ({
    available: Boolean(trialDemo) && trialDemo?.state !== "plus",
  }),
  "AccountService.StartTrial": () => {
    if (!trialDemo) throw desktopOnly("der Probemonat");
    if (trialDemo.email.startsWith("verbraucht@"))
      return { outcome: "used", periodEnd: "", status: accountStatus() };
    const end = new Date(Date.now() + 30 * 24 * 60 * 60 * 1000).toISOString();
    Object.assign(trialDemo, {
      state: "plus",
      plan: "plus",
      features: ["fints", "audit"],
      expiresAt: end,
      trial: true,
      trialEnd: end,
    });
    return { outcome: "started", periodEnd: end, status: accountStatus() };
  },
  "AccountService.SignOut": () => accountStatus(),
  "AccountService.SignOutEverywhere": () => accountStatus(),
  "AccountService.RemoveDevice": () => accountStatus(),
  // The demo sends nothing; the sign-up only works in the desktop app.
  "AccountService.Newsletter": () => ({ email: "", requestedAt: "" }),
  "AccountService.SubscribeNewsletter": () => {
    throw desktopOnly("die Anmeldung zum Newsletter");
  },
  // ResetService: the demo keeps no data on the device.
  "ResetService.ResetOverview": () => ({
    issuedInvoices: 0,
    receivedDocuments: 0,
    signedIn: false,
    backupKey: false,
    exportDirectory: "",
    dataDirectory: "",
  }),
  "ResetService.ResetApp": () => {
    throw desktopOnly("das Zurücksetzen der App");
  },
  "ResetService.QuitAfterReset": () => undefined,
  // ChatService: the demo shows the showcase of "Chat & Markt"; the
  // community itself runs on the server for members.
  "ChatService.Preview": () => ({
    members: 0,
    messagesWeek: 0,
    online: 0,
    offers: 0,
    requests: 0,
    categories: [],
  }),
  "ChatService.State": () => ({ access: "signed-out", guidelines: "" }),
  "ChatService.Join": () => {
    throw desktopOnly("die Community");
  },
  "ChatService.Messages": () => {
    throw desktopOnly("der Community-Chat");
  },
  "ChatService.Unread": () => {
    throw desktopOnly("der Community-Chat");
  },
  "ChatService.Send": () => {
    throw desktopOnly("der Community-Chat");
  },
  "ChatService.Delete": () => {
    throw desktopOnly("der Community-Chat");
  },
  "ChatService.Report": () => {
    throw desktopOnly("der Community-Chat");
  },
  "ChatService.Listings": () => ({ items: [], total: 0, page: 1, pageSize: 24 }),
  "ChatService.CreateListing": () => {
    throw desktopOnly("Angebote & Gesuche");
  },
  "ChatService.RenewListing": () => {
    throw desktopOnly("Angebote & Gesuche");
  },
  "ChatService.DeleteListing": () => {
    throw desktopOnly("Angebote & Gesuche");
  },
  "ChatService.ContactListing": () => {
    throw desktopOnly("Angebote & Gesuche");
  },
  "ChatService.ReportListing": () => {
    throw desktopOnly("Angebote & Gesuche");
  },
  "BackupService.BackupStatus": () => backupStatus(),
  "BackupService.BackupAccount": () => ({
    access: "none",
    readableUntil: "",
    deletionAt: "",
    usedBytes: 0,
    quotaBytes: 0,
    versions: 0,
  }),
  "BackupService.BackupLog": () => [],
  "BackupService.BackupVersions": () => [],
  "BackupService.ExportArchive": () => {
    throw desktopOnly("die lokale Datensicherung");
  },
  "BackupService.InspectArchive": () => {
    throw desktopOnly("das Wiederherstellen einer Datensicherung");
  },
  "BackupService.ImportArchive": () => {
    throw desktopOnly("das Wiederherstellen einer Datensicherung");
  },
  "BackupService.BackupNow": () => {
    throw desktopOnly("das verschlüsselte Online-Backup");
  },
  "BackupService.PostponeKeyCheck": () => backupStatus(),
  "BackupService.CheckBackupKey": () => backupStatus(),
  "BackupService.CreateBackupKey": () => {
    throw desktopOnly("das verschlüsselte Online-Backup");
  },
  "BackupService.ImportBackupKey": () => {
    throw desktopOnly("das verschlüsselte Online-Backup");
  },
  "BackupService.SetAutoBackup": () => {
    throw desktopOnly("das verschlüsselte Online-Backup");
  },

  // UsageService: the demo counts nothing.
  "UsageService.RecordArea": () => {},
  "UsageService.RecordHint": () => {},
  // UpdateService: the demo always shows the published version.
  "UpdateService.Status": () => ({ currentVersion: appVersion.trim(), updateAvailable: false }),
  "UpdateService.Check": () => ({ currentVersion: appVersion.trim(), updateAvailable: false }),
  "UpdateService.Location": () => ({
    canUpdate: true,
    targetExists: false,
    suggestMove: false,
    shortcuts: false,
  }),
  "UpdateService.MoveApp": () => {},
  "UpdateService.CreateShortcuts": () => {},
  "UpdateService.Install": () => {
    throw desktopOnly("das Installieren von Updates");
  },
  "UpdateService.Progress": () => ({ phase: "idle", written: 0, total: 0 }),
  "UpdateService.Restart": () => {},
  "UpdateService.Skip": () => {},
  // With `?trial` the demo also shows the window after an update.
  "UpdateService.WhatsNew": () => (trialDemo ? releaseNotes().slice(0, 1) : []),
  "UpdateService.MarkSeen": () => {},
  "UpdateService.ReleaseNotes": () => releaseNotes(),
};

/** The release notes the desktop app ships with, newest first. */
function releaseNotes() {
  const files = import.meta.glob("../../../docs/versionshinweise/*.md", {
    query: "?raw",
    import: "default",
    eager: true,
  }) as Record<string, string>;
  const key = (v: string) =>
    v
      .split(".")
      .map((n) => n.padStart(4, "0"))
      .join(".");
  return Object.entries(files)
    .map(([path, notes]) => ({
      version: path.split("/").pop()!.replace(/\.md$/, ""),
      notes: notes.trim(),
    }))
    .filter((n) => /^\d+\.\d+\.\d+$/.test(n.version))
    .sort((a, b) => (key(a.version) < key(b.version) ? 1 : -1));
}

const signedOut = {
  configured: true,
  state: "signed-out",
  email: "",
  plan: "",
  features: [] as string[],
  expiresAt: "",
  refreshAfter: "",
  trial: false,
  trialEnd: "",
  notice: "",
  noticeKind: "",
  codePending: false,
  pendingEmail: "",
  manageUrl: "",
  deviceName: "Live-Demo",
};

// `?trial` lets the demo play the free month of Plus through, for checking
// its pages: the code is 12345678, an address starting with "verbraucht@"
// has used it up. Without it the demo has no account, as before.
const trialDemo = new URLSearchParams(globalThis.location?.search ?? "").has("trial")
  ? { ...signedOut }
  : null;

function accountStatus() {
  return { ...(trialDemo ?? signedOut) };
}

function backupStatus() {
  return {
    available: false,
    keyConfigured: false,
    keyPending: false,
    auto: false,
    running: false,
    pending: false,
    lastBackupAt: "",
    lastError: "",
    lastErrorAt: "",
    lastVerifiedAt: "",
    keyCheckDue: false,
  };
}

function auditEntries() {
  return db.invoices
    .filter((d) => d.status !== "draft")
    .map((d, index) => ({
      seq: index + 1,
      at: `${d.issueDate}T09:00:00Z`,
      action: "issued",
      object: "invoice",
      objectId: d.id,
      label: `Rechnung ${d.number}`,
      version: "1.0.0",
      previous: "",
      hash: "",
    }));
}

export async function call(method: string, args: unknown[]): Promise<unknown> {
  const handler = handlers[method];
  if (!handler) throw desktopOnly("dieser Schritt");
  const result = await handler(...args);
  if (method === "AccountService.SignOut" || method === "AccountService.SignOutEverywhere") {
    emit("account:status", result);
  }
  return result;
}
