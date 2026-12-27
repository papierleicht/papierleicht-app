import test from "node:test";
import assert from "node:assert/strict";
import { allocate, suggestedAmount, typedCents } from "./allocation.ts";

test("an amount settles what is open and never more than that", () => {
  assert.deepEqual(allocate("617.61", "417.61", 20000), {
    total: 61761,
    done: 20000,
    now: 20000,
    open: 21761,
    over: 0,
  });
  assert.deepEqual(allocate("100.00", "100.00", 12000), {
    total: 10000,
    done: 0,
    now: 10000,
    open: 0,
    over: 2000,
  });
  assert.deepEqual(allocate("100", "0"), { total: 10000, done: 10000, now: 0, open: 0, over: 0 });
});

test("the first amount fits the booking and the invoice", () => {
  assert.equal(suggestedAmount("1000.00", "950.81"), "950,81");
  assert.equal(suggestedAmount("-200.00", "950.81"), "200,00");
  assert.equal(suggestedAmount("10", "0"), "0,00");
});

test("typed amounts are read the German way", () => {
  assert.equal(typedCents("1.234,50"), 123450);
  assert.equal(typedCents("1.500"), 150000);
  assert.equal(typedCents("12.5"), 1250);
  assert.equal(typedCents(""), 0);
  assert.equal(typedCents("abc"), 0);
  assert.equal(typedCents("-5"), 0);
});
