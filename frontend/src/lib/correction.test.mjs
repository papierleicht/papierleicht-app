import assert from "node:assert/strict";
import test from "node:test";
import { documentName, draftPurpose, groundLabel, notCancelled } from "./correction.ts";

test("a document is named by what it does", () => {
  assert.equal(
    documentName({ kind: "credit-note", correctionPurpose: "cancel" }),
    "Stornorechnung",
  );
  assert.equal(
    documentName({ kind: "credit-note", correctionPurpose: "replace" }),
    "Stornorechnung",
  );
  assert.equal(
    documentName({ kind: "credit-note", correctionPurpose: "reduce" }),
    "Rechnungskorrektur",
  );
  assert.equal(documentName({ kind: "credit-note" }), "Rechnungskorrektur");
  assert.equal(documentName({ kind: "corrected-invoice" }), "Berichtigte Rechnung");
  assert.equal(documentName({ kind: "invoice", correctionPurpose: "charge" }), "Nachberechnung");
  assert.equal(documentName({ kind: "invoice", advancePayment: true }), "Anzahlungsrechnung");
  assert.equal(documentName({ kind: "invoice" }), "Rechnung");
});

test("the window marks the purpose of a draft", () => {
  assert.equal(draftPurpose({ kind: "credit-note", correctionPurpose: "cancel" }), "cancel");
  assert.equal(draftPurpose({ kind: "credit-note" }), "reduce");
  assert.equal(draftPurpose({ kind: "invoice", replacesInvoiceId: "a" }), "replace");
  assert.equal(draftPurpose({ kind: "invoice", correctionPurpose: "charge" }), "charge");
  assert.equal(draftPurpose({ kind: "invoice" }), "");
  assert.equal(groundLabel("return"), "Rückgabe");
});

test("an invoice taken back in full is not offered again", () => {
  const all = [
    { number: "RE-1", kind: "invoice" },
    { number: "RE-2", kind: "invoice" },
    { number: "SR-1", kind: "credit-note", purpose: "cancel", precedingInvoiceNumber: "RE-1" },
    { number: "RK-1", kind: "credit-note", purpose: "reduce", precedingInvoiceNumber: "RE-2" },
  ];
  assert.deepEqual(
    notCancelled(all.slice(0, 2), all).map((d) => d.number),
    ["RE-2"],
  );
});
