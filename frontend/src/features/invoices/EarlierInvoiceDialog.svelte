<script lang="ts">
  import FormDialog from "../../components/FormDialog.svelte";
  import { amountLabel, dateLabel } from "../../lib/format";
  import type { InvoiceSummary } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    invoices,
    busy = false,
    error = "",
    onchoose,
    onclose,
  }: {
    invoices: InvoiceSummary[];
    busy?: boolean;
    error?: string;
    onchoose: (invoice: InvoiceSummary) => void;
    onclose: () => void;
  } = $props();
</script>

<!-- Opens over the positions: one click takes over every position of the invoice. -->
<FormDialog
  title="Aus früherer Rechnung"
  description="Übernimmt alle Positionen. Du kannst sie danach anpassen."
  {busy}
  {error}
  {onclose}
>
  <div class="catalog-results earlier-invoices">
    {#each invoices as item (item.id)}
      <button type="button" onclick={() => onchoose(item)}>
        <span class="earlier-text">
          <strong>Rechnung {item.number}</strong><small>{dateLabel(item.issueDate)}</small>
        </span><span class="earlier-amount">{amountLabel(item.gross)}</span>
      </button>
    {/each}
  </div>
  {#snippet footer()}
    <button type="button" class="secondary" disabled={busy} onclick={onclose}>Abbrechen</button>
  {/snippet}
</FormDialog>

<style>
  /* All invoices of one customer fit without a second scrollbar in most cases. */
  .earlier-invoices {
    max-height: min(360px, 50vh);
    margin: 0;
    overscroll-behavior: contain;
  }
  .earlier-text {
    min-width: 0;
  }
  .earlier-amount {
    flex: none;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
</style>
