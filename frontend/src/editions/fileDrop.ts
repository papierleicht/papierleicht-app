// Files dropped from the system's file manager on a page of an edition. The
// window's own drops are native: the program names the files and reads one
// when the page asks for it (internal/app/filedrop.go). In the browser demo
// src/mock/filedrop.ts stands in for it.
import { Events } from "@wailsio/runtime";
import { DroppedFile as readDropped } from "../../bindings/papierleicht.de/e-rechnung-studio/internal/app/editionservice";
import { editionDropEvent, editionDropId } from "../lib/editions";

/**
 * Why a dropped file cannot be read: it is no file ("folder"), has another
 * ending ("type") or size ("size") than the place takes, or cannot be opened.
 */
export type DropProblem = "folder" | "type" | "size" | "unreadable";

export interface DroppedFile {
  name: string;
  /** In bytes, 0 when unknown. */
  size: number;
  problem: DropProblem | "";
  /** The content, once. Fails with a German message. */
  read(): Promise<Blob>;
}

export interface FileDrop {
  files: DroppedFile[];
  /** How many files were beyond the limit of the place. */
  more: number;
}

type DropEvent = {
  edition: string;
  target: string;
  files: { name: string; size: number; token: string; problem: string }[];
  more: number;
};

function bytes(encoded: string | null): Blob {
  const binary = atob(encoded ?? "");
  const out = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
  return new Blob([out]);
}

/**
 * Makes an element take the files the user drops on it, as a Svelte
 * attachment: {@attach fileDrop(edition.id, "bilder", take)}. The program
 * registers the place with the same ID (shell.Edition.FileDrops), which sets
 * the file name endings, the number and the size of the files. The element
 * gets its ID from here; while files hover over it, it has the class
 * file-drop-target-active. Leave the attachment out to take no files.
 */
export function fileDrop(edition: string, target: string, take: (drop: FileDrop) => void) {
  return (node: HTMLElement): (() => void) => {
    node.id = editionDropId(edition, target);
    node.setAttribute("data-file-drop-target", "");
    const off = Events.On(editionDropEvent, (event) => {
      const drop = event.data as DropEvent;
      if (drop.edition !== edition || drop.target !== target) return;
      take({
        more: drop.more,
        files: drop.files.map((f) => ({
          name: f.name,
          size: f.size,
          problem: f.problem as DroppedFile["problem"],
          read: async () => bytes(await readDropped(f.token)),
        })),
      });
    });
    return () => {
      off();
      node.removeAttribute("id");
      node.removeAttribute("data-file-drop-target");
      node.classList.remove("file-drop-target-active");
    };
  };
}
