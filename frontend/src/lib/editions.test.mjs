import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  applyLineChange,
  checkEditions,
  editionColors,
  editionDropId,
  editionDropPlace,
  editionPage,
  isEditionSection,
  isExternalAddress,
  menuPage,
  pageParams,
  placeMenu,
  reopenInvoice,
  runningEditions,
  samePage,
  sectionEdition,
  slotInserts,
  paletteColors,
  slotNames,
} from "./editions.ts";

// Components are functions in Svelte 5; the rules only pass them on.
const Page = () => {};
const Other = () => {};
const Icon = () => {};
const core = ["dashboard", "invoices", "received", "customers", "settings"].map((id) => ({ id }));
const sections = core.map((item) => item.id);
const entry = (id, after = "invoices") => ({ id, label: id, icon: Icon, after, page: Page });
const info = (id, extra = {}) => ({
  id,
  name: id.toUpperCase(),
  readOnly: false,
  info: null,
  modules: null,
  ...extra,
});

test("editions are checked once at start", () => {
  const ok = [{ id: "beispiel", menu: [entry("aufgaben")], pages: { aufgabe: Page } }];
  assert.equal(checkEditions(ok, sections), ok);
  assert.deepEqual(checkEditions([], sections), []);
  for (const [editions, problem] of [
    [[{ id: "beispiel" }, { id: "beispiel" }], /registered twice/],
    [[{ id: "Beispiel" }], /the ID must be/],
    [[{ id: "b" }], /the ID must be/],
    [[{ id: "beispiel", menu: [entry("aufgaben", "fahrten")] }], /unknown area "fahrten"/],
    [[{ id: "beispiel", menu: [entry("aufgaben"), entry("aufgaben")] }], /named twice/],
    [[{ id: "beispiel", menu: [entry("Aufgaben")] }], /invalid menu entry ID/],
    [
      [{ id: "beispiel", menu: [entry("aufgaben")], pages: { aufgaben: Page } }],
      /also a menu entry/,
    ],
    [[{ id: "beispiel", pages: { "eine seite": Page } }], /invalid page name/],
    [[{ id: "beispiel", slots: { "invoice.footer": Page } }], /unknown place "invoice.footer"/],
    [[{ id: "beispiel", menu: [{ ...entry("aufgaben"), label: " " }] }], /needs a label/],
    [[{ id: "beispiel", colors: { "brand-gold": "#aa8800" } }], /unknown color "brand-gold"/],
    [[{ id: "beispiel", colors: { "brand-sage": "steelblue" } }], /must be written as #rrggbb/],
    [[{ id: "beispiel", colors: { "brand-sage": "#4a586" } }], /must be written as #rrggbb/],
  ])
    assert.throws(() => checkEditions(editions, sections), problem);
});

test("only editions the program runs show, in the order of registration", () => {
  const editions = [{ id: "erste" }, { id: "zweite" }, { id: "dritte" }];
  assert.deepEqual(runningEditions(editions, null), []);
  assert.deepEqual(runningEditions(editions, []), []);
  // Registered but not running: nothing. Running but not registered: nothing.
  const running = runningEditions(editions, [
    info("dritte", { readOnly: true, info: { bis: "2027" } }),
    info("erste"),
    info("fremde"),
  ]);
  assert.deepEqual(
    running.map((item) => item.state.id),
    ["erste", "dritte"],
  );
  assert.deepEqual(running[1].state, {
    id: "dritte",
    name: "DRITTE",
    readOnly: true,
    info: { bis: "2027" },
  });
  assert.deepEqual(running[0].state.info, {});
  assert.ok(Object.isFrozen(running[0].state) && Object.isFrozen(running[0].state.info));
  assert.equal(running[0].definition, editions[0]);
  assert.equal(runningEditions(editions, [info("erste", { name: "" })])[0].state.name, "erste");
});

test("menu entries follow the area they name and keep their order", () => {
  const running = runningEditions(
    [
      { id: "erste", menu: [entry("a"), entry("b", "settings")] },
      { id: "zweite", menu: [entry("c"), entry("d", "dashboard")] },
      { id: "dritte", menu: [entry("e")] },
    ],
    [info("erste"), info("zweite")],
  );
  assert.deepEqual(
    placeMenu(core, running).map((item) => item.id),
    [
      "dashboard",
      "ext:zweite:d",
      "invoices",
      "ext:erste:a",
      "ext:zweite:c",
      "received",
      "customers",
      "settings",
      "ext:erste:b",
    ],
  );
  const item = placeMenu(core, running)[3];
  assert.deepEqual(item, {
    id: "ext:erste:a",
    label: "a",
    icon: Icon,
    edition: "erste",
    entry: "a",
  });
  // Without editions the menu is the app's own.
  assert.deepEqual(placeMenu(core, []), core);
});

test("areas of editions are told apart from the app's", () => {
  assert.equal(isEditionSection("ext:beispiel:aufgaben"), true);
  assert.equal(isEditionSection("invoices"), false);
  assert.equal(sectionEdition("ext:beispiel:aufgaben"), "beispiel");
  assert.equal(sectionEdition("customers"), "");
  assert.deepEqual(menuPage("ext:beispiel:aufgaben"), {
    edition: "beispiel",
    page: "aufgaben",
    params: {},
  });
  assert.equal(menuPage("invoices"), null);
  assert.equal(menuPage("ext:beispiel"), null);
});

test("a place gets the inserts of the running editions that fill it", () => {
  const editions = [
    { id: "erste", slots: { "customer.related": Page, "dashboard.tile": Other } },
    { id: "zweite", slots: { "customer.related": Other } },
    { id: "dritte", slots: { "customer.related": Page } },
  ];
  const running = runningEditions(editions, [info("zweite"), info("erste")]);
  const inserts = slotInserts(running, "customer.related");
  assert.deepEqual(
    inserts.map((item) => [item.edition.id, item.component]),
    [
      ["erste", Page],
      ["zweite", Other],
    ],
  );
  assert.deepEqual(slotInserts(running, "about.notice"), []);
  assert.deepEqual(slotInserts([], "customer.related"), []);
});

test("pages are found among menu entries and pages of running editions", () => {
  const running = runningEditions(
    [
      { id: "beispiel", menu: [entry("aufgaben")], pages: { aufgabe: Other } },
      { id: "aus", pages: { x: Page } },
    ],
    [info("beispiel", { readOnly: true })],
  );
  assert.equal(editionPage(running, "beispiel", "aufgaben").component, Page);
  assert.equal(editionPage(running, "beispiel", "aufgabe").component, Other);
  assert.equal(editionPage(running, "beispiel", "aufgabe").edition.readOnly, true);
  assert.equal(editionPage(running, "beispiel", "fehlt"), null);
  assert.equal(editionPage(running, "beispiel", "toString"), null);
  // A registered edition the program does not run has no pages.
  assert.equal(editionPage(running, "aus", "x"), null);
});

test("page parameters are text and compare by value", () => {
  const params = pageParams({ id: "a1", jahr: 2026, offen: true, liste: ["x"], leer: null });
  assert.deepEqual(params, { id: "a1", jahr: "2026", offen: "true" });
  assert.ok(Object.isFrozen(params));
  assert.deepEqual(pageParams(), {});
  const page = (params) => ({ edition: "beispiel", page: "aufgabe", params: pageParams(params) });
  assert.equal(samePage(page({ id: "a1" }), page({ id: "a1" })), true);
  assert.equal(samePage(page({ id: "a1" }), page({ id: "a2" })), false);
  assert.equal(samePage(page({ id: "a1" }), page({ id: "a1", x: "1" })), false);
  assert.equal(samePage(page({}), { ...page({}), page: "aufgaben" }), false);
  assert.equal(samePage(undefined, undefined), true);
  assert.equal(samePage(page({}), undefined), false);
});

test("an insert changes attributes and links of its position, nothing else", () => {
  const line = { id: "l1", name: "Leistung", purchaseLink: { kind: "expense", id: "x" } };
  const attributes = [{ name: "Beispiel", value: "1" }];
  applyLineChange(line, {
    attributes,
    links: [{ kind: "ext:aufgaben:task", id: "a1" }],
    name: "x",
  });
  assert.deepEqual(line.attributes, attributes);
  assert.notEqual(line.attributes, attributes);
  assert.deepEqual(line.links, [{ kind: "ext:aufgaben:task", id: "a1" }]);
  assert.equal(line.name, "Leistung");
  assert.deepEqual(line.purchaseLink, { kind: "expense", id: "x" });
  applyLineChange(line, { purchaseLink: null });
  assert.equal("purchaseLink" in line, false);
  applyLineChange(line, { purchaseLink: { kind: "ext:aufgaben:task", id: "a1", label: "A" } });
  assert.deepEqual(line.purchaseLink, { kind: "ext:aufgaben:task", id: "a1", label: "A" });
});

// Every place is built into its view exactly once, and the types know every
// name, so no place disappears unnoticed.
test("each place stands in its view", () => {
  const where = {
    "invoice.line.extra": "features/invoices/PositionEditor.svelte",
    "invoice.view.aside": "features/invoices/InvoiceCompletion.svelte",
    "payment.dialog.before-save": "features/payments/InvoicePayments.svelte",
    "expense.dialog.aside": [
      "features/expenses/ExpenseDialog.svelte",
      "features/received/ReceivedInvoices.svelte",
    ],
    "customer.related": "App.svelte",
    "taxes.year.notes": "features/finance/TaxFilingPage.svelte",
    "settings.section": "features/settings/SettingsPage.svelte",
    "dashboard.tile": "features/dashboard/Dashboard.svelte",
    "about.notice": "features/settings/AboutDialog.svelte",
  };
  assert.deepEqual(Object.keys(where), [...slotNames]);
  const read = (file) => readFileSync(new URL(`../${file}`, import.meta.url), "utf8");
  const files = [
    "App.svelte",
    ...new Set(
      Object.values(where)
        .flat()
        .filter((file) => file !== "App.svelte"),
    ),
  ];
  for (const name of slotNames) {
    const expected = [where[name]].flat();
    for (const file of files) {
      const count = read(file).split(new RegExp(`<Slot\\s+name="${name}"`)).length - 1;
      assert.equal(count, expected.includes(file) ? 1 : 0, `${name} in ${file}`);
    }
  }
  const types = read("lib/editions.ts");
  const props = /export interface SlotProps \{([\s\S]*?)\n\}/.exec(types)[1];
  assert.deepEqual(
    [...props.matchAll(/^ {2}"([a-z.-]+)": /gm)].map((match) => match[1]),
    [...slotNames],
  );
});

// The payment form shows one cash notice: with this payment, or the invoice's
// cash so far. The same one above the form gives way to it, and the insert
// hears of it, so an edition does not repeat it.
test("the payment form shows one cash notice and names it to the insert", () => {
  const form = readFileSync(
    new URL("../features/payments/InvoicePayments.svelte", import.meta.url),
    "utf8",
  );
  const slot = /<Slot\s+name="payment.dialog.before-save"[\s\S]*?\/>/.exec(form)?.[0] ?? "";
  assert.match(slot, /cashHint: !!formNotice,/);
  assert.match(form, /const formNotice = \$derived\(cashPreview \?\? cashLimit\);/);
  assert.match(form, /\{#if cashLimit && !recording\}<Notice\s/);
  assert.match(form, /\{#if formNotice\}<Notice\s/);
  assert.equal(form.match(/\{(?:cashLimit|formNotice)\.message\}/g)?.length, 2);
});

test("only web and mail addresses open outside the app", () => {
  for (const url of [
    "https://example.de/seite?x=1",
    "http://example.de",
    "mailto:kontakt@example.de",
  ])
    assert.equal(isExternalAddress(url), true, url);
  for (const url of [
    "",
    "file:///etc/hosts",
    "javascript:alert(1)",
    "example.de",
    "https://",
    " https://example.de",
    "tel:+49",
  ])
    assert.equal(isExternalAddress(url), false, JSON.stringify(url));
});

test("an invoice an edition opens again is reread only when its record changed", () => {
  const read = JSON.stringify({ id: "inv-1", lines: [{ unitPrice: "100.00" }] });
  const changed = JSON.stringify({ id: "inv-1", lines: [{ unitPrice: "120.00" }] });
  // As the editor read it: it goes on with what it holds, edits included.
  assert.equal(reopenInvoice(read, read, false), "resume");
  assert.equal(reopenInvoice(read, read, true), "resume");
  // Changed by an action of a module: the new record shows, but edits are
  // never discarded without a question.
  assert.equal(reopenInvoice(changed, read, false), "reload");
  assert.equal(reopenInvoice(changed, read, true), "ask");
});

test("a running edition may set the palette, colors it leaves out stay the app's", () => {
  const css = readFileSync(new URL("../brand/colors.css", import.meta.url), "utf8");
  // Every color an edition may set is one of the palette.
  for (const name of paletteColors) assert.match(css, new RegExp(`--${name}: #`), name);
  const editions = [
    { id: "erste" },
    { id: "zweite", colors: { "brand-sage": "#4a5868", "dark-mint": "#b8c4d0" } },
    { id: "dritte", colors: { "brand-sage": "#000000" } },
  ];
  assert.equal(checkEditions(editions, sections), editions);
  assert.deepEqual(editionColors(runningEditions(editions, [info("erste")])), {});
  assert.deepEqual(
    editionColors(runningEditions(editions, [info("erste"), info("zweite"), info("dritte")])),
    { "--brand-sage": "#4a5868", "--dark-mint": "#b8c4d0" },
  );
  assert.deepEqual(editionColors(runningEditions(editions, [info("dritte")])), {
    "--brand-sage": "#000000",
  });
});

test("a place for dropped files is named as the program names it", () => {
  const go = readFileSync(new URL("../../../internal/app/filedrop.go", import.meta.url), "utf8");
  assert.match(go, /return "edition-drop-" \+ edition \+ "-" \+ drop/);
  assert.match(go, /editionDropEvent = "edition:file-drop"/);
  assert.equal(editionDropId("beispiel", "bilder"), "edition-drop-beispiel-bilder");
  assert.deepEqual(editionDropPlace("edition-drop-beispiel-bilder"), {
    edition: "beispiel",
    target: "bilder",
  });
  for (const id of ["", "received-file-drop", "edition-drop-beispiel", "edition-drop-a-b-c"])
    assert.equal(editionDropPlace(id), null);
});
