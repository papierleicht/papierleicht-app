import test from "node:test";
import assert from "node:assert/strict";
import {
  splitProblem,
  splitSummary,
  suggestSplit,
  suggestTaxYear,
  suggestTreatment,
  treatmentEffect,
  treatmentKinds,
  treatmentLabels,
} from "./treatments.ts";

test("payments to the tax office are recognised by their purpose", () => {
  assert.equal(suggestTreatment("Finanzamt Musterstadt", "Umsatzsteuer Oktober 2026"), "vat");
  assert.equal(suggestTreatment("FINANZAMT LEIPZIG II", "Erstattung USt 2025"), "vat");
  assert.equal(suggestTreatment("Finanzkasse", "Einkommensteuer-Vorauszahlung"), "tax");
  assert.equal(suggestTreatment("Stadt Musterstadt", "Gewerbesteuer Q4"), "tradetax");
  assert.equal(suggestTreatment("Stadtkasse", "GewSt 2025 Bescheid vom 03.11.2026"), "tradetax");
  assert.equal(suggestTreatment("Finanzamt Musterstadt", "Verspätungszuschlag"), "");
  assert.equal(suggestTreatment("Kunde", "Rechnung inkl. Umsatzsteuer"), "");
  // The Finanzkassen abbreviate.
  assert.equal(suggestTreatment("Finanzkasse Musterstadt", "STEUERNR 123 EINK.ST 4VJ.26"), "tax");
  assert.equal(suggestTreatment("Finanzkasse Musterstadt", "STEUERNR 123 UMS.ST NOV.26"), "vat");
  assert.equal(suggestTreatment("Stadtkasse", "GEW.ST 4.VJ.26"), "tradetax");
});

const finanzkasse = "STEUERNR 123/456/78910 EINK.ST 4VJ.26 2.910,00EUR UMS.ST NOV.26 1.284,57EUR";

test("a debit of several taxes is suggested as split by its purpose", () => {
  assert.deepEqual(suggestSplit("Finanzkasse Musterstadt", finanzkasse, -419457, "2026-12-15"), [
    { kind: "tax", amount: "2910,00", taxYear: 2026 },
    { kind: "vat", amount: "1284,57", taxYear: 0 },
  ]);
  // Einkommensteuer and Solidaritätszuschlag of one year are one part.
  assert.deepEqual(
    suggestSplit(
      "Finanzamt Mainz",
      "EST 4.VJ.2026 1.000,00 EUR SOLZ 4.VJ.2026 55,00 EUR UST 10.26 245,50 EUR",
      -130050,
      "2026-12-10",
    ),
    [
      { kind: "tax", amount: "1055,00", taxYear: 2026 },
      { kind: "vat", amount: "245,50", taxYear: 0 },
    ],
  );
  // The amounts do not add up to the booking.
  assert.equal(suggestSplit("Finanzkasse", finanzkasse, -419400, "2026-12-15"), null);
  // A tax without its own amount.
  assert.equal(
    suggestSplit("Finanzkasse", "EINK.ST 4VJ.26 UMS.ST NOV.26 4.194,57EUR", -419457, "2026-12-15"),
    null,
  );
  // One tax only needs no split.
  assert.equal(
    suggestSplit("Finanzkasse", "UMS.ST NOV.26 1.284,57EUR", -128457, "2026-12-15"),
    null,
  );
  // Not from a tax office.
  assert.equal(suggestSplit("Steuerbüro Huber", "Honorar", -10000, "2026-12-15"), null);
  assert.equal(suggestSplit("Kunde", finanzkasse, -419457, "2026-12-15"), null);
});

test("a split booking names its parts", () => {
  assert.equal(
    splitSummary([
      { kind: "tax", amount: "2910.00", taxYear: 2026 },
      { kind: "vat", amount: "1284.57" },
    ]),
    "Private Steuer (z. B. Einkommensteuer) 2.910,00\u00a0€ für 2026, Umsatzsteuer an oder vom Finanzamt 1.284,57\u00a0€",
  );
});

test("a split must add up to the booking", () => {
  const money = (cents) => `${(cents / 100).toFixed(2).replace(".", ",")} €`;
  assert.equal(
    splitProblem([{ amount: "4194,57" }], -419457, money),
    "Teile den Bankumsatz in mindestens zwei Teile.",
  );
  assert.equal(
    splitProblem([{ amount: "2910" }, { amount: "" }], -419457, money),
    "Gib für jeden Teil einen Betrag ein.",
  );
  assert.equal(
    splitProblem([{ amount: "2910" }, { amount: "1200" }], -419457, money),
    "Es fehlen noch 84,57 €.",
  );
  assert.equal(
    splitProblem([{ amount: "2.910,00" }, { amount: "1600" }], -419457, money),
    "Die Teile sind 315,43 € zu hoch.",
  );
  assert.equal(splitProblem([{ amount: "2.910,00" }, { amount: "1284,57" }], -419457, money), "");
});

test("only Umsatzsteuer counts in the figures", () => {
  for (const kind of Object.keys(treatmentLabels))
    assert.equal(/EÜR/.test(treatmentEffect(kind)), kind === "vat");
});

test("freelancers are not offered the trade tax", () => {
  assert.equal(treatmentKinds(false).length, Object.keys(treatmentLabels).length);
  assert.ok(!treatmentKinds(true).some(([kind]) => kind === "tradetax"));
  // The label stays for bookings already classified.
  assert.ok(treatmentLabels.tradetax);
});

test("a tax payment is suggested for the year its purpose names", () => {
  assert.equal(suggestTaxYear("", "2027-03-01"), 2027);
  assert.equal(suggestTaxYear("ESt 2025 Abschlusszahlung", "2027-03-01"), 2025);
  assert.equal(suggestTaxYear("EST-VZ 1.VJ 2027 STNR 12/345/67890", "2027-03-01"), 2027);
  assert.equal(suggestTaxYear("Gewerbesteuer-Vorauszahlung 2027", "2026-12-28"), 2027);
  // Two years without a tax before them: the booking date decides.
  assert.equal(suggestTaxYear("Bescheid vom 15.02.2027 fuer 2025", "2027-03-01"), 2027);
  assert.equal(suggestTaxYear("Kassenzeichen 2099 4711", "2027-03-01"), 2027);
  // The Finanzkassen write two digits.
  assert.equal(suggestTaxYear("EINK.ST 4VJ.26 2.910,00EUR", "2026-12-15"), 2026);
  assert.equal(suggestTaxYear("EINK.ST 25 NACHZAHLUNG", "2027-05-02"), 2025);
  assert.equal(suggestTaxYear("ESt 12/345/67890", "2027-03-01"), 2027);
});
