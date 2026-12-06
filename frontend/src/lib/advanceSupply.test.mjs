import assert from "node:assert/strict";
import test from "node:test";
import { asksForSupply, supplyText } from "./advanceSupply.ts";

const soll = { smallBusiness: false, taxBasis: "soll" };
const advance = {
  kind: "invoice",
  status: "issued",
  advancePayment: true,
  deliveryDate: "2026-06-15",
};

test("the day of the supply matters under Soll-Versteuerung only", () => {
  assert.equal(asksForSupply(advance, soll), true);
  assert.equal(asksForSupply(advance, { ...soll, taxBasis: "ist" }), false);
  assert.equal(asksForSupply(advance, { ...soll, smallBusiness: true }), false);
  assert.equal(asksForSupply(advance, null), false);
});

test("only issued advance invoices ask for it", () => {
  assert.equal(asksForSupply({ ...advance, advancePayment: false }, soll), false);
  assert.equal(asksForSupply({ ...advance, status: "draft" }, soll), false);
  assert.equal(asksForSupply({ ...advance, kind: "credit-note" }, soll), false);
});

test("an advance paid before its day asks nothing, a recorded day stays", () => {
  const paid = { ...advance, status: "paid", paidAt: "2026-03-10T09:00:00Z" };
  assert.equal(asksForSupply(paid, soll), false);
  assert.equal(asksForSupply({ ...paid, suppliedOn: "2026-06-15" }, soll), true);
  assert.equal(asksForSupply({ ...paid, paidAt: "2026-07-02T09:00:00Z" }, soll), true);
  assert.equal(asksForSupply({ ...paid, deliveryDate: "" }, soll), true);
});

test("an advance taken over by a remainder invoice asks nothing, a recorded day stays", () => {
  assert.equal(asksForSupply(advance, soll, true), false);
  assert.equal(asksForSupply({ ...advance, suppliedOn: "2026-06-15" }, soll, true), true);
});

test("without a day the card says when it is not needed", () => {
  const empty = supplyText("", (d) => d);
  assert.match(
    empty,
    /nur ein, wenn die Leistung fertig ist und du die Restrechnung erst später schreibst/,
  );
  assert.match(empty, /„Rest abrechnen“, brauchst du das nicht/);
  const beside = supplyText("", (d) => d, true);
  assert.match(beside, /^Nur nötig, wenn die Leistung fertig ist/);
  assert.ok(beside.length < empty.length / 2);
  assert.equal(
    supplyText("2026-06-20", () => "20.06.2026", true),
    supplyText("2026-06-20", () => "20.06.2026"),
  );
  assert.equal(
    supplyText("2026-06-20", () => "20.06.2026"),
    "Am 20.06.2026. Was bis dahin nicht bezahlt war, zählt seitdem zur Umsatzsteuer.",
  );
});
