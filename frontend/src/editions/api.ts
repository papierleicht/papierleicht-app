// @papierleicht/app: everything an edition may use from the window. Editions
// import only this module; the rest of src/ is internal and changes without
// notice. Data of the core an edition needs comes from actions of its
// modules, not from the window's bindings.
//
// EXPERIMENTAL, like package shell: the interface may still change in any
// version.
import { Browser } from "@wailsio/runtime";
import { CallModule, ShowExport } from "../../bindings/papierleicht.de/core/service/invoiceservice";
import { isExternalAddress, type EditionDefinition, type EditionMocks } from "../lib/editions";

export type {
  EditionDefinition,
  EditionMocks,
  EditionProps,
  EditionState,
  LineChange,
  MenuEntry,
  MenuIcon,
  MockAction,
  Navigation,
  PageParams,
  PageProps,
  PaletteColor,
  RecordKind,
  SlotInsertProps,
  SlotName,
  SlotProps,
} from "../lib/editions";
export type {
  InvoiceDraft,
  InvoiceLine,
  LineAttribute,
  Link,
  Totals,
} from "../../bindings/papierleicht.de/core/model/models";

/** Describes an edition; App.svelte checks it at start. */
export function defineEdition(edition: EditionDefinition): EditionDefinition {
  return edition;
}

/** Describes what the browser demo answers in place of the program. */
export function defineMocks(mocks: EditionMocks): EditionMocks {
  return mocks;
}

/**
 * Runs an action of a module in the program and answers with its result.
 * It fails with the module's message, which serviceErrorMessage shows, or,
 * for a writing action while the edition is read-only, with an error that
 * isReadOnly recognises.
 */
export async function call<T = unknown>(
  module: string,
  action: string,
  payload: unknown = null,
): Promise<T> {
  return (await CallModule(module, action, payload ?? null)) as T;
}

/**
 * Whether an action was refused because the edition may only read. Passed on
 * like the functions below, not kept in a constant of this module: an edition
 * may read it while its own modules load, and in the browser demo this module
 * is part of a circle of imports (it calls the demo's answers, which editions
 * define with defineMocks), so a constant here could be read before it is set.
 */
export { isModuleReadOnly as isReadOnly } from "../lib/errors";

/**
 * serviceErrorMessage shows the German messages of the app's services and a
 * fallback for anything technical. errorDetail is the message as it came, for
 * a module that words every message of its actions for the user itself.
 */
export { errorDetail, serviceErrorMessage } from "../lib/errors";

/**
 * Opens a web or mail address outside the app, in the user's browser or mail
 * program. Other kinds of addresses are refused.
 */
export function openExternal(url: string): Promise<void> {
  if (!isExternalAddress(url))
    return Promise.reject(new Error("Diese Adresse lässt sich nicht öffnen."));
  return Browser.OpenURL(url);
}

/**
 * Shows the folder of a file a module saved for the user (the path its
 * action answered with, see InvoiceService.SaveExport) in the system's file
 * manager. Paths outside the export folder of the settings are refused; in
 * the browser demo it fails with a message that only the app can do it.
 */
export function showExport(path: string): Promise<void> {
  return ShowExport(path);
}

/** Takes the files the user drops on an element from the file manager. */
export { fileDrop, type DroppedFile, type DropProblem, type FileDrop } from "./fileDrop";

export { amountLabel, dateLabel } from "../lib/format";

// The building blocks of the app's pages, so an edition looks like the app.
export { default as PageHeader } from "../components/PageHeader.svelte";
export { default as ListHeader } from "../components/ListHeader.svelte";
export { default as EntryRow } from "../components/EntryRow.svelte";
export { default as FormDialog } from "../components/FormDialog.svelte";
export { default as Tabs } from "../components/Tabs.svelte";
export { default as MoreMenu, type MoreMenuItem } from "../components/MoreMenu.svelte";
