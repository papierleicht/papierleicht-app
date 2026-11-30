// Editions bring menu entries, pages and inserts into the window when another
// program builds the app with them. This file
// holds the rules without the DOM: how an edition describes itself, which
// editions show, where their menu entries go and which inserts fill a place.
// The app itself registers none, and then nothing here shows.
//
// EXPERIMENTAL, like package shell: the interface may still change in any
// version.
import type { Component } from "svelte";
import type {
  InvoiceDraft,
  InvoiceLine,
  LineAttribute,
  Link,
  Totals,
} from "../../bindings/papierleicht.de/core/model/models";
import type { EditionInfo } from "../../bindings/papierleicht.de/e-rechnung-studio/internal/app/models";

/** Parameters of an edition's page, e.g. the ID of the record it shows. */
export type PageParams = Readonly<Record<string, string>>;

/** What the program reported for a running edition at start; it stays until the next start. */
export type EditionState = Readonly<{
  id: string;
  name: string;
  /** Writing actions of its modules are refused; reading ones run. */
  readOnly: boolean;
  /** What the program passes on to the edition's pages (EditionAccess.Info). */
  info: Readonly<Record<string, unknown>>;
}>;

/** Records of the core an edition can open. */
export type RecordKind = "invoice" | "expense" | "received" | "customer";

/**
 * The ways of an edition through the window. A jump behaves like a click in
 * the menu: while something runs, a dialog is open or changes are unsaved it
 * asks or does not happen; the promise then answers false.
 */
export interface Navigation {
  /** Opens a record of the core the way the app does, also one an action just created. */
  open(kind: RecordKind, id: string): Promise<boolean>;
  /** Opens a page of a running edition. */
  openPage(
    edition: string,
    page: string,
    params?: Record<string, string | number | boolean>,
  ): Promise<boolean>;
  /** Back to the page before, also from a core page to the edition's page it was opened from. */
  back(): Promise<boolean>;
  /** Reloads the core's lists after an action created or changed something there. */
  refresh(): Promise<void>;
}

/** Changes an insert makes to the position it stands next to. */
export type LineChange = {
  attributes?: LineAttribute[];
  links?: Link[];
  purchaseLink?: Link | null;
};

/** The places in the window and what each passes to its inserts. */
export interface SlotProps {
  /** The position editor of an invoice, for each position. */
  "invoice.line.extra": {
    /** The invoice as it was when the editor opened; read only. */
    draft: Readonly<InvoiceDraft> | null;
    line: Readonly<InvoiceLine>;
    index: number;
    /** Changes attributes and links of this position in the editor. */
    change: (patch: LineChange) => void;
  };
  /** An issued invoice, beside its payments. */
  "invoice.view.aside": { invoice: Readonly<InvoiceDraft>; totals: Readonly<Totals> | null };
  /** The form that records a payment, above its buttons. */
  "payment.dialog.before-save": {
    invoiceId: string;
    direction: "outgoing" | "incoming";
    /** As it will be saved, e.g. "119.00"; negative for a refund. */
    amount: string;
    date: string;
    /** The way of payment, e.g. "cash" or "noncash". */
    method: string;
    /**
     * Whether the app itself shows a hint on cash payments above the insert:
     * the cash of the invoice so far reaches a limit (shown whatever the
     * amount field holds), or this payment would reach it. An insert on the
     * same matter need not say it again.
     */
    cashHint: boolean;
  };
  /** The dialog of a receipt and the page of a received invoice. */
  "expense.dialog.aside": {
    kind: "expense" | "received";
    /** Empty for a receipt not yet saved. */
    id: string;
    supplier: string;
    /** Gross amount as typed or read, e.g. "119,00". */
    amount: string;
    date: string;
    /** How it was paid, e.g. "bank", "cash" or "open"; empty when unknown. */
    paidWith: string;
  };
  /** The page of a customer, below the summary. */
  "customer.related": { customerId: string };
  /** The taxes of a year, below the year's figures. */
  "taxes.year.notes": { year: number };
  /** The general settings: one section per edition, headed by its name. */
  "settings.section": Record<string, never>;
  /** The overview, below its lists. */
  "dashboard.tile": Record<string, never>;
  /** The dialog "Über papierleicht". */
  "about.notice": Record<string, never>;
}

