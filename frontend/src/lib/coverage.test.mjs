import test from "node:test";
import assert from "node:assert/strict";
import { cashOnHand } from "./coverage.ts";

const figure = (available, amount, entries) => ({
  label: "Bargeld in der Kasse",
  area: "liquiditaet",
  explanation: "",
  amount,
  available,
  incomplete: false,
  entries,
});

test("without a module there is no cash", () => {
  assert.deepEqual(cashOnHand({}), { amount: 0, latest: "", entries: [] });
  assert.deepEqual(cashOnHand({ cashBalance: figure(false, "0.00", []) }), {
    amount: 0,
    latest: "",
    entries: [],
  });
});

test("cash counts with its newest day", () => {
  const entries = [
    { kind: "cash", id: "kasse:1", date: "2026-12-04", label: "Kasse", amount: "350.50" },
    { kind: "cash", id: "kasse:2", date: "2026-12-05", label: "Wechselgeld", amount: "100.00" },
  ];
  assert.deepEqual(cashOnHand({ cashBalance: figure(true, "450.50", entries) }), {
    amount: 450.5,
    latest: "2026-12-05",
    entries,
  });
});

test("a module that could not report leaves no cash", () => {
  assert.deepEqual(cashOnHand({ cashBalance: figure(true, "0.00", []) }), {
    amount: 0,
    latest: "",
    entries: [],
  });
});
