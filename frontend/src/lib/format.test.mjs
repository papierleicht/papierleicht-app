import test from "node:test";
import assert from "node:assert/strict";
import {
  amountLabel,
  dateLabel,
  dateTimeLabel,
  localToday,
  minorAmountLabel,
  monthNames,
  plainDecimal,
  sizeLabel,
} from "./format.ts";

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

test("amounts carry their currency and never show a broken number", () => {
  assert.equal(amountLabel("1234.50"), "1.234,50\u00a0€");
  assert.equal(amountLabel(-0.5), "-0,50\u00a0€");
  assert.equal(amountLabel("119.00", "USD"), "119,00\u00a0$");
  assert.equal(amountLabel("10.00", ""), "10,00\u00a0€");
  assert.equal(amountLabel("10.00", "Taler"), "10.00 Taler");
  for (const value of ["", "abc", NaN, Infinity]) assert.equal(amountLabel(value), "—");
});

test("bank amounts come in the smallest unit of their currency", () => {
  assert.equal(minorAmountLabel(123450), "1.234,50\u00a0€");
  assert.equal(minorAmountLabel(5000, "JPY"), "5.000\u00a0¥");
  assert.equal(minorAmountLabel(100, "??"), "100 ?? (kleinste Einheit)");
  assert.match(minorAmountLabel(Number.MAX_SAFE_INTEGER + 1), /außerhalb/);
});

test("sizes read the same for files, receipts and backups", () => {
  assert.equal(sizeLabel(10), "1 KB");
  assert.equal(sizeLabel(48 * 1024), "48 KB");
  assert.equal(sizeLabel(1.5 * 1024 ** 2), "1,5 MB");
  assert.equal(sizeLabel(25 * 1024 ** 3), "25 GB");
});

test("months and moments are German", () => {
  assert.deepEqual([monthNames.length, monthNames[2]], [12, "März"]);
  assert.match(dateTimeLabel("2026-12-27T17:17:00"), /^27\.12\.2026, 17:17$/);
  assert.equal(dateTimeLabel(""), "—");
});