export type SlotName = keyof SlotProps;

/** Every place, in the order of the table in the README. */
export const slotNames = [
  "invoice.line.extra",
  "invoice.view.aside",
  "payment.dialog.before-save",
  "expense.dialog.aside",
  "customer.related",
  "taxes.year.notes",
  "settings.section",
  "dashboard.tile",
  "about.notice",
] as const satisfies readonly SlotName[];

/** Every page and insert gets the state of its edition and the navigation. */
export type EditionProps = { edition: EditionState; nav: Navigation };
export type PageProps = EditionProps & { params: PageParams };
export type SlotInsertProps<N extends SlotName> = SlotProps[N] & EditionProps;

/** The props the menu passes to an icon, e.g. a component of @lucide/svelte. */
export type MenuIcon = Component<{
  size?: number | string;
  "stroke-width"?: number | string;
  "aria-hidden"?: boolean | "true" | "false";
}>;

export type MenuEntry = {
  /** Unique within the edition; also the name of its page. */
  id: string;
  label: string;
  icon: MenuIcon;
  /** The area of the app the entry follows, e.g. "invoices". */
  after: string;
  page: Component<PageProps>;
};

/**
 * The colors of the app's palette (src/brand/colors.css) an edition may set:
 * brand-* and palette-* for the light look, dark-* for the dark one. Every
 * color of the window derives from them.
 */
export const paletteColors = [
  "brand-ink",
  "brand-sage",
  "brand-leaf",
  "brand-mint",
  "brand-paper",
  "brand-sand",
  "palette-muted",
  "palette-border",
  "palette-strong",
  "dark-canvas",
  "dark-surface",
  "dark-hover",
  "dark-border",
  "dark-text",
  "dark-muted",
  "dark-mint",
] as const;
export type PaletteColor = (typeof paletteColors)[number];

const colorPattern = /^#[0-9a-f]{6}$/i;

export type EditionDefinition = {
  /** The ID of the edition in the program (shell.Edition.ID). */
  id: string;
  menu?: readonly MenuEntry[];
  /** Further pages, opened through Navigation.openPage. */
  pages?: Readonly<Record<string, Component<PageProps>>>;
  slots?: { readonly [N in SlotName]?: Component<SlotInsertProps<N>> };
  /**
   * Colors in place of the app's palette while the edition runs, as
   * "#rrggbb", e.g. { "brand-sage": "#4a5868" }. Colors left out keep the
   * app's. If several running editions set colors, the first one's count.
   */
  colors?: Readonly<Partial<Record<PaletteColor, string>>>;
};

/** An action of a module in the browser demo; the real one runs in the program. */
export type MockAction = { write?: boolean; run: (payload: unknown) => unknown };

/** What the browser demo answers in place of the program, by edition ID. */
export type EditionMocks = Readonly<
  Record<
    string,
    {
      name: string;
      info?: Record<string, unknown>;
      /** Actions by module and name. */
      modules: Readonly<Record<string, Readonly<Record<string, MockAction>>>>;
    }
  >
>;

/** A registered edition the program reported as running. */
export type RunningEdition = { state: EditionState; definition: EditionDefinition };

/** The page an edition section shows. */
export type EditionPageRef = { edition: string; page: string; params: PageParams };

/** Areas of editions in the menu: "ext:<edition>:<entry>". */
export type EditionSection = `ext:${string}`;

export type EditionMenuItem = {
  id: EditionSection;
  label: string;
  icon: MenuIcon;
  edition: string;
  entry: string;
};

// Edition IDs follow the IDs of modules (core/extension), so the program's
// checks and these agree.
const editionPattern = /^[a-z][a-z0-9]{1,15}$/;
const namePattern = /^[a-z][a-z0-9-]{0,31}$/;

export function editionSection(edition: string, entry: string): EditionSection {
  return `ext:${edition}:${entry}`;
}

