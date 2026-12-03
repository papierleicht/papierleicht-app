import test from "node:test";
import assert from "node:assert/strict";
import {
  plusHighlights,
  setupPlanSummary,
  setupPlusTiers,
  setupShopSummary,
} from "./setupOffers.ts";

test("setup offers link to the plans of the booking page", () => {
  assert.deepEqual(
    setupPlusTiers.map((tier) => tier.id),
    ["plus", "backup"],
  );
  assert.ok(setupPlusTiers[0].items.some((item) => item.startsWith("Bank automatisch verbinden")));
});

test("the review names the shop and plan answers", () => {
  const label = (id) => ({ shopify: "Shopify" })[id];
  assert.equal(setupShopSummary("", label), "Kein Online-Shop");
  assert.equal(setupShopSummary("shopify", label), "Shopify, verbinden direkt nach dem Start");
  assert.equal(setupPlanSummary(""), "Community, kostenlos");
  assert.equal(setupPlanSummary("backup"), "Plus mit Backup: Buchung im Browser geöffnet");
  const trial = "Plus (Probemonat) bis 30.12.2026, endet automatisch";
  assert.equal(setupPlanSummary("", trial), trial);
  assert.equal(setupPlanSummary("plus", trial), "Plus: Buchung im Browser geöffnet");
});

test("the free month advertises lines of the Plus card, not its own", () => {
  assert.equal(plusHighlights.length, 3);
  for (const line of plusHighlights) assert.ok(setupPlusTiers[0].items.includes(line), line);
  assert.ok(plusHighlights[0].startsWith("Bank automatisch verbinden"));
  assert.ok(plusHighlights.every((line) => line.length < 90));
});
