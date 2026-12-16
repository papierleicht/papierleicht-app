import assert from "node:assert/strict";
import test from "node:test";
import {
  advanceKindHint,
  applyDocumentKind,
  documentKind,
  documentKindChoices,
  documentKindFixed,
  documentCount,
  documentKindLine,
  listAmount,
  listKindLabel,
  refersToInvoice,
  usableAsTemplate,
} from "./invoiceKind.ts";

test("the advance invoice is a kind of its own in the line above the sheet", () => {
  assert.equal(documentKind({ kind: "invoice" }), "invoice");
  assert.equal(documentKind({ kind: "invoice", advancePayment: true }), "advance");
  assert.equal(documentKind({ kind: "credit-note", advancePayment: true }), "credit-note");
  assert.equal(documentKind({ kind: "corrected-invoice" }), "corrected-invoice");
});

test("choosing a kind sets the kind and the mark together", () => {
  const draft = { kind: "invoice" };
  applyDocumentKind(draft, "advance");
  assert.deepEqual(draft, { kind: "invoice", advancePayment: true });
  applyDocumentKind(draft, "credit-note");
  assert.deepEqual(draft, { kind: "credit-note" });
  applyDocumentKind(draft, "invoice");
  assert.deepEqual(draft, { kind: "invoice" });
});

test("every kind is offered with a sentence on what it is for", () => {
  assert.deepEqual(
    documentKindChoices().map((c) => c.id),
    ["invoice", "advance", "credit-note", "corrected-invoice"],
  );
  for (const choice of documentKindChoices()) {
    assert.ok(choice.label && choice.hint.endsWith("."), choice.id);
  }
});

test("the line names the kind and the invoice the document belongs to", () => {
  assert.equal(documentKindLine({ kind: "invoice" }), "Rechnung");
  assert.equal(documentKindLine({ kind: "invoice", advancePayment: true }), "Anzahlungsrechnung");
  assert.equal(
    documentKindLine({
      kind: "credit-note",
      correctionPurpose: "cancel",
      precedingInvoiceNumber: "RE-7",
    }),
    "Stornorechnung zu Rechnung RE-7",
  );
  assert.equal(
    documentKindLine({
      kind: "credit-note",
      correctionPurpose: "reduce",
      correctionGround: "return",
      precedingInvoiceNumber: "RE-7",
    }),
    "Rechnungskorrektur zu Rechnung RE-7 · Grund: Rückgabe",
  );
  assert.equal(documentKindLine({ kind: "credit-note" }), "Rechnungskorrektur");
  assert.equal(
    documentKindLine({
      kind: "invoice",
      correctionPurpose: "charge",
      precedingInvoiceNumber: "RE-7",
    }),
    "Nachberechnung zu Rechnung RE-7",
  );
  assert.equal(
    documentKindLine({ kind: "invoice", replacesInvoiceId: "x", precedingInvoiceNumber: "RE-7" }),
    "Ersetzt Rechnung RE-7",
  );
  assert.equal(
    documentKindLine({ kind: "corrected-invoice", precedingInvoiceNumber: "RE-7" }),
    "Berichtigte Rechnung zu Rechnung RE-7",
  );
  const remainder = {
    kind: "invoice",
    finalBilling: { mode: "remainder", advances: [{ number: "AN-1" }, { number: "AN-2" }] },
  };
  assert.equal(documentKindLine(remainder), "Restrechnung zu AN-1, AN-2");
  assert.equal(
    documentKindLine({ kind: "invoice", finalBilling: { mode: "remainder", advances: null } }),
    "Restrechnung",
  );
});

test("a remainder invoice keeps its kind", () => {
  assert.equal(documentKindFixed({ finalBilling: { mode: "remainder", advances: [] } }), true);
  assert.equal(documentKindFixed({}), false);
  assert.equal(documentKindFixed({ finalBilling: null }), false);
});

test("corrections ask for the earlier invoice, an invoice only shows one it has", () => {
  assert.equal(refersToInvoice("credit-note", {}), true);
  assert.equal(refersToInvoice("corrected-invoice", {}), true);
  assert.equal(refersToInvoice("invoice", {}), false);
  assert.equal(refersToInvoice("advance", { precedingInvoiceNumber: "" }), false);
  assert.equal(refersToInvoice("invoice", { precedingInvoiceNumber: "RE-7" }), true);
});

test("the hint for an advance names only the user's own way of taxing", () => {
  assert.match(advanceKindHint("soll"), /Zahlungseingang/);
  assert.doesNotMatch(advanceKindHint("soll"), /Ist-Versteuerung/);
  assert.match(advanceKindHint("ist"), /Ist-Versteuerung/);
  assert.doesNotMatch(advanceKindHint("ist"), /Zahlungseingang/);
});

test("a list row names a credit note and the invoice it belongs to (#82)", () => {
  assert.equal(listKindLabel({ kind: "invoice", precedingInvoiceNumber: "RE-1" }), "");
  assert.equal(
    listKindLabel({
      kind: "credit-note",
      name: "Stornorechnung",
      precedingInvoiceNumber: "RE-2026-12-0001",
    }),
    "Stornorechnung zu RE-2026-12-0001",
  );
  assert.equal(listKindLabel({ kind: "credit-note" }), "Rechnungskorrektur");
  assert.equal(
    listKindLabel({ kind: "corrected-invoice", precedingInvoiceNumber: "A-7" }),
    "Berichtigte Rechnung zu A-7",
  );
  assert.equal(listAmount({ kind: "credit-note", gross: "119.00" }), "-119");
  assert.equal(listAmount({ kind: "invoice", gross: "119.00" }), "119.00");
  assert.equal(listAmount({ kind: "corrected-invoice", gross: "-20.00" }), "-20.00");
});

test("credit notes are counted apart from invoices", () => {
  assert.equal(documentCount([]), "0 Rechnungen");
  assert.equal(documentCount([{ kind: "invoice" }]), "1 Rechnung");
  assert.equal(
    documentCount([{ kind: "credit-note", name: "Stornorechnung" }]),
    "1 Stornorechnung",
  );
  assert.equal(
    documentCount([
      { kind: "invoice" },
      { kind: "invoice", name: "Nachberechnung" },
      { kind: "credit-note", name: "Stornorechnung" },
      {},
    ]),
    "3 Rechnungen, 1 Stornorechnung",
  );
  assert.equal(
    documentCount([
      { kind: "corrected-invoice" },
      { kind: "credit-note", name: "Rechnungskorrektur" },
      { kind: "credit-note", name: "Rechnungskorrektur" },
    ]),
    "2 Rechnungskorrekturen, 1 Berichtigte Rechnung",
  );
});

test("only an ordinary invoice serves as a template", () => {
  assert.equal(usableAsTemplate({ kind: "invoice" }), true);
  assert.equal(usableAsTemplate({}), true);
  assert.equal(usableAsTemplate({ kind: "credit-note" }), false);
  assert.equal(usableAsTemplate({ kind: "corrected-invoice" }), false);
});
