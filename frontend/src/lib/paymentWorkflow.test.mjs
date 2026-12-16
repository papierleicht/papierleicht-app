import test from "node:test";
import assert from "node:assert/strict";
import { decimalInput, plainDecimal } from "./format.ts";
import {
  collectable,
  creditSetOff,
  defaultPaymentWay,
  invoiceBadge,
  missingOnAbsorbed,
  paymentTitle,
  paymentDescription,
  paymentWayLabel,
  refundOwed,
  settledState,
  offsetTotal,
} from "./paymentWorkflow.ts";
const invoice = {
  state: "teilbezahlt",
  remaining: "600.00",
  paid: "400.00",
  gross: "1000.00",
  currency: "EUR",
  overpaid: "0.00",
  installments: false,
  planNeedsReview: false,
};
test("multiple payments show the rest without implying an installment agreement", () => {
  assert.equal(paymentTitle(invoice), "Teilweise bezahlt");
  assert.match(paymentDescription(invoice), /600,00/);
  assert.doesNotMatch(paymentDescription(invoice), /Rate/);
});
test("explicit agreements show the next installment and flag revoked prior payments", () => {
  const planned = { ...invoice, installments: true, nextAmount: "200.00", nextDate: "2026-11-01" };
  assert.equal(paymentTitle(planned), "Ratenzahlung");
  assert.match(paymentDescription(planned), /200,00.*01\.11\.2026/);
  assert.equal(paymentTitle({ ...planned, planNeedsReview: true }), "Ratenplan prüfen");
  assert.equal(paymentTitle({ ...planned, state: "überfällig" }), "Rate überfällig");
});
test("a refunded reduction asks for the credit note, not for the money", () => {
  const refunded = {
    ...invoice,
    state: "gutschrift-offen",
    remaining: "19.00",
    awaitingCredit: "19.00",
  };
  assert.equal(paymentTitle(refunded), "Rechnungskorrektur fehlt");
  assert.match(paymentDescription(refunded), /19,00.*erstattet/);
});
test("the collectable amount leaves out refunds waiting for a credit note", () => {
  assert.equal(collectable({ remaining: "19.00", awaitingCredit: "19.00" }), 0);
  assert.equal(collectable({ remaining: "100.10", awaitingCredit: "40.05" }), 60.05);
  assert.equal(collectable({ remaining: "19.00" }), 19);
});
test("typed German amounts reach the services as plain decimals", () => {
  assert.equal(plainDecimal("1.234,50"), "1234.50");
  assert.equal(plainDecimal("452,20"), "452.20");
  assert.equal(plainDecimal("916.30"), "916.30");
  assert.equal(decimalInput("916.30"), "916,30");
});

test("a new payment starts as cash only on a cash invoice", () => {
  assert.equal(defaultPaymentWay({ meansCode: "10" }), "cash");
  assert.equal(defaultPaymentWay({ meansCode: "58" }), "noncash");
  assert.equal(defaultPaymentWay({}), "noncash");
  assert.equal(defaultPaymentWay(null), "noncash");
});

