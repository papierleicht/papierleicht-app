import assert from "node:assert/strict";
import test from "node:test";
import { isModuleLink, linkKey, linkText, withoutModuleLinks } from "./links.ts";
import { clone, invoiceFromTemplate, newCustomer } from "./invoiceDraft.ts";
import { quoteFromTemplate } from "./quotes.ts";

const project = { kind: "ext:projects:project", id: "p1", label: "Projekt Umbau" };
const receipt = { kind: "expense", id: "e1", label: "Beleg B-1 · Privat" };

test("links read as their label or the kind of record", () => {
  assert.equal(linkKey(receipt), "expense:e1");
  assert.equal(linkKey(project), "ext:projects:project:p1");
  assert.equal(linkKey(null), "");
  assert.equal(linkKey({ kind: "expense", id: "" }), "");
  assert.equal(isModuleLink(project), true);
  assert.equal(isModuleLink(receipt), false);
  assert.equal(linkText(project), "Projekt Umbau");
  assert.equal(linkText({ kind: "received", id: "r" }), "Eingangsrechnung");
  assert.equal(linkText({ kind: "ext:other:thing", id: "x" }), "Verknüpfter Eintrag");
});

test("a copy leaves the links of modules behind and keeps the purchase source", () => {
  const source = {
    status: "paid",
    issueDate: "2026-10-01",
    dueDate: "2026-10-15",
    customer: newCustomer(),
    links: [project, receipt],
    lines: [
      {
        id: "a",
        name: "Gerät",
        purchasePrice: "200.00",
        purchaseLink: receipt,
        links: [project],
        attributes: [{ name: "Seriennummer", value: "SN-1" }],
      },
      { id: "b", name: "Ware", purchasePrice: "5.00", purchaseLink: project },
    ],
  };
  const before = clone(source);
  const draft = invoiceFromTemplate(source, "2026-11-01");
  assert.deepEqual(draft.links, [receipt]);
  assert.equal(draft.lines[0].links, undefined);
  assert.deepEqual(draft.lines[0].purchaseLink, receipt);
  assert.equal(draft.lines[0].purchasePrice, "200.00");
  assert.deepEqual(draft.lines[0].attributes, [{ name: "Seriennummer", value: "SN-1" }]);
  assert.equal(draft.lines[1].purchaseLink, undefined, "a module's purchase source stays");
  assert.equal(draft.lines[1].purchasePrice, "5.00");
  assert.deepEqual(source, before);

  const quote = quoteFromTemplate({ document: clone(source) }, "2026-11-01");
  assert.deepEqual(quote.document.links, [receipt]);
  assert.equal(quote.document.lines[0].links, undefined);
  assert.equal(quote.document.lines[0].attributes.length, 1);
  assert.deepEqual(withoutModuleLinks({ links: [project] }), {});
});
