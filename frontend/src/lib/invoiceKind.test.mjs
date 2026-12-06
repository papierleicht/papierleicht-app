import assert from "node:assert/strict";
import test from "node:test";
import {
  advanceKindHint,
  applyDocumentKind,
  documentKind,
  documentKindChoices,
  documentKindFixed,
  documentKindLine,
  refersToInvoice,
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

test("a Kleinunternehmer is not offered the advance invoice, a marked draft keeps it", () => {
  const ids = (list) => list.map((c) => c.id);
  assert.deepEqual(ids(documentKindChoices(true, "invoice")), [
    "invoice",
    "advance",
    "credit-note",
    "corrected-invoice",
  ]);
  assert.deepEqual(ids(documentKindChoices(false, "invoice")), [
    "invoice",
    "credit-note",
    "corrected-invoice",
  ]);
  assert.equal(ids(documentKindChoices(false, "advance")).includes("advance"), true);
  for (const choice of documentKindChoices(true, "invoice")) {
    assert.ok(choice.label && choice.hint.endsWith("."), choice.id);
  }
});

test("the line names the kind and the invoice the document belongs to", () => {
  assert.equal(documentKindLine({ kind: "invoice" }), "Rechnung");
  assert.equal(documentKindLine({ kind: "invoice", advancePayment: true }), "Anzahlungsrechnung");
  assert.equal(
    documentKindLine({ kind: "credit-note", precedingInvoiceNumber: "RE-7" }),
    "Gutschrift zu Rechnung RE-7",
  );
  assert.equal(documentKindLine({ kind: "credit-note" }), "Gutschrift");
  assert.equal(
    documentKindLine({ kind: "corrected-invoice", precedingInvoiceNumber: "RE-7" }),
    "Rechnungskorrektur zu Rechnung RE-7",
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
