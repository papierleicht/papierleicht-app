import assert from "node:assert/strict";
import test from "node:test";
import { canHavePaymentQR } from "./paymentQR.ts";

const sepa = { kind: "invoice", currency: "EUR", paymentMeansCode: "" };

test("a payment QR code needs a SEPA transfer in euros", () => {
  assert.equal(canHavePaymentQR(sepa, { paymentMeansCode: "" }), true);
  assert.equal(canHavePaymentQR(sepa, { paymentMeansCode: "10" }), false);
  assert.equal(
    canHavePaymentQR({ ...sepa, paymentMeansCode: "58" }, { paymentMeansCode: "10" }),
    true,
  );
  assert.equal(
    canHavePaymentQR({ ...sepa, paymentMeansCode: "30" }, { paymentMeansCode: "58" }),
    false,
  );
  assert.equal(canHavePaymentQR({ ...sepa, currency: "USD" }, { paymentMeansCode: "" }), false);
  assert.equal(canHavePaymentQR({ ...sepa, kind: "credit-note" }, { paymentMeansCode: "" }), false);
});
