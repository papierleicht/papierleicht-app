import test from "node:test";
import assert from "node:assert/strict";
import {
  awaitsBooking,
  fromSupplier,
  incomeFileType,
  incomeRates,
  incomeWay,
  openOfLegacy,
  overAssigned,
  overAssignedHint,
  similarIncomes,
} from "./incomes.ts";

test("small businesses are offered no tax on their own income", () => {
  assert.deepEqual(
    incomeRates("other", true).map((r) => r.id),
    ["exempt", "none"],
  );
  assert.deepEqual(
    incomeRates("legacy", false).map((r) => r.id),
    ["19", "7", "mixed", "exempt", "eu", "abroad", "none"],
  );
  // Money back from a supplier is split like the purchase.
  assert.deepEqual(
    incomeRates("refund", true).map((r) => r.id),
    ["19", "7", "mixed", "none"],
  );
});

test("only money from suppliers reduces expenses", () => {
  assert.equal(fromSupplier("refund"), true);
  assert.equal(fromSupplier("return"), true);
  assert.equal(fromSupplier("legacy"), false);
  assert.equal(fromSupplier("other"), false);
});

test("proofs are documents, photos or e-invoices", () => {
  assert.equal(incomeFileType("RE-1.PDF"), "application/pdf");
  assert.equal(incomeFileType("rechnung.xml"), "application/xml");
  assert.equal(incomeFileType("liste.xlsx"), "");
});

test("the open rest of an archived invoice needs its amount", () => {
  assert.equal(openOfLegacy("119.00", "19.00"), 100);
  assert.equal(openOfLegacy("", "0.00"), null);
});

test("warns when more is assigned to an archived invoice than it is worth", () => {
  assert.equal(overAssigned("100.00", "", "100.00"), 0);
  assert.equal(overAssigned("100.00", "60", "50.00"), 10);
  assert.equal(overAssigned("", "", "50.00"), 0);
  assert.match(overAssignedHint("100.00", "60", "50.00"), /40,00.*10,00/);
  assert.match(overAssignedHint("100.00", "100", "50.00"), /schon ganz zugeordnet/);
  assert.equal(overAssignedHint("100.00", "", "90.00"), "");
});

test("offers customers abroad and sold assets where they fit", () => {
  const ids = (kind, small) => incomeRates(kind, small).map((r) => r.id);
  assert.ok(ids("other", false).includes("eu") && ids("other", false).includes("abroad"));
  assert.ok(!ids("other", true).includes("eu") && !ids("asset", false).includes("eu"));
  assert.deepEqual(ids("asset", true), ["exempt"]);
  assert.equal(incomeFileType("Mail.EML"), "message/rfc822");
});

test("an income by hand waits for its booking only when it came by bank", () => {
  const x = { bookingId: "", date: "2026-02-03", gross: "119.00" };
  assert.equal(incomeWay(x), "bank");
  assert.equal(awaitsBooking(x), true);
  assert.equal(awaitsBooking({ ...x, paidWith: "cash" }), false);
  assert.equal(awaitsBooking({ ...x, bookingId: "b" }), false);
  assert.equal(awaitsBooking({ ...x, cancelledAt: "2026-02-04" }), false);
  assert.equal(incomeWay({ bookingId: "b", paidWith: "cash" }), "bank");
});

test("the same day and amount may be the same money", () => {
  const list = [
    { bookingId: "b", date: "2026-02-03", gross: "119.00" },
    { bookingId: "", date: "2026-02-03", gross: "119.00", cancelledAt: "2026-02-04" },
    { bookingId: "", date: "2026-02-04", gross: "119.00" },
  ];
  assert.equal(similarIncomes(list, "2026-02-03", "119").length, 1);
  assert.equal(similarIncomes(list, "2026-02-03", "118.00").length, 0);
  assert.equal(similarIncomes(list, "", "119.00").length, 0);
});
