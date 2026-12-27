<script lang="ts">
  import FormDialog from "../../components/FormDialog.svelte";
  import * as UpdateAPI from "../../../bindings/papierleicht.de/e-rechnung-studio/internal/app/updateservice";
  import type { InstallLocation } from "../../../bindings/papierleicht.de/e-rechnung-studio/internal/app/models";
  import { serviceErrorMessage } from "../../lib/errors";
  import {
    installProblemText,
    installTargetName,
    rememberMoveLater,
  } from "../../lib/installLocation";

  let {
    location,
    unsaved = false,
    onclose,
  }: {
    location: InstallLocation;
    /** Unsaved edits would be lost when the app restarts. */
    unsaved?: boolean;
    onclose: () => void;
  } = $props();
  let busy = $state(false),
    moved = $state(false),
    desktopShortcut = $state(true),
    error = $state("");
  const targetName = $derived(installTargetName(location.target ?? ""));

  function close() {
    // A copy that can update where it lies is not offered again at startup.
    if (location.suggestMove) rememberMoveLater(location.current ?? "");
    onclose();
  }

  async function move() {
    if (busy || moved || unsaved) return;
    busy = true;
    error = "";
    try {
      await UpdateAPI.MoveApp(location.shortcuts && desktopShortcut);
      moved = true;
    } catch (e) {
      error = serviceErrorMessage(e, "Die App ließ sich nicht verschieben.");
    } finally {
      busy = false;
    }
  }
</script>

<FormDialog
  title={location.target
    ? `App nach „${targetName}“ verschieben?`
    : "Updates sind hier nicht möglich"}
  busy={busy || moved}
  {error}
  onclose={close}
  onsubmit={() => void move()}
  footer={moved ? undefined : choices}
>
  <div class="dialog-stack">
    {#if moved}
      <p role="status">Die App startet gleich aus „{targetName}“ neu.</p>
    {:else}
      <p>{installProblemText(location.problem ?? "")}</p>
      {#if location.target}
        <p>
          Die App kopiert sich nach <code>{location.target}</code> und startet von dort neu. Deine Daten
          bleiben, wo sie sind.
        </p>
        {#if location.targetExists}<p>Die App, die dort schon liegt, wird dabei ersetzt.</p>{/if}
        {#if location.shortcuts}
          <p>Im Startmenü findest du sie danach unter „papierleicht“.</p>
          <label>
            <input type="checkbox" bind:checked={desktopShortcut} />
            Verknüpfung auf dem Desktop anlegen
          </label>
        {/if}
        {#if unsaved}<p class="move-warning">
            Speichere zuerst deine Änderungen. Beim Neustart gingen sie sonst verloren.
          </p>{/if}
      {:else}
        <p>
          Verschiebe die App bitte selbst an einen Ort, an dem du Dateien ändern darfst, und starte
          sie von dort.
        </p>
      {/if}
    {/if}
  </div>
</FormDialog>

{#snippet choices()}
  <button type="button" class="secondary" disabled={busy} onclick={close}>Später</button>
  {#if location.target}<button class="primary" disabled={busy || unsaved}>
      {busy ? "Wird verschoben …" : "Verschieben und neu starten"}
    </button>{/if}
{/snippet}

<style>
  code {
    overflow-wrap: anywhere;
  }
  .move-warning {
    padding: 10px 12px;
    border-radius: var(--ui-control-radius);
    background: var(--theme-warning-bg);
    color: var(--theme-warning-text);
  }
</style>
