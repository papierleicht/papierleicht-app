<script lang="ts">
  import type { LegacyMatch } from "../../bindings/papierleicht.de/core/service/models";
  import LegacyPicker from "../features/migration/LegacyPicker.svelte";

  // The first step of a new entry: where its proof comes from. What the app
  // can read from it is filled in before the form shows.
  let {
    accept,
    archive = null,
    bookingId = "",
    picked = $bindable(null),
    disabled = false,
    onfile,
    onarchive,
    onlater,
    onself,
  }: {
    accept: string;
    /** The side of the archive to offer, or null without one. */
    archive?: "outgoing" | "incoming" | null;
    bookingId?: string;
    picked?: LegacyMatch | null;
    disabled?: boolean;
    onfile: (file: File) => void;
    onarchive: (match: LegacyMatch) => void;
    onlater: () => void;
    onself: () => void;
  } = $props();

  let input = $state<HTMLInputElement>();
  let open = $state(false);
  function changed(event: Event) {
    const element = event.currentTarget as HTMLInputElement;
    const file = element.files?.[0];
    element.value = "";
    if (file) onfile(file);
  }
</script>

<input
  bind:this={input}
  class="hidden-file"
  type="file"
  aria-label="Beleg auswählen"
  {accept}
  {disabled}
  onchange={changed}
/>
<section aria-label="Beleg">
  <div class="row-list">
    <button
      type="button"
      class="row row-choice"
      data-first
      {disabled}
      onclick={() => input?.click()}
    >
      <span class="row-text">
        <strong>Datei auswählen</strong><small>
          PDF, Foto oder E-Mail. Was die App darin lesen kann, trägt sie ein.
        </small>
      </span>
    </button>
    {#if archive}<button
        type="button"
        class="row row-choice"
        class:open
        aria-expanded={open}
        {disabled}
        onclick={() => (open = !open)}
      >
        <span class="row-text">
          <strong>Aus dem Altbestand</strong><small>Beleg aus einem anderen Programm</small>
        </span>
      </button>
      {#if open}<div class="row">
          <div class="row-body picker">
            <LegacyPicker side={archive} {bookingId} bind:picked {disabled} onpick={onarchive} />
          </div>
        </div>{/if}{/if}
    <button type="button" class="row row-choice" {disabled} onclick={onlater}>
      <span class="row-text">
        <strong>Ohne Datei</strong><small>Angaben eintippen, Beleg später ergänzen</small>
      </span>
    </button>
    <button type="button" class="row row-choice" {disabled} onclick={onself}>
      <span class="row-text">
        <strong>Kein Beleg vorhanden</strong><small>
          Die Buchung selbst gilt dann als Eigenbeleg
        </small>
      </span>
    </button>
  </div>
</section>

<style>
  .row-choice.open::after {
    transform: rotate(45deg);
  }
  .picker {
    margin: 0;
  }
</style>
