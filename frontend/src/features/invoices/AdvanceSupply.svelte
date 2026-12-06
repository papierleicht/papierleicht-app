<script lang="ts">
  import { onMount } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { InvoiceDraft } from "../../../bindings/papierleicht.de/core/model/models";
  import DateField from "../../components/DateField.svelte";
  import { asksForSupply } from "../../lib/advanceSupply";
  import { dateLabel, localToday } from "../../lib/format";

  let {
    draft,
    busy,
    onsave,
  }: {
    draft: InvoiceDraft;
    busy: boolean;
    /** Records the day of the supply; an empty day takes it back. True once saved. */
    onsave: (on: string) => Promise<boolean>;
  } = $props();

  let setup = $state<{ smallBusiness: boolean; taxBasis: string } | null>(null);
  onMount(() => {
    if (!draft.advancePayment) return;
    API.TaxSetup().then(
      (value) => (setup = value),
      () => {},
    );
  });
  // A final or remainder invoice that took the advance over settles what was unpaid.
  let takenOver = $state(false);
  $effect(() => {
    const id = draft.id;
    takenOver = false;
    if (!draft.advancePayment || !id) return;
    let current = true;
    API.Payments().then(
      (o) => {
        if (current)
          takenOver = !!o.invoices?.find((b) => b.id === id && b.direction === "outgoing")
            ?.absorbedBy;
      },
      () => {},
    );
    return () => (current = false);
  });
  const visible = $derived(asksForSupply(draft, setup, takenOver));
  let editing = $state(false);
  let day = $state("");
  // Another invoice closes an open field.
  $effect(() => {
    void draft.id;
    editing = false;
  });

  function edit() {
    const planned = draft.deliveryDate || draft.periodEnd || "";
    day = draft.suppliedOn || (planned && planned <= localToday() ? planned : "");
    editing = true;
  }
  async function save(on: string) {
    if (await onsave(on)) editing = false;
  }
</script>

{#if visible}
  <section class="sheet-card advance-supply" aria-labelledby="advance-supply-title">
    <div class="advance-supply-head">
      <h3 id="advance-supply-title">Leistung ausgeführt</h3>
      <p>
        {draft.suppliedOn
          ? `Am ${dateLabel(draft.suppliedOn)}. Was bis dahin nicht bezahlt war, zählt seitdem zur Umsatzsteuer.`
          : "Nach der Leistung entsteht die Umsatzsteuer in der Regel auch ohne Zahlung. Trage den Tag ein, sobald die Leistung ausgeführt ist."}
      </p>
    </div>
    {#if editing}
      <form
        onsubmit={(event) => {
          event.preventDefault();
          void save(day);
        }}
      >
        <label>
          Tag der Leistung<DateField bind:value={day} required max={localToday()} disabled={busy} />
        </label>
        <div class="advance-supply-actions">
          <button class="secondary" disabled={busy}>Speichern</button>
          <button class="text" type="button" disabled={busy} onclick={() => (editing = false)}>
            Abbrechen
          </button>
        </div>
      </form>
    {:else}
      <div class="advance-supply-actions">
        <button class="secondary" disabled={busy} onclick={edit}>
          {draft.suppliedOn ? "Ändern" : "Tag eintragen"}
        </button>
        {#if draft.suppliedOn}<button class="text" disabled={busy} onclick={() => save("")}>
            Zurücknehmen
          </button>{/if}
      </div>
    {/if}
  </section>
{/if}

<style>
  .advance-supply {
    display: grid;
    gap: 16px;
    font-size: 13px;
    line-height: 1.5;
  }
  .advance-supply h3,
  .advance-supply p {
    margin: 0;
  }
  .advance-supply h3 {
    font-size: var(--ui-subsection-title-size);
    font-weight: 600;
  }
  .advance-supply-head {
    display: grid;
    gap: 4px;
  }
  .advance-supply-head p {
    color: var(--theme-muted);
  }
  .advance-supply form {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 16px;
    align-items: end;
  }
  .advance-supply label {
    flex: 0 1 220px;
    min-width: 0;
  }
  .advance-supply-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 12px;
    align-items: center;
  }
</style>
