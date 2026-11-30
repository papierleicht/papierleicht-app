<script lang="ts">
  import type { ReceivedInvoice } from "../../../bindings/papierleicht.de/core/model/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import UsedByNotice from "../../components/UsedByNotice.svelte";
  let {
    invoice,
    action,
    busy,
    error,
    onclose,
    onconfirm,
  }: {
    invoice: ReceivedInvoice;
    action: "misimport" | "delete";
    busy: boolean;
    error: string;
    onclose: () => void;
    onconfirm: (reason: string, filename: string, confirmed: boolean) => void;
  } = $props();
  let reason = $state(""),
    confirmed = $state(false);
  // A receipt not yet marked as misimport gets its reason here.
  const needsReason = $derived(action === "misimport" || invoice.status !== "misimport");
  const canConfirm = $derived(
    (!needsReason || !!reason.trim()) && (action === "misimport" || confirmed),
  );
</script>

<FormDialog
  title={action === "misimport"
    ? "Als Fehlimport kennzeichnen"
    : invoice.status === "misimport"
      ? "Fehlimport endgültig löschen"
      : "Beleg löschen"}
  description={invoice.filename}
  {busy}
  {error}
  {onclose}
>
  <div class="dialog-stack">
    <UsedByNotice kind="received" id={invoice.id} />
    {#if action === "misimport"}
      <p>
        Der Beleg verschwindet aus dem aktiven Eingang. Original und Verlauf bleiben erhalten, du
        kannst ihn später wiederherstellen.
      </p>
      <label>
        Grund<textarea
          rows="3"
          maxlength="2000"
          bind:value={reason}
          placeholder="Zum Beispiel: Testdatei oder falsches Unternehmen"
          required></textarea>
      </label>
    {:else}
      <p>
        Der Beleg lässt sich nicht zurückholen. Das Änderungsprotokoll hält fest, dass es ihn gab.
        Sicherungen und Exporte behalten ihn.
      </p>
      {#if needsReason}<div class="reason">
          <label>
            Grund<input
              bind:value={reason}
              maxlength="2000"
              required
              placeholder="z. B. falsche Datei"
            />
          </label>
          <div class="reasons">
            {#each ["Falsche Datei", "Doppelt hochgeladen", "Testdatei"] as r (r)}<button
                type="button"
                class="text"
                onclick={() => (reason = r)}
              >
                {r}
              </button>{/each}
          </div>
        </div>{/if}
      <label class="choice-block">
        <input type="checkbox" bind:checked={confirmed} /><span>
          Das ist keine Rechnung, die ich aufbewahren muss. Eine echte Rechnung bleibt, auch wenn
          sie Fehler hat.
        </span>
      </label>
    {/if}
  </div>
  {#snippet footer()}
    <button type="button" class="secondary" disabled={busy} onclick={onclose}>Abbrechen</button>
    <button
      type="button"
      class={action === "delete" ? "secondary danger-text" : "primary"}
      disabled={busy || !canConfirm}
      onclick={() => onconfirm(reason, invoice.filename, confirmed)}
    >
      {action === "delete" ? "Löschen" : "Fehlimport kennzeichnen"}
    </button>
  {/snippet}
</FormDialog>

<style>
  .reason {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 6px;
  }
  .reason label {
    display: grid;
    gap: var(--ui-label-gap);
  }
  /* Like the shortcuts below a date. */
  .reasons {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
  }
  .reasons button {
    padding: 0;
    min-height: 0;
    font-size: 12px;
    font-weight: 500;
  }
</style>
