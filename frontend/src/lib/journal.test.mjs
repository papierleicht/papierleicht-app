import test from "node:test";
import assert from "node:assert/strict";
import {
  filterJournal,
  isTask,
  journalChoices,
  journalState,
  journalSums,
  journalYears,
  knownGroup,
  reviewHint,
} from "./journal.ts";

const row = (over) => ({
  kind: "expense",
  group: "out",
  category: "Software & IT",
  account: "DE1",
  partner: "Laden",
  text: "",
  number: "B-1",
  date: "2026-10-02",
  amount: "-50.00",
  currency: "EUR",
  proof: "document",
  ...over,
});
const rows = [
  row({}),
  row({
    kind: "payment",
    group: "in",
    category: "Kundenrechnung",
    amount: "400.00",
    partner: "Kunde",
  }),
  row({
    kind: "treatment",
    group: "out",
    category: "Umsatzsteuer (Finanzamt)",
    amount: "-190.00",
    proof: "",
  }),
  row({
    kind: "treatment",
    group: "other",
    category: "Privat",
    amount: "-70.00",
    account: "DE2",
    proof: "",
  }),
  row({
    kind: "open",
    group: "open",
    category: "Nicht zugeordnet",
    amount: "-20.00",
    proof: "",
  }),
  row({ amount: "-9.00", proof: "" }),
];
const all = { group: "", category: "", account: "", query: "" };

test("one list, filtered by what the entries are", () => {
  const count = (filter) => filterJournal(rows, { ...all, ...filter }).length;
  assert.equal(count({}), 6);
  assert.equal(count({ group: "in" }), 1);
  // Umsatzsteuer paid to the tax office is found among the expenses.
  assert.equal(count({ group: "out" }), 3);
  assert.equal(count({ group: "other" }), 1);
  assert.equal(count({ group: "open" }), 1);
  assert.equal(count({ group: "noproof" }), 1);
  assert.equal(count({ account: "DE2" }), 1);
  assert.equal(count({ category: "Umsatzsteuer (Finanzamt)" }), 1);
  assert.equal(count({ query: "190,00" }), 1);
  assert.equal(count({ query: "02.10.2026" }), 6);
});

test("sums count every movement of the list", () => {
  assert.deepEqual(journalSums(rows), { income: 400, expenses: 249 });
});

test("states and choices read like the rest of the app", () => {
  assert.equal(journalState(rows[4]).title, "Nicht zugeordnet");
  assert.equal(journalState(rows[5]).description, "Software & IT · ohne Beleg");
  assert.equal(journalState(rows[2]).title, "Ausgabe");
  assert.equal(journalState(row({ kind: "income", amount: "59.50" })).title, "Erstattung");
  assert.deepEqual(journalChoices(rows, "account"), ["DE1", "DE2"]);
});

test("what waits for the user is found whatever the period", () => {
  assert.equal(isTask("open"), true);
  assert.equal(isTask("noproof"), true);
  assert.equal(isTask(""), false);
  assert.equal(isTask("out"), false);
  // A group remembered from an older version is gone.
  assert.equal(knownGroup("unpaid"), "");
  assert.equal(knownGroup("open"), "open");
  assert.equal(knownGroup(undefined), "");
});

test("a booking to assign says what the app found for it", () => {
  const invoice = (number) => ({ invoice: { number } });
  assert.deepEqual(reviewHint({ suggestions: [invoice("RE-7")] }), {
    title: "Rechnung gefunden",
    description: "RE-7 · bitte prüfen",
  });
  assert.equal(
    reviewHint({ suggestions: [invoice("RE-7"), invoice("RE-8")] }).description,
    "bitte prüfen",
  );
  // A probable duplicate is named first: it must not be assigned again.
  assert.equal(
    reviewHint({ twin: { source: "bank" }, suggestions: [invoice("RE-7")] }).title,
    "Wahrscheinlich doppelt",
  );
  assert.equal(reviewHint({ incomes: [{ reasons: ["Betrag"] }] }).title, "Einnahme gefunden");
  assert.equal(reviewHint({ incomes: [{ reasons: [] }] }).title, "Nicht zugeordnet");
  const hint = reviewHint({ suggestions: [invoice("RE-7")] });
  assert.equal(journalState(rows[4], hint).title, "Rechnung gefunden");
  // Only a booking still open takes the hint.
  assert.equal(journalState(rows[0], hint).title, "Ausgabe");
});

test("years reach back to the first entry", () => {
  assert.deepEqual(journalYears(2026, 2026), [2026]);
  assert.deepEqual(journalYears(2026, 2019), [2026, 2025, 2024, 2023, 2022, 2021, 2020, 2019]);
  assert.deepEqual(journalYears(2026, 0), [2026]);
  assert.deepEqual(journalYears(2026, 2027), [2026]);
});
