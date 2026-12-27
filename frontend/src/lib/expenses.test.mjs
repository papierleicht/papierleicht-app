import test from "node:test";
import assert from "node:assert/strict";
import {
  assetTreatment,
  parseUsefulLife,
  attachmentType,
  elsterValue,
  intraCommunityHint,
  isIntraCommunity,
  isReverseCharge,
  normalizeAmount,
  paidLabels,
  paidOptions,
  reverseChargeHint,
  specialTaxRates,
  splitGross,
  suggestsIntraCommunity,
  taxRates,
  usefulLives,
} from "./expenses.ts";

test("gross amounts split like the Go side", () => {
  assert.deepEqual(splitGross("119,00", "19"), { net: 100, tax: 19 });
  assert.deepEqual(splitGross("10.70", "7"), { net: 10, tax: 0.7 });
  assert.deepEqual(splitGross("1.190,00", "19"), { net: 1000, tax: 190 });
  assert.deepEqual(splitGross("50", "none"), { net: 50, tax: 0 });
  assert.deepEqual(splitGross("500", "reverse-charge-eu"), { net: 500, tax: 0 });
  // Restaurant bill: 59,50 € drinks at 19 %, 42,80 € food at 7 %.
  assert.deepEqual(splitGross("102,30", "mixed", "42,80"), { net: 90, tax: 12.3 });
  assert.equal(splitGross("102,30", "mixed", ""), null);
  assert.equal(splitGross("102,30", "mixed", "102,30"), null);
  assert.equal(splitGross("", "19"), null);
  assert.equal(splitGross("-3", "19"), null);
  assert.equal(normalizeAmount("1.190,5"), "1190.50");
  assert.equal(normalizeAmount("1.500"), "1500.00");
  assert.equal(normalizeAmount("12.5"), "12.50");
  assert.deepEqual(splitGross("1.190", "19"), { net: 1000, tax: 190 });
  assert.equal(normalizeAmount("abc"), "");
});

test("reverse-charge receipts name the tax owed", () => {
  assert.equal(isReverseCharge("reverse-charge-eu"), true);
  assert.equal(isReverseCharge("reverse-charge"), true);
  assert.equal(isReverseCharge("none"), false);
  assert.match(
    reverseChargeHint(500, "reverse-charge-eu", true),
    /Google.*95,00\s€ Umsatzsteuer, die du zahlst.*Kleinunternehmer nicht ab/,
  );
  assert.match(
    reverseChargeHint(500, "reverse-charge-eu", false),
    /Dienstleistung aus der EU.*95,00\s€ Umsatzsteuer.*Vorsteuer ab, unterm Strich 0 €/,
  );
  assert.match(
    reverseChargeHint(500, "reverse-charge", false),
    /^Leistung von außerhalb der EU: Die App meldet 95,00\s€/,
  );
  // Every rate stays readable in the closed field of a narrow dialog.
  for (const r of [...taxRates, ...specialTaxRates]) assert.ok(r.label.length <= 30, r.label);
});

test("goods from another EU country are an acquisition, not § 13b", () => {
  // Special cases stay out of the common list.
  assert.equal(
    taxRates.some((r) => isIntraCommunity(r.id) || isReverseCharge(r.id)),
    false,
  );
  assert.deepEqual(
    specialTaxRates.map((r) => r.id),
    ["reverse-charge-eu", "reverse-charge", "intra-community", "intra-community-7"],
  );
  assert.deepEqual(splitGross("2000", "intra-community"), { net: 2000, tax: 0 });
  assert.equal(isIntraCommunity("intra-community"), true);
  assert.equal(isIntraCommunity("intra-community-7"), true);
  assert.equal(isIntraCommunity("reverse-charge-eu"), false);
  assert.equal(isReverseCharge("intra-community"), false);
  assert.equal(suggestsIntraCommunity("waren", "reverse-charge-eu"), true);
  assert.equal(suggestsIntraCommunity("asset", "reverse-charge-eu"), true);
  assert.equal(suggestsIntraCommunity("werbung", "reverse-charge-eu"), false);
  assert.equal(suggestsIntraCommunity("waren", "intra-community"), false);
  assert.match(
    intraCommunityHint(2000, "intra-community", false),
    /USt-IdNr.*380,00\s€ Umsatzsteuer.*Vorsteuer ab, unterm Strich 0 €/,
  );
  assert.match(intraCommunityHint(100, "intra-community-7", false), /7,00\s€ Umsatzsteuer/);
  assert.match(
    intraCommunityHint(500, "intra-community", true),
    /95,00\s€ Umsatzsteuer, die du zahlst.*Kleinunternehmer nicht ab/,
  );
});

test("purchases explain whether they are depreciated", () => {
  assert.match(assetTreatment(500, 5), /voll abgesetzt/);
  assert.match(assetTreatment(500, 0), /voll abgesetzt/);
  assert.match(assetTreatment(3000, 0), /Wähle/);
  assert.match(assetTreatment(2000, 1), /voll abgeschrieben/);
  assert.match(assetTreatment(3000, 3), /über 3 Jahre/);
});

test("useful lives follow the BMF letter and the AfA table", () => {
  const years = Object.fromEntries(usefulLives.map((l) => [l.label.split(",")[0], l.years]));
  assert.equal(years["Computer"], 1);
  assert.equal(years["Kamera"], 7);
  assert.ok(usefulLives.some((l) => l.years === 1 && l.label.includes("Drucker")));
  assert.equal(years["Büromöbel"], 13);
  assert.equal(years["Telefon"], 8);
  assert.equal(years["Photovoltaikanlage – 20 Jahre"], 20);
  assert.ok(!usefulLives.some((l) => l.years === 0));
  // The stored value is only the number of years, so each appears once.
  assert.equal(new Set(usefulLives.map((l) => l.years)).size, usefulLives.length);
  for (const l of usefulLives)
    assert.ok(l.label.endsWith(l.years === 1 ? "– 1 Jahr" : `– ${l.years} Jahre`), l.label);
});

test("ELSTER values use German decimals without grouping", () => {
  assert.equal(elsterValue("1234.5", true), "1234,50");
  assert.equal(elsterValue("1234", false), "1234");
  assert.equal(elsterValue("-12.30", true), "-12,30");
});

test("attachments accept PDFs and photos", () => {
  assert.equal(attachmentType("Beleg.PDF"), "application/pdf");
  assert.equal(attachmentType("foto.jpeg"), "image/jpeg");
  assert.equal(attachmentType("notiz.txt"), "");
});

test("a receipt can be settled by offset and the list names it", () => {
  assert.ok(paidOptions.some((o) => o.id === "offset" && o.label === "Verrechnet"));
  assert.equal(paidLabels.offset, "verrechnet");
  // Every way the store accepts has a label in the list.
  for (const o of paidOptions) if (o.id !== "open") assert.ok(paidLabels[o.id], o.id);
});

test("a useful life of its own is whole years from 1 to 50", () => {
  assert.equal(parseUsefulLife("10"), 10);
  assert.equal(parseUsefulLife(" 50 "), 50);
  for (const value of ["", "0", "51", "2.5", "2,5", "-3", "1e1", "zehn"])
    assert.equal(parseUsefulLife(value), 0, value);
});
