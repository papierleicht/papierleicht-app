import test from "node:test";
import assert from "node:assert/strict";
import { completeDateInput, parseDateInput, shiftDate, showDateInput } from "./dateInput.ts";

const today = "2026-11-29";

test("dates are read the way people type and paste them", () => {
  for (const text of [
    "29.11.2026",
    "29.11.26",
    "29.11.",
    "29.11",
    "29112026",
    "291126",
    "29/11/2026",
    "29-11-2026",
    "29 11 26",
    " 29. 11. 2026 ",
    "29,11,2026",
    "2026-11-29",
    "2026-11-29T10:00:00Z",
    "heute",
  ])
    assert.equal(parseDateInput(text, today), "2026-11-29", text);
  assert.equal(parseDateInput("1.2.26", today), "2026-02-01");
  assert.equal(parseDateInput("gestern", "2026-03-01"), "2026-02-28");
  assert.equal(parseDateInput("1.1.98", today), "1998-01-01");
  assert.equal(parseDateInput("1.1.55", today), "2055-01-01");
});

test("what is no date stays empty", () => {
  for (const text of [
    "",
    "31.02.2026",
    "29.13.2026",
    "abc",
    "29",
    "0.1.2026",
    "29.11.20266",
    "1.1.1800",
  ])
    assert.equal(parseDateInput(text, today), "", text);
  assert.equal(parseDateInput("29.02.2028", today), "2028-02-29");
});

test("only a complete date is taken over while typing", () => {
  assert.equal(completeDateInput("29.11.2026"), true);
  assert.equal(completeDateInput("29.11.20"), false);
  assert.equal(completeDateInput("29.1"), false);
  assert.equal(completeDateInput("2026-11-29"), true);
});

test("dates show in German and move by days", () => {
  assert.equal(showDateInput("2026-11-29"), "29.11.2026");
  assert.equal(showDateInput(""), "");
  assert.equal(shiftDate("2026-12-31", 1), "2027-01-01");
});