export function isEditionSection(section: string): section is EditionSection {
  return section.startsWith("ext:");
}

/** The edition an area of the menu belongs to, or "". */
export function sectionEdition(section: string): string {
  return isEditionSection(section) ? (section.split(":")[1] ?? "") : "";
}

/**
 * Checks the registered editions once at start, so a mistake shows while
 * building an edition, not to a customer. sections are the app's own areas.
 */
export function checkEditions(
  editions: readonly EditionDefinition[],
  sections: readonly string[],
): readonly EditionDefinition[] {
  const seen = new Set<string>();
  for (const edition of editions) {
    const fail = (problem: string) => {
      throw new Error(`edition ${JSON.stringify(edition.id)}: ${problem}`);
    };
    if (!editionPattern.test(edition.id))
      fail("the ID must be 2 to 16 lowercase letters or digits, beginning with a letter");
    if (seen.has(edition.id)) fail("registered twice");
    seen.add(edition.id);
    const pages = new Set<string>();
    for (const entry of edition.menu ?? []) {
      if (!namePattern.test(entry.id)) fail(`invalid menu entry ID ${JSON.stringify(entry.id)}`);
      if (pages.has(entry.id)) fail(`menu entry ${entry.id} is named twice`);
      pages.add(entry.id);
      if (!sections.includes(entry.after))
        fail(`menu entry ${entry.id} follows the unknown area ${JSON.stringify(entry.after)}`);
      if (!entry.label.trim() || !entry.icon || !entry.page)
        fail(`menu entry ${entry.id} needs a label, an icon and a page`);
    }
    for (const [name, page] of Object.entries(edition.pages ?? {})) {
      if (!namePattern.test(name)) fail(`invalid page name ${JSON.stringify(name)}`);
      if (pages.has(name)) fail(`page ${name} is also a menu entry`);
      if (!page) fail(`page ${name} has no component`);
      pages.add(name);
    }
    for (const [name, insert] of Object.entries(edition.slots ?? {})) {
      if (!(slotNames as readonly string[]).includes(name))
        fail(`unknown place ${JSON.stringify(name)}`);
      if (!insert) fail(`place ${name} has no component`);
    }
    for (const [name, value] of Object.entries(edition.colors ?? {})) {
      if (!(paletteColors as readonly string[]).includes(name))
        fail(`unknown color ${JSON.stringify(name)}`);
      if (typeof value !== "string" || !colorPattern.test(value))
        fail(`color ${name} must be written as #rrggbb`);
    }
  }
  return editions;
}

/**
 * The registered editions the program runs, in the order they were
 * registered. One that is registered but not running shows nothing.
 */
export function runningEditions(
  editions: readonly EditionDefinition[],
  infos: readonly EditionInfo[] | null | undefined,
): RunningEdition[] {
  const byID = new Map((infos ?? []).map((info) => [info.id, info]));
  return editions.flatMap((definition) => {
    const info = byID.get(definition.id);
    if (!info) return [];
    const state: EditionState = Object.freeze({
      id: info.id,
      name: info.name || info.id,
      readOnly: info.readOnly,
      info: Object.freeze({ ...(info.info ?? {}) }),
    });
    return [{ state, definition }];
  });
}

/**
 * The custom properties of the palette the running editions set, for the
 * root of the document: those of the first one with colors.
 */
export function editionColors(running: readonly RunningEdition[]): Record<string, string> {
  const colors = running.find(({ definition }) => definition.colors)?.definition.colors ?? {};
  return Object.fromEntries(Object.entries(colors).map(([name, value]) => [`--${name}`, value]));
}

/**
 * The menu with the entries of the running editions, each after the area it
 * names; several after the same area keep the order of registration.
 */
export function placeMenu<T extends { id: string }>(
  core: readonly T[],
  running: readonly RunningEdition[],
): (T | EditionMenuItem)[] {
  const after = new Map<string, EditionMenuItem[]>();
  for (const { definition } of running)
    for (const entry of definition.menu ?? []) {
      const list = after.get(entry.after) ?? [];
      list.push({
        id: editionSection(definition.id, entry.id),
        label: entry.label,
        icon: entry.icon,
        edition: definition.id,
        entry: entry.id,
      });
      after.set(entry.after, list);
    }
  return core.flatMap((item) => [item, ...(after.get(item.id) ?? [])]);
}

