import assert from "node:assert/strict";
import test from "node:test";
import { needsInvoice, selfProofHints, selfProofLabel } from "./selfProof.ts";
import { isMail, mailAttachmentHint, mailPartner } from "./mailFile.ts";
import { textLines } from "./pdfRead.ts";

const expense = { side: "out", gross: 20, taxRate: "none", linked: true, smallBusiness: false };

test("input tax needs an invoice, reverse charge and small businesses do not", () => {
  assert.equal(needsInvoice({ ...expense, taxRate: "19" }), true);
  assert.equal(needsInvoice({ ...expense, taxRate: "reverse-charge" }), false);
  assert.equal(needsInvoice({ ...expense, taxRate: "19", smallBusiness: true }), false);
  assert.equal(needsInvoice({ ...expense, side: "in", taxRate: "19" }), false);
});

test("hints say where an own proof does not suffice", () => {
  assert.deepEqual(selfProofHints(expense), []);
  assert.match(selfProofHints({ ...expense, category: "bank" })[0], /Kontoauszug/);
  assert.match(
    selfProofHints({ ...expense, category: "bewirtung" })[0],
    /reicht ein Eigenbeleg nicht/,
  );
  assert.match(selfProofHints({ ...expense, gross: 300 })[0], /Anschrift/);
  assert.match(selfProofHints({ ...expense, side: "in", kind: "legacy" })[0], /Rechnung/);
  assert.deepEqual(selfProofHints({ ...expense, side: "in", kind: "other" }), []);
  assert.equal(selfProofLabel("Beleg verloren"), "Eigenbeleg: Beleg verloren");
});

test("mails name their sender and the attached invoice", () => {
  const mail = { subject: "", fromName: "", fromAddress: "a@b.de", date: "", attachments: null };
  assert.ok(isMail("Rechnung.EML") && !isMail("eml.pdf"));
  assert.equal(mailPartner(mail), "a@b.de");
  assert.equal(mailAttachmentHint(mail, "out"), "");
  mail.attachments = [
    { name: "logo.png", invoice: false },
    { name: "R1.pdf", invoice: true },
  ];
  assert.match(mailAttachmentHint(mail, "out"), /R1\.pdf.*Prüfen & hinzufügen/);
  assert.match(mailAttachmentHint(mail, "in"), /R1\.pdf/);
});

test("text pieces at one height are one line, top to bottom", () => {
  assert.deepEqual(
    textLines([
      { str: "190,00", x: 400, y: 100 },
      { str: "USt 19 %", x: 50, y: 101 },
      { str: " ", x: 1, y: 300 },
      { str: "Rechnung", x: 50, y: 500 },
    ]),
    ["Rechnung", "USt 19 % 190,00"],
  );
});
