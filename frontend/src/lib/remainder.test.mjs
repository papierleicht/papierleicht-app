import assert from "node:assert/strict";
import test from "node:test";
import {
  groupLabel,
  netAmount,
  remainderGroups,
  remainderOf,
  openAdvancesHint,
  remainderOpenNotice,
  restLine,
  totalHint,
  totalLabel,
} from "./remainder.ts";

const group = (basis, rate = "19.00") => ({ category: "S", rate, basis, tax: "0" });
const advance = (id, gross, received, groups) => ({ id, gross, received, groups });

test("the groups of the chosen advances come with the net they received", () => {
  const advances = [
    advance("a", "3570.00", "3570.00", [group("3000.00")]),
    advance("b", "2380.00", "0.00", [group("2000.00")]),
    advance("c", "1070.00", "1070.00", [group("1000.00", "7.00")]),
  ];
  const groups = remainderGroups(advances, new Set(["a", "b", "c"]));
  assert.deepEqual(
    groups.map((g) => [g.rate, g.received]),
    [
      ["19", 3000],
      ["7", 1000],
    ],
  );
  assert.equal(remainderGroups(advances, new Set(["b"]))[0].received, 0);
  assert.deepEqual(remainderGroups(advances, new Set()), []);
});

test("a Skonto counts as settled, never more than the advance", () => {
  const withSkonto = { ...advance("a", "3570.00", "3498.60", [group("3000.00")]), skonto: "71.40" };
  const [g] = remainderGroups([withSkonto], new Set(["a"]));
  assert.equal(g.received, 2940);
  assert.equal(g.skonto, 60);
  assert.equal(remainderOf(10000, g.received + g.skonto), 7000);
  const odd = { ...advance("b", "1190.00", "1190.00", [group("1000.00")]), skonto: "20.00" };
  assert.equal(remainderGroups([odd], new Set(["b"]))[0].skonto, 0);
});

test("a part payment counts its share of the net", () => {
  const groups = remainderGroups(
    [advance("a", "3570.00", "1190.00", [group("3000.00")])],
    new Set(["a"]),
  );
  assert.equal(groups[0].received, 1000);
});

test("a typed amount is read the German way and never negative", () => {
  assert.equal(netAmount("10.000,50"), 10000.5);
  assert.equal(netAmount("10000.5"), 10000.5);
  assert.equal(netAmount(""), null);
  assert.equal(netAmount("viel"), null);
  assert.equal(netAmount("-5"), null);
});

test("the remainder is the supply less what came in, to the cent", () => {
  assert.equal(remainderOf(10000, 3000), 7000);
  assert.equal(remainderOf(1000.1, 0.3), 999.8);
  assert.equal(remainderOf(2000, 3000), -1000);
});

test("groups are named the way the user reads them", () => {
  assert.equal(groupLabel({ category: "S", rate: "19" }), "19 % Umsatzsteuer");
  assert.equal(groupLabel({ category: "S", rate: "7.5" }), "7,5 % Umsatzsteuer");
  assert.equal(
    groupLabel({ category: "AE", rate: "0" }),
    "Steuerschuld beim Empfänger (§ 13b UStG)",
  );
  assert.equal(groupLabel({ category: "E", rate: "0" }), "Steuerfrei");
});

test("an advance not paid in full is named: its open part is in the rest", () => {
  const advances = [
    { id: "a", number: "AN-1", open: "0.00" },
    { id: "b", number: "AN-2", open: "2380.00" },
    { id: "c", number: "AN-3", open: "100.50" },
  ];
  assert.equal(remainderOpenNotice(advances, new Set(["a"])), "");
  const one = remainderOpenNotice(advances, new Set(["a", "b"]));
  assert.match(one, /^AN-2 ist noch nicht ganz bezahlt \(2\.380,00\s€ offen\)\./);
  assert.match(one, /nicht mehr gesondert/);
  assert.match(
    remainderOpenNotice(advances, new Set(["b", "c"])),
    /^AN-2, AN-3 sind .*2\.480,50\s€ offen/,
  );
});

test("a new invoice for a customer with open advances points to the remainder", () => {
  const open = [
    { id: "a", number: "AN-1", received: "3391.50", skonto: "178.50", writtenOff: "" },
    { id: "b", number: "AN-2", received: "0.00" },
    { id: "c", number: "AN-3", received: "0.00", writtenOff: "1190.00" },
  ];
  const hint = openAdvancesHint(" Bauherr Meier ", open);
  assert.match(
    hint,
    /^Für Bauherr Meier gibt es Anzahlungsrechnungen, die noch keine Rechnung abgerechnet hat: AN-1 \(3\.391,50\s€ bezahlt, 178,50\s€ Skonto\), AN-2 \(noch nicht bezahlt\)\./,
  );
  assert.doesNotMatch(hint, /AN-3/);
  assert.match(hint, /„Rest abrechnen“/);
  assert.match(
    openAdvancesHint("", [open[1]]),
    /^Für diesen Kunden gibt es eine Anzahlungsrechnung,/,
  );
  assert.equal(openAdvancesHint("Meier", [open[2]]), "");
  assert.equal(openAdvancesHint("Meier", []), "");
});

test("the field asks for the price of the whole order", () => {
  assert.equal(
    totalLabel({ category: "S", rate: "19.00" }, false),
    "Gesamtpreis des Auftrags, netto",
  );
  assert.equal(
    totalLabel({ category: "S", rate: "7.00" }, true),
    "Gesamtpreis mit 7,00 % Umsatzsteuer, netto",
  );
  assert.equal(totalLabel({ category: "E", rate: "0.00" }, true), "Gesamtpreis steuerfrei, netto");
  assert.equal(
    totalLabel({ category: "AE", rate: "0.00" }, true),
    "Gesamtpreis mit Steuerschuld beim Empfänger (§ 13b UStG), netto",
  );
});

test("an order without Umsatzsteuer has one price, not a net one", () => {
  const free = { key: "E|0.00", category: "E", rate: "0.00", received: 1000, skonto: 0 };
  const taxed = { key: "S|19.00", category: "S", rate: "19.00", received: 1000, skonto: 20 };
  assert.equal(totalLabel(free, false), "Gesamtpreis des Auftrags");
  assert.equal(
    totalHint([free]),
    "Trage den Preis des ganzen Auftrags ein, so wie er ohne Anzahlungen wäre. Die Anzahlungen zieht die App selbst ab.",
  );
  assert.match(totalHint([free, taxed]), /ohne Umsatzsteuer/);
  // Amounts carry a no-break space before the currency.
  const plain = (text) => text.replace(/\u00a0/g, " ");
  assert.equal(
    plain(restLine(free, 9000)),
    "Rest: 9.000,00 € nach 1.000,00 € bezahlter Anzahlung.",
  );
  assert.equal(
    plain(restLine(taxed, 9000)),
    "Rest: 9.000,00 € ohne Umsatzsteuer, nach 1.000,00 € bezahlter Anzahlung und 20,00 € Skonto.",
  );
  assert.equal(restLine(taxed, -1), "Die Anzahlungen sind höher als die Leistung.");
});
