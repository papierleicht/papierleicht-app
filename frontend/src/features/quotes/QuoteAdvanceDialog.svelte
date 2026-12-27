<script lang="ts">
  import { onDestroy } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { InvoiceView } from "../../../bindings/papierleicht.de/core/model/models";
  import type { QuoteAdvancePlan } from "../../../bindings/papierleicht.de/core/service/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import { amountLabel, plainDecimal } from "../../lib/format";
  import { serviceErrorMessage } from "../../lib/errors";
  import { groupLabel } from "../../lib/remainder";

  let {
    quote,
    oncreated,
    onclose,
  }: {
    /** The accepted quote the advance belongs to, as the lists show it. */
    quote: { id: string; number: string; customerName: string; gross: string };
    /** The draft of the advance invoice exists; the caller opens it. */
    oncreated: (view: InvoiceView) => void;
    onclose: () => void;
  } = $props();

  let mode = $state<"percent" | "amount">("percent");
  let percent = $state("30");
  let amount = $state("");
  let plan = $state<QuoteAdvancePlan | null>(null);
  let problem = $state("");
  let pending = $state(false);
  let creating = $state(false);
  let error = $state("");

  const groups = $derived(plan?.groups ?? []);
  const value = $derived(
    mode === "percent" ? percent.trim().replace(",", ".") : plainDecimal(amount),
  );
  const taxed = (category: string) => category === "S";
  const rateLabel = (rate: string) => rate.replace(".", ",");
  const share = $derived(
    mode === "percent" && plan ? `${rateLabel(value)} % von ${amountLabel(plan.quoteNet)}` : "",
  );
  const left = $derived(
    plan ? Number(plan.quoteGross) - Number(plan.earlier) - Number(plan.gross) : 0,
  );

  // The plan comes from the core, so it shows what the invoice will state.
  let timer: ReturnType<typeof setTimeout> | undefined;
  let revision = 0;
  $effect(() => {
    const request = { mode, value };
    const current = ++revision;
    clearTimeout(timer);
    if (!request.value.trim()) {
      plan = null;
      problem = "";
      pending = false;
      return;
    }
    pending = true;
    timer = setTimeout(async () => {
      try {
        const result = await API.PlanQuoteAdvance(quote.id, request);
        if (current !== revision) return;
        plan = result;
        problem = "";
      } catch (e) {
        if (current !== revision) return;
        plan = null;
        problem = serviceErrorMessage(e, "Die Anzahlung ließ sich nicht berechnen.");
      } finally {
        if (current === revision) pending = false;
      }
    }, 250);
  });
  onDestroy(() => clearTimeout(timer));

  async function create() {
    if (!plan || pending || creating) return;
    creating = true;
    error = "";
    try {
      oncreated(await API.CreateQuoteAdvance(quote.id, { mode, value }));
    } catch (e) {
      error = serviceErrorMessage(e, "Die Anzahlungsrechnung ließ sich nicht anlegen.");
    } finally {
      creating = false;
    }
  }
</script>

<FormDialog
  title="Anzahlung anfordern"
  description={`Angebot ${quote.number} · ${quote.customerName} · ${amountLabel(quote.gross)}`}
  busy={creating}
  {error}
  {onclose}
  onsubmit={create}
>
  <div class="dialog-stack">
    <div class="choice-rows" role="radiogroup" aria-label="Höhe der Anzahlung">
      <label class="choice-row" class:selected={mode === "percent"}>
        <input
          type="radio"
          name="advance-mode"
          checked={mode === "percent"}
          onchange={() => (mode = "percent")}
        />
        <span class="choice-row-text">
          <strong>Prozent vom Angebot</strong>
          <small>Etwa 30 %. Die App rechnet den Betrag je Steuersatz aus.</small>
        </span>
      </label>
      <label class="choice-row" class:selected={mode === "amount"}>
        <input
          type="radio"
          name="advance-mode"
          checked={mode === "amount"}
          onchange={() => (mode = "amount")}
        />
        <span class="choice-row-text">
          <strong>Fester Betrag</strong>
          <small>Ein Betrag, den ihr vereinbart habt.</small>
        </span>
      </label>
    </div>
    {#if mode === "percent"}
      <label>
        Anteil
        <span class="advance-input">
          <input
            data-first
            inputmode="decimal"
            autocomplete="off"
            aria-label="Anteil in Prozent"
            bind:value={percent}
          /><span>%</span>
        </span>
      </label>
    {:else}
      <label>
        Betrag mit Umsatzsteuer
        <span class="advance-input wide">
          <input
            data-first
            inputmode="decimal"
            autocomplete="off"
            placeholder="z. B. 500,00"
            aria-label="Betrag mit Umsatzsteuer in Euro"
            bind:value={amount}
          /><span>€</span>
        </span>
      </label>
    {/if}
    {#if plan}
      <dl class="advance-sum" aria-live="polite">
        {#each groups.filter((g) => Number(g.net) > 0) as group (group.category + group.rate)}
          <div>
            <dt>
              Anzahlung netto{groups.length > 1
                ? `, ${taxed(group.category) ? `${rateLabel(group.rate)} %` : groupLabel(group).toLocaleLowerCase("de")}`
                : ""}{share && groups.length === 1 ? ` (${share})` : ""}
            </dt>
            <dd>{amountLabel(group.net)}</dd>
          </div>
          {#if taxed(group.category)}<div>
              <dt>Umsatzsteuer {rateLabel(group.rate)} %</dt>
              <dd>{amountLabel(group.tax)}</dd>
            </div>{/if}
        {/each}
        <div class="advance-total">
          <dt>Anzahlung</dt>
          <dd>{amountLabel(plan.gross)}</dd>
        </div>
      </dl>
      {#if Number(plan.earlier) > 0}<p class="form-help">
          Bisher angefordert: {amountLabel(plan.earlier)}. Danach bleiben {amountLabel(left)} abzurechnen.
        </p>{/if}
      <p class="form-help">
        Es entsteht eine Anzahlungsrechnung „{plan.description}“. Den Rest rechnest du später am
        Angebot ab.
      </p>
    {:else if problem}<p class="advance-problem" role="status">{problem}</p>{:else if pending}<p
        class="form-help"
        role="status"
      >
        Wird berechnet …
      </p>{/if}
  </div>

  {#snippet footer()}
    <span class="footer-spacer"></span><button
      type="button"
      class="secondary"
      disabled={creating}
      onclick={onclose}
    >
      Abbrechen
    </button><button class="primary" disabled={creating || pending || !plan}>
      {creating ? "Wird angelegt …" : "Anzahlungsrechnung anlegen"}
    </button>
  {/snippet}
</FormDialog>

<style>
  /* A short number with its unit; the field keeps the width of a few digits. */
  .advance-input {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 9rem;
    max-width: 100%;
    min-width: 0;
  }
  .advance-input.wide {
    width: 12rem;
  }
  .advance-input input {
    flex: 1 1 auto;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .advance-sum {
    display: grid;
    gap: 4px;
    padding: 12px 16px;
    border-radius: var(--ui-control-radius);
    background: var(--theme-surface-muted);
  }
  .advance-sum > div {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 16px;
    min-width: 0;
  }
  .advance-sum dt {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .advance-sum dd {
    margin: 0 0 0 auto;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .advance-sum .advance-total {
    font-weight: 600;
  }
  .advance-problem {
    color: var(--theme-error-text);
  }
</style>
