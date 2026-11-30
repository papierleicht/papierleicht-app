import test from "node:test";
import assert from "node:assert/strict";
import {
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
  assert.equal(suggestTreatment("Finanzamt Musterstadt", "Verspätungszuschlag"), "");
  assert.equal(suggestTreatment("Kunde", "Rechnung inkl. Umsatzsteuer"), "");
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
