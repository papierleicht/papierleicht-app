// Dropped files in the browser demo: in the program the drop is native and
// the runtime marks the place (data-file-drop-target, file-drop-target-active)
// and names the files. Here the browser's own drag and drop does the same for
// the places of editions, with the files kept in the tab.
import { editionDropEvent, editionDropPlace } from "../lib/editions";
import { emit } from "./events";

const active = "file-drop-target-active";
const waiting = new Map<string, File>();
let current: Element | null = null;

const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");
const placeAt = (e: DragEvent) =>
  document.elementFromPoint(e.clientX, e.clientY)?.closest("[data-file-drop-target]") ?? null;

function mark(place: Element | null) {
  if (place === current) return;
  current?.classList.remove(active);
  place?.classList.add(active);
  current = place;
}

if (typeof document !== "undefined") {
  for (const type of ["dragenter", "dragover"] as const)
    document.addEventListener(type, (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      mark(placeAt(e));
      if (e.dataTransfer) e.dataTransfer.dropEffect = current ? "copy" : "none";
    });
  document.addEventListener("dragleave", (e) => {
    if (!e.relatedTarget) mark(null);
  });
  document.addEventListener("drop", (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    const place = placeAt(e);
    mark(null);
    const named = place && editionDropPlace(place.id);
    if (!named || !e.dataTransfer) return;
    const items = [...e.dataTransfer.items].filter((item) => item.kind === "file");
    const files = [...e.dataTransfer.files].map((file, i) => {
      const folder = items[i]?.webkitGetAsEntry?.()?.isDirectory;
      const problem = folder ? "folder" : file.size ? "" : "size";
      const token = problem ? "" : crypto.randomUUID();
      if (token) waiting.set(token, file);
      return { name: file.name, size: file.size, token, problem };
    });
    emit(editionDropEvent, { ...named, files, more: 0 });
  });
}

/** What EditionService.DroppedFile answers: the content in Base64, once. */
export async function droppedFile(token: string): Promise<string> {
  const file = waiting.get(token);
  waiting.delete(token);
  if (!file)
    throw new Error("Diese Datei wurde nicht gerade abgelegt. Zieh sie noch einmal hierher.");
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = "";
  for (let i = 0; i < bytes.length; i += 0x8000)
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary);
}
