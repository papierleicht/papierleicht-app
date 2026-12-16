<script lang="ts">
  import Term from "./Term.svelte";
  import { untrack, type Snippet } from "svelte";
  import type { LegacyMatch } from "../../bindings/papierleicht.de/core/service/models";
  import LegacyPicker from "../features/migration/LegacyPicker.svelte";
  import ReceivedPDFPreview from "../features/received/ReceivedPDFPreview.svelte";
  import FileUpIcon from "@lucide/svelte/icons/file-up";
  import Icon from "./Icon.svelte";
  import SelfProof from "./SelfProof.svelte";
  import { selfProofLabel } from "../lib/selfProof";

  // What proves an income or an expense: a file, a document of the archive or
  // the entry itself. One line offers them; once one is chosen only that shows.
  let {
    accept,
    formats,
    filename = "",
    pdf = "",
    stored = "",
    storedHelp = "Gespeichert. Eine ersetzte Datei bleibt im Archiv erhalten.",
    replaces = true,
    allowFile = true,
    allowSelf = true,
    archive = null,
    archiveFirst = false,
    bookingId = "",
    picked = $bindable(null),
    selfProof = $bindable(false),
    reason = $bindable(""),
    savedSelf = false,
    hints = [],
    note = "",
    disabled = false,
    onfile,
    onclear,
    onback,
    onarchive = () => {},
    archiveHelp,
    selfAction,
  }: {
    accept: string;
    /** What can be attached, e.g. "PDF, Foto oder E-Mail". */
    formats: string;
    /** The file chosen here. */
    filename?: string;
    /** The chosen file to look at, when it is a PDF (base64). */
    pdf?: string;
    /** What already proves the saved entry. */
    stored?: string;
    storedHelp?: string;
    /** A chosen file takes the place of what is stored. */
    replaces?: boolean;
    allowFile?: boolean;
    allowSelf?: boolean;
    /** The side of the archive to offer, or null without one. */
    archive?: "outgoing" | "incoming" | null;
    /** An old invoice starts with the archive. */
    archiveFirst?: boolean;
    bookingId?: string;
    picked?: LegacyMatch | null;
    selfProof?: boolean;
    reason?: string;
    /** The saved entry is its own proof already; a file can still be added. */
    savedSelf?: boolean;
    hints?: string[];
    /** What the app read from the document. */
    note?: string;
    disabled?: boolean;
    onfile: (file: File) => void;
    /** Gives up the chosen file. */
    onclear?: () => void;
    /** Leads back to the step that chose the proof. */
    onback?: () => void;
    onarchive?: (match: LegacyMatch) => void;
    archiveHelp?: Snippet;
    /** Shown while the entry becomes its own proof, e.g. a confirm button. */
    selfAction?: Snippet;
  } = $props();

  let input = $state<HTMLInputElement>();
  let archiveOpen = $state(untrack(() => archiveFirst));
  let viewing = $state(false);
  const id = $props.id();

  const chosen = $derived(!!filename || !!stored || !!picked || selfProof || savedSelf);
  const pickedLabel = $derived(
    picked
      ? [picked.document.number || picked.document.files?.[0]?.name, picked.document.partner]
          .filter(Boolean)
          .join(" · ")
      : "",
  );
  const row = $derived.by(() => {
    if (picked) return { title: pickedLabel || "Beleg", help: "Aus deinem Altbestand" };
    if (filename) return { title: filename, help: "Wird mit dem Speichern abgelegt." };
    if (stored) return { title: stored, help: storedHelp };
    if (savedSelf) return { title: "Eigenbeleg", help: selfProofLabel(reason), self: true };
    if (!selfProof) return { title: "Noch kein Beleg", help: "Du kannst ihn später ergänzen." };
    return {
      title: "Eigenbeleg",
      help: "Diese Buchung ist der Beleg, ohne Unterschrift.",
      self: true,
    };
  });
  // A saved proof can only be replaced or completed by a file.
  const takesFile = $derived(allowFile && !picked && !filename && (!!stored || savedSelf));
  const clearable = $derived(
    !!onback || !!picked || (!!filename && !!onclear) || (selfProof && !savedSelf),
  );
  function clear() {
    viewing = false;
    if (onback) return onback();
    if (picked) picked = null;
    else if (filename) onclear?.();
    else selfProof = false;
  }
  function changed(event: Event) {
    const element = event.currentTarget as HTMLInputElement;
    const file = element.files?.[0];
    element.value = "";
    if (!file) return;
    archiveOpen = false;
    onfile(file);
  }