/** The inserts for a place, one per running edition that fills it, in order of registration. */
export function slotInserts<N extends SlotName>(
  running: readonly RunningEdition[],
  name: N,
): { edition: EditionState; component: Component<SlotInsertProps<N>> }[] {
  return running.flatMap(({ state, definition }) => {
    const component = definition.slots?.[name] as Component<SlotInsertProps<N>> | undefined;
    return component ? [{ edition: state, component }] : [];
  });
}

/** A page of a running edition: a menu entry's page or one of its pages. */
export function editionPage(
  running: readonly RunningEdition[],
  edition: string,
  page: string,
): { edition: EditionState; component: Component<PageProps> } | null {
  const found = running.find((item) => item.state.id === edition);
  if (!found) return null;
  const component =
    found.definition.menu?.find((entry) => entry.id === page)?.page ??
    (Object.hasOwn(found.definition.pages ?? {}, page) ? found.definition.pages![page] : undefined);
  return component ? { edition: found.state, component } : null;
}

/** The page a menu entry of an edition opens. */
export function menuPage(section: string): EditionPageRef | null {
  const [prefix, edition, entry] = section.split(":");
  return prefix === "ext" && edition && entry ? { edition, page: entry, params: {} } : null;
}

/**
 * Parameters as a page gets them: text only, so they compare and survive
 * the way back. Numbers and yes/no become text; anything else is left out.
 */
export function pageParams(params: Record<string, unknown> = {}): PageParams {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(params))
    if (typeof value === "string" || typeof value === "number" || typeof value === "boolean")
      out[key] = String(value);
  return Object.freeze(out);
}

export function samePage(a: EditionPageRef | undefined, b: EditionPageRef | undefined): boolean {
  if (!a || !b) return a === b;
  const keys = Object.keys(a.params);
  return (
    a.edition === b.edition &&
    a.page === b.page &&
    keys.length === Object.keys(b.params).length &&
    keys.every((key) => a.params[key] === b.params[key])
  );
}

/** Applies an insert's change to its position: attributes and links, nothing else. */
export function applyLineChange(line: InvoiceLine, patch: LineChange): void {
  if (patch.attributes) line.attributes = patch.attributes.map((a) => ({ ...a }));
  if (patch.links) line.links = patch.links.map((link) => ({ ...link }));
  if (patch.purchaseLink === null) delete line.purchaseLink;
  else if (patch.purchaseLink) line.purchaseLink = { ...patch.purchaseLink };
}

/** Whether an address may open outside the app: web and mail addresses only. */
export function isExternalAddress(url: string): boolean {
  return /^(https?:\/\/|mailto:)\S+$/i.test(url);
}

/**
 * What the editor does when an edition opens the invoice it already holds,
 * whose record an action of a module may have changed meanwhile. stored is
 * the record as the store has it now, baseline as the editor last read or
 * saved it (both as JSON). Unchanged, the editor goes on as it is; changed,
 * it reads the record again, and asks first if that would discard edits.
 */
export function reopenInvoice(
  stored: string,
  baseline: string,
  unsaved: boolean,
): "resume" | "reload" | "ask" {
  if (stored === baseline) return "resume";
  return unsaved ? "ask" : "reload";
}

/** The event that names the files dropped on a page of an edition. */
export const editionDropEvent = "edition:file-drop";

/** The ID of the element that takes files, as the program knows it. */
export function editionDropId(edition: string, target: string): string {
  return `edition-drop-${edition}-${target}`;
}

/** The edition and place an element's ID names, or null. */
export function editionDropPlace(id: string): { edition: string; target: string } | null {
  const match = /^edition-drop-([a-z][a-z0-9]{1,15})-([a-z][a-z0-9]{1,15})$/.exec(id);
  return match && { edition: match[1], target: match[2] };
}
