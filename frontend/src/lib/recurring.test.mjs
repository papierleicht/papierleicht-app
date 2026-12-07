import test from "node:test";
import assert from "node:assert/strict";
import {
  billsInAdvance,
  recurringBadgeClass,
  recurringDraftsLabel,
  recurringIntervalLabel,
  recurringPlansLabel,
  recurringRunMessage,
  recurringStatusLabel,
  repeatableInvoices,
} from "./recurring.ts";

test("recurring labels read as German", () => {
  assert.equal(recurringIntervalLabel("half-yearly"), "halbjährlich");
  assert.equal(recurringIntervalLabel("weekly"), "wöchentlich");
  assert.equal(recurringIntervalLabel("every-2-weeks"), "alle 2 Wochen");
  assert.equal(recurringIntervalLabel("every-4-weeks"), "alle 4 Wochen");
  assert.equal(recurringIntervalLabel("every-2-months"), "alle 2 Monate");
  assert.equal(recurringStatusLabel("active"), "Aktiv");
  assert.equal(recurringStatusLabel("paused"), "Pausiert");
  assert.equal(recurringStatusLabel("ended"), "Beendet");
  assert.equal(recurringBadgeClass("active"), "paid");
  assert.equal(recurringBadgeClass("ended"), "draft");
});

test("waiting drafts are counted in words", () => {
  assert.equal(recurringDraftsLabel(0), "");
  assert.equal(recurringDraftsLabel(1), "1 Entwurf wartet");
  assert.equal(recurringDraftsLabel(3), "3 Entwürfe warten");
  assert.match(recurringRunMessage(1), /Neuer Entwurf/);
  assert.match(recurringRunMessage(2), /2 neue Entwürfe/);
});

test("a period starting with or after the invoice counts as billed in advance", () => {
  assert.equal(billsInAdvance("2026-12-01", "2026-12-01"), true);
  assert.equal(billsInAdvance("2026-12-01", "2026-11-01"), false);
  assert.equal(billsInAdvance("", "2026-11-01"), false);
});

test("a plan starts from an issued invoice, not from a draft or a credit note", () => {
  const invoices = [
    { id: "a", status: "issued", gross: "119.00", number: "RE-1", customerName: "Café Morgenrot" },
    { id: "b", status: "draft", gross: "50.00", number: "", customerName: "Café Morgenrot" },
    { id: "c", status: "issued", gross: "-119.00", number: "RE-2", customerName: "Café Morgenrot" },
    { id: "d", status: "paid", gross: "80.00", number: "RE-3", customerName: "Nordlys Studio" },
    // A credit note of the app carries a positive amount; its kind tells it apart.
    {
      id: "e",
      status: "issued",
      gross: "119.00",
      number: "RE-4",
      customerName: "Café Morgenrot",
      kind: "credit-note",
    },
    {
      id: "f",
      status: "issued",
      gross: "20.00",
      number: "RE-5",
      customerName: "Café Morgenrot",
      kind: "corrected-invoice",
    },
  ];
  const ids = (query) => repeatableInvoices(invoices, query).map((i) => i.id);
  assert.deepEqual(ids(""), ["a", "d"]);
  assert.deepEqual(ids("  nordlys "), ["d"]);
  assert.deepEqual(ids("re-1"), ["a"]);
  assert.deepEqual(ids("gibt es nicht"), []);
});

test("the list counts its plans", () => {
  assert.equal(recurringPlansLabel(0), "0 Dauerrechnungen");
  assert.equal(recurringPlansLabel(1), "1 Dauerrechnung");
  assert.equal(recurringPlansLabel(3), "3 Dauerrechnungen");
});