</script>

<section class="proof" aria-labelledby="{id}-title">
  <h3 id="{id}-title" class="field-title">Beleg</h3>
  <input
    bind:this={input}
    class="hidden-file"
    type="file"
    aria-label="Beleg auswählen"
    {accept}
    {disabled}
    onchange={changed}
  />
  {#if chosen || onback}
    <div class="row-list">
      <div class="row">
        <span class="chosen-mark" class:missing={!chosen}>
          {#if chosen}<Icon name="check" size={14} />{/if}
        </span>
        <div class="row-text">
          <strong>
            {#if row.self}<Term id="eigenbeleg">{row.title}</Term>{:else}{row.title}{/if}
          </strong>
          <small>{row.help}</small>
        </div>
        {#if pdf && filename}<button
            type="button"
            class="secondary"
            aria-expanded={viewing}
            onclick={() => (viewing = !viewing)}
          >
            {viewing ? "Schließen" : "Ansehen"}
          </button>{/if}
        {#if takesFile || (filename && !onclear)}<button
            type="button"
            class="secondary"
            {disabled}
            onclick={() => input?.click()}
          >
            {filename || replaces ? "Ersetzen" : "Datei ergänzen"}
          </button>{/if}
        {#if clearable}<button type="button" class="secondary" {disabled} onclick={clear}>
            Ändern
          </button>{/if}
        {#if viewing && pdf}<div class="row-body"><ReceivedPDFPreview encoded={pdf} /></div>{/if}
        {#if picked && (!picked.document.direction || archiveHelp)}<div class="row-body row-help">
            {#if !picked.document.direction}<p>
                Mit dem Speichern sortiert die App diesen Beleg als {archive === "outgoing"
                  ? "Einnahme"
                  : "Ausgabe"} ein.
              </p>{/if}
            {@render archiveHelp?.()}
          </div>{/if}
        {#if selfProof && !savedSelf && !filename && !picked}<div class="row-body">
            <SelfProof bind:reason {hints} {disabled} />
            {@render selfAction?.()}
          </div>{/if}
      </div>
      {#if note}<p class="row row-note" role="status">{note}</p>{/if}
    </div>
  {:else}
    <div class="ways">
      {#if allowFile}<button
          type="button"
          class="secondary"
          {disabled}
          onclick={() => input?.click()}
        >
          <FileUpIcon size={16} aria-hidden="true" /> Datei auswählen
        </button>{/if}
      {#if archive}<button
          type="button"
          class="secondary"
          {disabled}
          aria-expanded={archiveOpen}
          onclick={() => (archiveOpen = !archiveOpen)}
        >
          Aus dem Altbestand
        </button>{/if}
      {#if allowSelf}<button
          type="button"
          class="secondary"
          {disabled}
          title="Die Buchung selbst gilt dann als Eigenbeleg."
          onclick={() => {
            archiveOpen = false;
            selfProof = true;
          }}
        >
          Kein Beleg vorhanden
        </button>{/if}
    </div>
    {#if archive && archiveOpen}<div class="row-list picker">
        <div class="row">
          <div class="row-body">
            <LegacyPicker
              side={archive}
              {bookingId}
              bind:picked
              {disabled}
              onpick={(match) => {
                archiveOpen = false;
                onarchive(match);
              }}
            />
          </div>
        </div>
      </div>{:else if allowFile}<p class="form-help">{formats}</p>{/if}
    {#if note}<p class="form-help" role="status">{note}</p>{/if}
  {/if}
</section>

<style>
  .ways {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .missing {
    border: 1.5px dashed var(--theme-muted);
    background: none;
  }
  .form-help {
    margin: 6px 0 0;
  }
  .picker {
    margin-top: 8px;
  }
</style>