test("the payment list says when the way of a payment is derived", () => {
  assert.equal(paymentWayLabel({ cash: true, derived: false }), "bar");
  assert.equal(paymentWayLabel({ cash: false, derived: false }), "nicht bar");
  assert.match(paymentWayLabel({ cash: true, derived: true }), /^bar \(abgeleitet/);
  assert.match(paymentWayLabel({ cash: false, derived: true }), /ohne Angabe/);
  assert.equal(paymentWayLabel(undefined), "");
});

test("a payment settled by offset is named as such and never as cash", () => {
  assert.equal(paymentWayLabel({ cash: false, offset: true, derived: false }), "verrechnet");
  const methods = { a: { cash: false, offset: true, derived: false }, b: { cash: true } };
  assert.equal(
    offsetTotal(
      [
        { id: "a", amount: "100.10" },
        { id: "b", amount: "50.00" },
        { id: "c", amount: "20.00", revokedAt: "2026-10-01" },
      ],
      { ...methods, c: { offset: true } },
    ),
    "100.10",
  );
  assert.equal(offsetTotal([{ id: "b", amount: "50.00" }], methods), "");
});

test("a credit note says which way the money goes", () => {
  const credit = { credit: true, state: "offen", remaining: "50.00", currency: "EUR" };
  assert.equal(paymentTitle({ ...credit, direction: "outgoing" }), "Auszuzahlen");
  assert.equal(paymentTitle({ ...credit, direction: "incoming" }), "Erstattung offen");
  assert.match(paymentDescription({ ...credit, direction: "outgoing" }), /an den Kunden/);
  assert.match(paymentDescription({ ...credit, direction: "incoming" }), /vom Lieferanten/);
});
test("a settled credit note names the invoice it was set off against (#82)", () => {
  const settled = {
    id: "g",
    direction: "outgoing",
    number: "RE-2",
    gross: "119.00",
    paid: "0.00",
    credited: "119.00",
    remaining: "0.00",
    overpaid: "0.00",
    state: "verrechnet",
    currency: "EUR",
  };
  assert.match(
    paymentDescription(settled),
    /119,00.*mit Stornorechnung oder Rechnungskorrektur ausgeglichen/,
  );
  assert.match(
    paymentDescription({ ...settled, credit: true, correctsNumber: "RE-1" }),
    /119,00.*mit RE-1 verrechnet/,
  );
  assert.match(paymentDescription({ ...settled, credit: true }), /mit der Rechnung verrechnet/);
});

test("a written-off invoice says so, and a Skonto shows what was deducted", () => {
  const writtenOff = { ...invoice, state: "ausgebucht", remaining: "0.00", writtenOff: "600.00" };
  assert.equal(paymentTitle(writtenOff), "Ausgebucht");
  assert.match(paymentDescription(writtenOff), /600,00.*uneinbringlich/);
  const skonto = { ...invoice, state: "bezahlt", remaining: "0.00", adjusted: "20.00" };
  assert.equal(paymentTitle(skonto), "Bezahlt");
  assert.match(paymentDescription(skonto), /20,00.*Skonto/);
});

test("the badge of an issued invoice names a write-off instead of calling it open", () => {
  assert.deepEqual(invoiceBadge("issued", { ...invoice, state: "ausgebucht" }), {
    label: "Ausgebucht",
    class: "settled",
  });
  assert.equal(invoiceBadge("issued", invoice).label, "Teilweise bezahlt");
  assert.equal(invoiceBadge("issued").label, "Offen");
  assert.equal(invoiceBadge("draft").label, "Entwurf");
  assert.equal(invoiceBadge("paid", { ...invoice, state: "bezahlt" }).class, "paid");
});

test("the badge of an issued invoice names its payment state", () => {
  assert.deepEqual(invoiceBadge("issued", { ...invoice, state: "überfällig" }), {
    label: "Überfällig",
    class: "overdue",
  });
  assert.deepEqual(invoiceBadge("issued", { ...invoice, state: "teilbezahlt" }), {
    label: "Teilweise bezahlt",
    class: "issued",
  });
  assert.deepEqual(
    invoiceBadge("issued", { ...invoice, state: "bezahlt", remaining: "0.00", overpaid: "0" }),
    { label: "Bezahlt", class: "paid" },
  );
});

test("a correction with a negative total owes the refund instead of calling it overpaid", () => {
  const correction = {
    id: "k",
    direction: "outgoing",
    number: "RK-1",
    gross: "-119.00",
    paid: "0.00",
    remaining: "0.00",
    overpaid: "119.00",
    state: "bezahlt",
    currency: "EUR",
  };
  assert.equal(refundOwed(correction), 119);
  assert.equal(settledState(correction), false);
  assert.equal(paymentTitle(correction), "Auszuzahlen");
  assert.match(paymentDescription(correction), /119,00.*an den Kunden/);
  const received = { ...correction, direction: "incoming" };
  assert.equal(paymentTitle(received), "Erstattung offen");
  assert.match(paymentDescription(received), /119,00.*vom Lieferanten/);
  // Paid out, it is done like any other invoice.
  const paidOut = { ...correction, paid: "-119.00", overpaid: "0.00" };
  assert.equal(refundOwed(paidOut), 0);
  assert.equal(settledState(paidOut), true);
  assert.equal(paymentTitle(paidOut), "Bezahlt");
  // An ordinary invoice paid too much keeps saying so.
  const overpaid = { ...correction, gross: "100.00", paid: "119.00", overpaid: "19.00" };
  assert.equal(refundOwed(overpaid), 0);
  assert.match(paymentDescription(overpaid), /Überzahlung/);
});

test("an advance that an invoice took over says where its rest went", () => {
  const balance = { state: "bezahlt", absorbedBy: "RR-2026-0003", currency: "EUR", overpaid: "0" };
  assert.equal(paymentTitle(balance), "In RR-2026-0003 enthalten");
  assert.match(paymentDescription(balance), /Teil der Rechnung RR-2026-0003/);
  assert.deepEqual(invoiceBadge("issued", balance), {
    label: "In RR-2026-0003 enthalten",
    class: "settled",
  });
  assert.equal(invoiceBadge("paid", balance).label, "Bezahlt");
});

test("an advance taken over asks for a payment only while one is missing", () => {
  const taken = {
    state: "bezahlt",
    absorbedBy: "RE-2026-0004",
    currency: "EUR",
    gross: "3570.00",
    remaining: "0.00",
    overpaid: "0",
  };
  assert.equal(missingOnAbsorbed(taken), 0);
  assert.match(paymentDescription(taken), /Zahlungen erfasst du dort/);
  // A payment taken back leaves part of what the invoice names as received open.
  const missing = { ...taken, state: "überfällig", remaining: "1190.00" };
  assert.equal(missingOnAbsorbed(missing), 1190);
  assert.equal(paymentTitle(missing), "In RE-2026-0004 enthalten");
  assert.match(paymentDescription(missing), /3\.570,00.*als erhalten.*fehlen 1\.190,00/);
  // An invoice of its own is not held to that.
  assert.equal(missingOnAbsorbed({ ...missing, absorbedBy: "" }), 0);
});

test("a credit note set off against its invoice takes no payment", () => {
  const credit = {
    direction: "outgoing",
    credit: true,
    gross: "119.00",
    paid: "0.00",
    credited: "119.00",
    remaining: "0.00",
    overpaid: "0.00",
    state: "verrechnet",
    currency: "EUR",
  };
  assert.equal(creditSetOff(credit), true);
  // The invoice it was set off against, and a credit note still to pay out, are not.
  assert.equal(creditSetOff({ ...credit, credit: false }), false);
  assert.equal(creditSetOff({ ...credit, state: "offen", remaining: "119.00" }), false);
});

test("an invoice paid with the payment of the invoice it replaces reads as paid", () => {
  const replaced = {
    state: "verrechnet",
    credit: false,
    credited: "1071.00",
    currency: "EUR",
    replacesNumber: "RE-2026-0008",
  };
  assert.equal(paymentTitle(replaced), "Bezahlt");
  assert.match(paymentDescription(replaced), /1\.071,00.*aus der Zahlung auf RE-2026-0008/);
});
