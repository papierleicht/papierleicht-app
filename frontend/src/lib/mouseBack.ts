import { cancelDialog } from "./dismissDialog.ts";

const BACK = 3;
const FORWARD = 4;

/** Side buttons over an embedded document reach the window like those beside it. */
export function forwardSideButtons(frame: HTMLIFrameElement) {
  for (const type of ["mousedown", "mouseup"] as const)
    frame.contentWindow?.addEventListener(type, (event) => {
      if (event.button !== BACK && event.button !== FORWARD) return;
      event.preventDefault();
      frame.dispatchEvent(new MouseEvent(type, { button: event.button, bubbles: true }));
    });
}

/**
 * The back button of the mouse goes back as the page itself does: the step or
 * the dialog in front, else the page's way back (data-back), else `leave`.
 * A dialog with edited fields stays, a slip of the thumb must not empty it.
 */
export function watchMouseBack(leave: () => void) {
  const edited = new WeakSet<HTMLDialogElement>();
  const edit = (event: Event) => {
    const dialog = (event.target as Element | null)?.closest?.("dialog");
    if (dialog) edited.add(dialog);
  };
  const press = (event: MouseEvent) => {
    // The web view has no pages of its own to go through.
    if (event.button === BACK || event.button === FORWARD) event.preventDefault();
  };
  const release = (event: MouseEvent) => {
    press(event);
    if (event.button === BACK) goBack();
  };
  const goBack = () => {
    const open = document.querySelectorAll<HTMLDialogElement>("dialog[open]");
    const dialog =
      document.activeElement?.closest<HTMLDialogElement>("dialog[open]") ?? open[open.length - 1];
    const way = (dialog ?? document).querySelector<HTMLButtonElement>("[data-back]");
    if (way) {
      if (way.disabled) return;
      // As with a click, the field in use takes its value first.
      (document.activeElement as HTMLElement | null)?.blur();
      way.click();
    } else if (!dialog) leave();
    else if (!edited.has(dialog)) cancelDialog(dialog);
  };
  document.addEventListener("input", edit, true);
  document.addEventListener("change", edit, true);
  window.addEventListener("mousedown", press);
  window.addEventListener("mouseup", release);
  return () => {
    document.removeEventListener("input", edit, true);
    document.removeEventListener("change", edit, true);
    window.removeEventListener("mousedown", press);
    window.removeEventListener("mouseup", release);
  };
}
