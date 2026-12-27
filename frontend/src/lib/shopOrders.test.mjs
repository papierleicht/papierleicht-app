import test from "node:test";
import assert from "node:assert/strict";
import {
  shopImportDate,
  shopOrderState,
  shopOrderReviewReason,
  shopDate,
  shopPaymentLabel,
  shopUploadLabel,
} from "./shopOrders.ts";
import { amountLabel } from "./format.ts";

test("a linked invoice remains openable when a changed order also needs review", () => {
  assert.equal(
    shopOrderState({ invoiceId: "invoice-1", reviewReason: "Bestellung geändert" }),
    "invoice",
  );
  assert.equal(shopOrderState({ invoiceId: "", reviewReason: "Steuerdaten fehlen" }), "review");
  assert.equal(shopOrderState({ invoiceId: "", reviewReason: "" }), "ready");
  assert.equal(
    shopOrderState({ invoiceId: "", reviewReason: "", conversionError: "Firmenadresse fehlt" }),
    "review",
  );
  assert.equal(
    shopOrderReviewReason({
      reviewReason: "Shopdaten fehlen",
      conversionError: "Firmenadresse fehlt",
    }),
    "Shopdaten fehlen",
  );
});

test("shop totals preserve the imported currency and reject malformed amounts", () => {
  assert.equal(amountLabel("119.00", "EUR"), "119,00\u00a0€");
  assert.match(amountLabel("119.00", "USD"), /119,00/);
  assert.notEqual(amountLabel("119.00", "USD"), amountLabel("119.00", "EUR"));
  for (const gross of ["", "NaN", "Infinity", "12 Euro"])
    assert.equal(amountLabel(gross, "EUR"), "—");
});

test("the initial import period is thirty local calendar days across month and year boundaries", () => {
  assert.equal(shopImportDate(new Date(2026, 9, 15, 12)), "2026-09-15");
  assert.equal(shopImportDate(new Date(2026, 0, 15, 12)), "2025-12-16");
});

test("shop calendar dates retain their source day while actual timestamps use the local timezone", () => {
  const originalTimezone = process.env.TZ;
  process.env.TZ = "Europe/Berlin";
  try {
    const lateOrder = "2026-10-15T23:30:00Z";
    assert.equal(shopDate(lateOrder, false, true), "15.10.2026");
    assert.equal(shopDate(lateOrder), "16.10.2026");
    assert.match(shopDate(lateOrder, true), /^16\.10\.2026/);
    assert.equal(shopDate("invalid", false, true), "—");
  } finally {
    if (originalTimezone === undefined) delete process.env.TZ;
    else process.env.TZ = originalTimezone;
  }
});

test("source review never presents an ambiguous payment as definitively open", () => {
  assert.equal(
    shopPaymentLabel({ paid: false, reviewReason: "Zahlungsstatus unklar" }),
    "Zahlung prüfen",
  );
  assert.equal(shopPaymentLabel({ paid: false, reviewReason: "" }), "Zahlung offen");
  assert.equal(
    shopPaymentLabel({ paid: true, reviewReason: "Bestellung geändert" }),
    "Bereits bezahlt",
  );
});

test("orders a shop has not released wait, and the upload state is shown", () => {
  assert.equal(
    shopOrderState({ invoiceId: "", reviewReason: "", awaitingRelease: true }),
    "waiting",
  );
  assert.equal(
    shopOrderState({ invoiceId: "", reviewReason: "Storniert", awaitingRelease: true }),
    "review",
  );
  assert.equal(shopUploadLabel({ upload: null }), null);
  assert.equal(shopUploadLabel({ upload: { number: "RE-1" } }), null);
  assert.deepEqual(shopUploadLabel({ upload: { sentAt: "2026-11-24T10:00:00Z" } }), {
    text: "Rechnung an den Shop übertragen",
    failed: false,
  });
  assert.deepEqual(shopUploadLabel({ upload: { error: "Der Shop ist nicht erreichbar." } }), {
    text: "Der Shop ist nicht erreichbar.",
    failed: true,
  });
});

test("an invoice the shop holds is told apart from one the customer has", () => {
  const sentAt = "2026-11-24T10:00:00Z";
  assert.equal(
    shopUploadLabel({ upload: { sentAt, delivery: "shop" } }).text,
    "Liegt im Shop, er verschickt die Rechnung selbst",
  );
  assert.equal(
    shopUploadLabel({ upload: { sentAt, delivery: "manual" } }).text,
    "Liegt im Shop, dort noch von Hand verschicken",
  );
  const delivered = shopUploadLabel({
    upload: { sentAt, delivery: "shop", deliveredAt: "2026-11-24T10:05:00Z" },
  });
  assert.match(delivered.text, /^Der Shop hat die Rechnung am 24\.11\.2026 verschickt$/);
  assert.equal(delivered.failed, false);
});
