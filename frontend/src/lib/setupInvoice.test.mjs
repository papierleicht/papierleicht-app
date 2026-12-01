import test from "node:test";
import assert from "node:assert/strict";
import { applySetupInvoice, partyLine, takenLines } from "./setupInvoice.ts";

const address = { street: "", additional: "", postcode: "", city: "", country: "DE" };
const company = () => ({
  name: "",
  contactName: "",
  email: "",
  phone: "",
  vatId: "",
  taxNumber: "",
  iban: "",
  bic: "",
  bankName: "",
  paymentMeansCode: "",
  smallBusiness: false,
  taxStatusUnclear: true,
  address: { ...address },
});
const invoice = (over = {}) => ({
  number: "2026-001",
  issueDate: "2026-12-01",
  next: "2026-002",
  taxStatus: "standard",
  company: {
    ...company(),
    name: "Muster Studio",
    iban: "DE02120300000000202051",
    paymentMeansCode: "58",
    address: { ...address, street: "Musterstraße 1", postcode: "12345", city: "Musterstadt" },
  },
  customer: { name: "Beispielkunde GmbH", address: { ...address, city: "Beispielstadt" } },
  ...over,
});

test("an invoice fills in what it says and keeps what was entered", () => {
  const c = { ...company(), phone: "0611 1", name: "Alt" };
  applySetupInvoice(c, invoice());
  assert.equal(c.name, "Muster Studio");
  assert.equal(c.phone, "0611 1");
  assert.equal(c.address.city, "Musterstadt");
  assert.equal(c.taxStatusUnclear, false);
  assert.equal(c.smallBusiness, false);
});

test("without a word on VAT the question stays open", () => {
  const c = { ...company(), smallBusiness: true };
  applySetupInvoice(c, invoice({ taxStatus: "" }));
  assert.equal(c.smallBusiness, true);
  assert.equal(c.taxStatusUnclear, true);
});

test("an unusual payment is not taken as the usual one", () => {
  const c = { ...company(), paymentMeansCode: "58" };
  const other = invoice();
  other.company.paymentMeansCode = "48";
  applySetupInvoice(c, other);
  assert.equal(c.paymentMeansCode, "58");
});

test("the overview names only what comes along", () => {
  const taken = { path: "/x.pdf", invoice: invoice(), customer: true, number: true };
  assert.deepEqual(takenLines(taken), [
    "2026-001 kommt in den Altbestand",
    "Kunde Beispielkunde GmbH",
    "Weiter mit Nummer 2026-002",
  ]);
  assert.equal(takenLines({ ...taken, customer: false, number: false }).length, 1);
  assert.equal(takenLines({ ...taken, invoice: invoice({ next: "" }) }).length, 2);
  assert.equal(partyLine(invoice().customer), "Beispielkunde GmbH, Beispielstadt");
});
