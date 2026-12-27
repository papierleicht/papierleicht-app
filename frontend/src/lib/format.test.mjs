import test from "node:test";
import assert from "node:assert/strict";
import { dateLabel, localToday, plainDecimal } from "./format.ts";

test("today follows the local calendar day, not UTC", () => {
  // Shortly after midnight in Germany the UTC date is still the day before.
  const night = new Date(2026, 9, 28, 0, 30);
  assert.equal(localToday(night), "2026-10-28");
  assert.equal(dateLabel(localToday(night)), "28.10.2026");
});

test("a dot before three digits groups thousands, as people type it", () => {
  for (const [typed, plain] of [
    ["1.500", "1500"],
    ["12.500", "12500"],
    ["1.234.567", "1234567"],
    ["1.500,00", "1500.00"],
    ["1500", "1500"],
    ["12.5", "12.5"],
    ["10.70", "10.70"],
    ["0.125", "0.125"],
    ["-1.500", "-1500"],
    ["−1.500,50", "-1500.50"],
    ["", ""],
    ["abc", "abc"],
  ])
    assert.equal(plainDecimal(typed), plain, typed);
});
