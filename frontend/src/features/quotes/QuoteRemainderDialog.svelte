<script lang="ts">
  import { onMount } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { InvoiceView } from "../../../bindings/papierleicht.de/core/model/models";
  import type {
    RemainderAdvance,
    RemainderTotal,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import { amountLabel, dateLabel, decimalInput } from "../../lib/format";
  import { serviceErrorMessage } from "../../lib/errors";
  import {
    netAmount,
    remainderGroups,
    remainderOf,
    remainderOpenNotice,
    restLine,
    totalLabel,
    type RemainderGroup,
  } from "../../lib/remainder";

  let {
    quote,
    oncreated,
    onclose,
  }: {
    /** The partly billed quote, as the lists show it. */
    quote: { id: string; number: string; customerName: string; gross: string };
    /** The draft of the remainder invoice exists; the caller opens it. */
    oncreated: (view: InvoiceView) => void;
    onclose: () => void;
  } = $props();

  let advances = $state<RemainderAdvance[]>([]);
  let groups = $state<RemainderGroup[]>([]);
  let totals = $state<Record<string, string>>({});
  let loaded = $state(false);
  let creating = $state(false);
  let error = $state("");

  const keyOf = (category: string, rate: string) => `${category}|${Number(rate)}`;
  const chosen = $derived(new Set(advances.map((a) => a.id)));
  const openNotice = $derived(remainderOpenNotice(advances, chosen));

  // The supply per tax rate starts from the quote; the advances bring what they received.
  onMount(async () => {
    try {
      const result = await API.QuoteRemainder(quote.id);
      advances = result.advances ?? [];
      const all = new Set(advances.map((a) => a.id));
      const received = new Map(remainderGroups(advances, all).map((g) => [g.key, g]));
      const list: RemainderGroup[] = [];
      for (const total of result.totals ?? []) {
        const key = keyOf(total.category, total.rate);
        list.push(
          received.get(key) ?? {
            key,
            category: total.category,
            rate: String(Number(total.rate)),
            received: 0,
            skonto: 0,
          },
        );
        totals[key] = decimalInput(total.net);
        received.delete(key);
      }
      // A rate only an advance has still needs the user's total.
      for (const group of received.values()) list.push(group);
      groups = list;
    } catch (e) {
      error = serviceErrorMessage(e, "Die Anzahlungen des Angebots ließen sich nicht laden.");
    } finally {
      loaded = true;
    }
  });

  function restOf(group: RemainderGroup): number | null {
    const total = netAmount(totals[group.key] ?? "");
    return total === null ? null : remainderOf(total, group.received + group.skonto);
  }
  const ready = $derived(
    advances.length > 0 &&
      groups.length > 0 &&
      groups.every((g) => (restOf(g) ?? -1) >= 0) &&
      groups.some((g) => (restOf(g) ?? 0) > 0),
  );

  async function create() {
    if (!ready || creating) return;
    creating = true;
    error = "";
    const list: RemainderTotal[] = groups.map((g) => ({
      category: g.category,
      rate: g.rate,
      net: String(netAmount(totals[g.key] ?? "") ?? 0),
    }));
    try {
      oncreated(await API.QuoteRemainderDraft(quote.id, list));
    } catch (e) {
      error = serviceErrorMessage(e, "Die Restrechnung ließ sich nicht anlegen.");
    } finally {
      creating = false;
    }
  }
</script>

<FormDialog
  title="Restrechnung schreiben"
  description={`Angebot ${quote.number} · ${quote.customerName} · ${amountLabel(quote.gross)}`}
  busy={creating}
  {error}
  {onclose}
  onsubmit={create}
>
  <div class="dialog-stack">
    {#if advances.length}
      <section class="remainder-deducts">
        <h3 class="field-title">Die App zieht ab</h3>
        <ul>
          {#each advances as advance (advance.id)}
            <li>
              <span>Anzahlung {advance.number} vom {dateLabel(advance.issueDate)}</span>
              <span class="remainder-amount">{amountLabel(advance.gross)}</span>
              <small>
                {Number(advance.received) <= 0 && Number(advance.open) > 0
                  ? "noch nicht bezahlt"
                  : Number(advance.open) > 0
                    ? `${amountLabel(advance.received)} bezahlt`
                    : Number(advance.skonto ?? 0) > 0
                      ? `bezahlt, ${amountLabel(advance.skonto ?? "0")} Skonto`
                      : "bezahlt"}
              </small>
            </li>
          {/each}
        </ul>
      </section>
      {#if openNotice}<p class="form-help">{openNotice}</p>{/if}
      <p class="form-help">
        Die Summen stammen aus dem Angebot. Weicht die Leistung ab, änderst du sie hier.
      </p>
      {#each groups as group (group.key)}
        <label>
          {totalLabel(group, groups.length > 1)}
          <input
            inputmode="decimal"
            autocomplete="off"
            placeholder="z. B. 10.000,00"
            bind:value={totals[group.key]}
          />
        </label>
        {#if restOf(group) !== null}<p
            class="form-help remainder-rest"
            class:negative={(restOf(group) ?? 0) < 0}
          >
            {restLine(group, restOf(group) ?? 0)}
          </p>{/if}
      {/each}
    {:else if !loaded}<p class="form-help" role="status">Wird geladen …</p>{/if}
  </div>

  {#snippet footer()}
    <span class="footer-spacer"></span><button
      type="button"
      class="secondary"
      disabled={creating}
      onclick={onclose}
    >
      Abbrechen
    </button><button class="primary" disabled={creating || !ready}>
      {creating ? "Wird angelegt …" : "Restrechnung anlegen"}
    </button>
  {/snippet}
</FormDialog>

<style>
  .remainder-deducts ul {
    display: grid;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .remainder-deducts li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 16px;
    min-width: 0;
  }
  .remainder-deducts li > span:first-child {
    flex: 1 1 14rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .remainder-amount {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .remainder-deducts small {
    color: var(--theme-muted);
    font-size: 12px;
  }
  .dialog-stack > label input {
    max-width: 16rem;
  }
  .remainder-rest {
    margin-top: calc(4px - var(--ui-field-gap));
  }
  .remainder-rest.negative {
    color: var(--theme-error-text);
  }
</style>
