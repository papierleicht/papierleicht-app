import test from "node:test";
import assert from "node:assert/strict";
import {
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
