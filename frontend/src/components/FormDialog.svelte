<script lang="ts">
  import { dismissDialog } from "../lib/dismissDialog";
  import { onMount, tick, type Snippet } from "svelte";
  import Icon from "./Icon.svelte";
  let {
    title,
    description = "",
    busy = false,
    error = "",
    size = "form",
    focusField = "",
    onclose,
    onsubmit,
    children,
    footer,
  }: {
    title: string;
    description?: string;
    busy?: boolean;
    error?: string;
    /** More room than a form needs: "wide" for a list to choose from, "large" for several steps or a document. */
    size?: "form" | "wide" | "large";
    /** Starts at the field with this data-field instead of the first one. */
    focusField?: string;
    onclose: () => void;
    onsubmit?: () => void;
    children: Snippet;
    /** Left out when the body brings its own button. */
    footer?: Snippet;
  } = $props();
  const titleId = $props.id();
  let dialog: HTMLDialogElement;
  function close() {
    if (!busy) onclose();
  }
  // Keep server feedback visible even when the compact dialog body has scrolled.
  $effect(() => {
    if (error)
      tick().then(() =>
        dialog.querySelector<HTMLElement>(".dialog-error")?.scrollIntoView({ block: "nearest" }),
      );
  });
  /** Opens the sections around a field. */
  function reveal(field: HTMLElement) {
    let parent = field.parentElement;
    while (parent && parent !== dialog) {
      if (parent instanceof HTMLDetailsElement) parent.open = true;
      parent = parent.parentElement;
    }
  }
  onMount(() => {
    dialog.showModal();
    const wanted = focusField
      ? dialog.querySelector<HTMLElement>(`[data-field="${focusField}"]`)
      : null;
    if (wanted) reveal(wanted);
    // Without a field, focus starts on the first harmless answer (e.g. "Abbrechen"),
    // not on the close icon. data-first names another field than the first one.
    (
      wanted ??
      dialog.querySelector<HTMLElement>("[data-first]") ??
      dialog.querySelector<HTMLElement>("input:not([type=file]), select, textarea") ??
      dialog.querySelector<HTMLElement>("footer button:not(.danger-text)")
    )?.focus();
    const revealInvalid = (event: Event) => reveal(event.target as HTMLElement);
    dialog.addEventListener("invalid", revealInvalid, true);
    return () => dialog.removeEventListener("invalid", revealInvalid, true);
  });
</script>

<dialog
  use:dismissDialog
  aria-labelledby={titleId}
  class="app-dialog"
  bind:this={dialog}
  oncancel={(event) => {
    event.preventDefault();
    close();
  }}
>
  <form
    class="modal form-dialog"
    class:wide={size === "wide"}
    class:large={size === "large"}
    aria-labelledby={titleId}
    onsubmit={(event) => {
      event.preventDefault();
      // A dialog opened from a field must not submit the form around it.
      event.stopPropagation();
      if (!busy) onsubmit?.();
    }}
  >
    <header>
      <div>
        <h2 id={titleId}>{title}</h2>
        {#if description}<p class="heading-subtitle">{description}</p>{/if}
      </div>
      <button
        class="dialog-close"
        type="button"
        aria-label="Dialog schließen"
        title="Schließen (Esc)"
        disabled={busy}
        onclick={close}
      >
        <Icon name="close" />
      </button>
    </header>
    <div class="dialog-body">
      <fieldset disabled={busy} class="dialog-fields">{@render children()}</fieldset>
      {#if error}<p class="dialog-error" role="alert">{error}</p>{/if}
    </div>
    {#if footer}<footer>{@render footer()}</footer>{/if}
  </form>
</dialog>
