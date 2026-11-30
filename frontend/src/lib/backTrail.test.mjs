import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createBackTrail } from "./backTrail.ts";

const page = (section, customerId = "") => ({ section, customerId });

test("the trail leads back area by area and leaves no loop", () => {
  const trail = createBackTrail();
  trail.visit(page("dashboard"));
  trail.visit(page("customers"));
  trail.visit(page("customers", "c1"));
  trail.visit(page("invoices"));
  assert.deepEqual(trail.peek(), page("customers", "c1"));
  trail.returnTo(trail.peek());
  trail.visit(page("customers", "c1"));
  trail.visit(page("customers"));
  assert.deepEqual(trail.peek(), page("dashboard"));
  trail.returnTo(trail.peek());
  trail.visit(page("dashboard"));
  assert.equal(trail.peek(), undefined);
});

test("a record opened from another area takes its entry along on the way back", () => {
  const trail = createBackTrail();
  trail.visit(page("dashboard"));
  trail.visit(page("finance"));
  trail.visit(page("invoices"));
  // The page's own "Zurück" leads to the journal.
  trail.returnTo(page("finance"));
  trail.visit(page("finance"));
  assert.deepEqual(trail.peek(), page("dashboard"));
});

test("the trail stays short and can be cleared", () => {
  const trail = createBackTrail(2);
  for (const section of ["a", "b", "c", "d"]) trail.visit(page(section));
  trail.returnTo(trail.peek());
  trail.returnTo(trail.peek());
  assert.equal(trail.peek(), undefined);
  trail.visit(page("e"));
  trail.clear();
  assert.equal(trail.peek(), undefined);
});

test("every page head and step back is reachable by the mouse's back button", () => {
  const source = (name) => readFileSync(new URL(`../${name}`, import.meta.url), "utf8");
  for (const name of [
    "components/PageHeader.svelte",
    "features/finance/TaxFilingPage.svelte",
    "features/settings/CompanySetup.svelte",
    "features/settings/AboutDialog.svelte",
    "features/payments/IncomeDetails.svelte",
    "features/invoices/TaxReview.svelte",
    "features/invoices/InvoiceMailDialog.svelte",
    "features/invoices/DeletedInvoicesDialog.svelte",
  ])
    assert.match(source(name), /\bdata-back\b/, name);
});
