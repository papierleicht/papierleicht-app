// The window's side of the editions: which ones run and the navigation the
// app gives them. App.svelte fills it once at start; places and pages read it.
import type { Navigation, RunningEdition } from "../lib/editions";

const idle: Navigation = {
  open: async () => false,
  openPage: async () => false,
  back: async () => false,
  refresh: async () => {},
};

class Host {
  /** Raw: definitions hold components, which must not become proxies. */
  editions = $state.raw<RunningEdition[]>([]);
  navigation: Navigation = idle;
}

export const host = new Host();
