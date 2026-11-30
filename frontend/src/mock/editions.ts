// The editions in the browser demo: every edition the demo was built with
// (PAPIERLEICHT_EDITIONS) runs in full and its modules answer from the
// edition's mocks. With ?edition-readonly in the address they run read-only
// and refuse writing actions as the program does.
import mocks from "virtual:papierleicht/edition-mocks";
import type { EditionInfo } from "../../bindings/papierleicht.de/e-rechnung-studio/internal/app/models";
import { moduleReadOnlyMessage } from "../lib/errors";

const readOnly = () => new URLSearchParams(window.location.search).has("edition-readonly");

export function editions(): EditionInfo[] {
  return Object.entries(mocks).map(([id, edition]) => ({
    id,
    name: edition.name,
    readOnly: readOnly(),
    info: { ...(edition.info ?? {}) },
    modules: Object.keys(edition.modules),
  }));
}

export function callModule(module: string, action: string, payload: unknown): unknown {
  const actions = Object.values(mocks).find((edition) => edition.modules[module])?.modules[module];
  if (!actions) throw new Error(`Das Modul „${module}“ gibt es in diesem Programm nicht.`);
  const run = Object.hasOwn(actions, action) ? actions[action] : undefined;
  if (!run) throw new Error(`Das Modul „${module}“ kennt die Aktion „${action}“ nicht.`);
  if (run.write && readOnly()) throw new Error(moduleReadOnlyMessage);
  return run.run(payload ?? null);
}
