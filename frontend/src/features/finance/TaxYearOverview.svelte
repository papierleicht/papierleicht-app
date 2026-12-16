<script lang="ts">
  import Term from "../../components/Term.svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    FinanceFigure,
    TaxOverview,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import { serviceErrorMessage } from "../../lib/errors";
  import ChevronRightIcon from "@lucide/svelte/icons/chevron-right";
  import EntriesDialog from "./EntriesDialog.svelte";
  import { amountLabel, dateLabel } from "../../lib/format";
  import type { TaxTask } from "../../lib/taxTasks";

  // The year by kind of tax: what went out, what is still open or set aside,
  // and what comes next. Framed like the panels under "Konto & Finanzen".
  let {
    overview,
    year = $bindable(),
    years,
    current,
    nextVAT,
    onopen,
    onchanged,
  }: {
    overview: TaxOverview;
    year: number;
    years: number[];
    /** The running year: only then do "open" and "next" values apply. */
    current: boolean;
    /** The next Voranmeldung still to file, if any. */
    nextVAT: TaxTask | null;
    onopen: (taskId: string) => void;
    /** Runs after a year was marked as paid or the mark taken back. */
    onchanged: () => Promise<void>;
  } = $props();

  // The Freibetrag of § 11 Abs. 1 Satz 3 Nr. 1 GewStG; above it a
  // Gewerbesteuererklärung is due (§ 25 Abs. 1 Nr. 1 GewStDV).
  const allowance = 24500;
  const taxes = $derived(overview.taxes);
  const setup = $derived(overview.setup);
  const annual = $derived(overview.annual?.find((a) => a.year === year));
  const trade = $derived(setup.activity !== "freelance");
  const profit = $derived(Number(taxes.profit) || 0);
  const value = (f: FinanceFigure) => Number(f.amount) || 0;
  const paid = $derived(
    value(taxes.vatPaid) + value(taxes.incomeTaxPaid) + (trade ? value(taxes.tradeTaxPaid) : 0),
  );
  // The reserve of the shown year, and earlier years that are still set aside:
  // their tax is usually assessed long after the year has ended.
  const reserve = $derived(taxes.reserve ?? null);
  type Earlier = {
    tax: "income" | "trade";
    name: string;
    year: number;
    target: string;
    paid: string;
    reserve: string;
  };
  const earlier = $derived.by((): Earlier[] => {
    if (!current) return [];
    const list: Earlier[] = [];
    for (const y of taxes.years ?? []) {
      if (y.running) continue;
      if (!y.incomeTaxSettled && Number(y.incomeTaxReserve) > 0)
        list.push({
          tax: "income",
          name: "Einkommensteuer",
          year: y.year,
          target: y.incomeTax,
          paid: y.incomeTaxPaid,
          reserve: y.incomeTaxReserve,
        });
      if (y.tradeTax && !y.tradeTaxSettled && Number(y.tradeTaxReserve) > 0)
        list.push({
          tax: "trade",
          name: "Gewerbesteuer",
          year: y.year,
          target: y.tradeTaxAmount,
          paid: y.tradeTaxPaid,
          reserve: y.tradeTaxReserve,
        });
    }
    return list;
  });
  // A trade sets aside for the Gewerbesteuer once its Hebesatz is known.
  const tradeReserved = $derived(trade && taxes.tradeTaxReserve.available);
  const reserved = $derived(
    (reserve && !reserve.incomeTaxSettled ? value(taxes.incomeTaxReserve) : 0) +
      (reserve && tradeReserved && !reserve.tradeTaxSettled ? value(taxes.tradeTaxReserve) : 0),
  );
  const open = $derived(
    (current ? Math.max(value(taxes.vatOpen), 0) : 0) +
      reserved +
      earlier.reduce((sum, y) => sum + Number(y.reserve), 0),
  );
  let shown = $state<FinanceFigure | null>(null);

  let busy = $state(false);
  let error = $state("");
  async function settle(tax: "income" | "trade", taxYear: number, settled: boolean) {
    busy = true;
    error = "";
    try {
      await API.SetTaxYearSettled(tax, taxYear, settled);
      await onchanged();
    } catch (cause) {
      error = serviceErrorMessage(cause, "Das Jahr konnte nicht markiert werden.");
    } finally {
      busy = false;
    }
  }
</script>

<section class="tax-year" aria-labelledby="tax-year-title">
  <header class="tax-year-head">
    <h2 id="tax-year-title">Steuern {year}</h2>
    <select class="year-select" bind:value={year} aria-label="Jahr">
      {#each years as y}<option value={y}>{y}</option>{/each}
    </select>
  </header>
  <p class="headline">
    {current ? "Bisher gezahlt" : "Gezahlt"}
    <strong>{amountLabel(paid)}</strong>{#if current || open > 0}{" "}·
      {current ? "offen und zurückgelegt" : "noch zurückgelegt"}
      <strong>{amountLabel(open)}</strong>{/if}
  </p>
  <p class="hint">
    Gezahlt nach den Bankumsätzen, die du als Steuer eingeordnet hast. Die Rücklage für
    {trade ? "Einkommen- und Gewerbesteuer" : "die Einkommensteuer"} ist eine Schätzung, wie du sie unter
    „Konto & Finanzen“ eingestellt hast, kein Steuerbescheid.
  </p>
  {#if error}<p class="hint missing" role="alert">{error}</p>{/if}

  <div class="tax-rows" role="table" aria-label="Steuern {year} nach Art">
    <div class="tax-row tax-row-head" role="row">
      <span role="columnheader">Steuer</span>
      <span role="columnheader" class="num">Gezahlt</span>
      <span role="columnheader" class="num">{current ? "Offen / Rücklage" : "Rücklage"}</span>
      <span role="columnheader">Als Nächstes</span>
    </div>

    <div class="tax-row" role="row">
      <span class="what" role="cell">
        <strong>Umsatzsteuer</strong><small>
          {setup.smallBusiness
            ? "Als Kleinunternehmer nur bei Reverse Charge"
            : "Auf deine Umsätze, minus Vorsteuer, ans Finanzamt"}
        </small>
      </span>
      <span class="num" role="cell">
        <button type="button" class="amount" onclick={() => (shown = taxes.vatPaid)}>
          {amountLabel(taxes.vatPaid.amount)}
        </button><small class="narrow-label">gezahlt</small>
      </span>
      <span class="num" role="cell">
        {#if current}<button type="button" class="amount" onclick={() => (shown = taxes.vatOpen)}>
            {amountLabel(taxes.vatOpen.amount)}
          </button><small>offen</small>{/if}
      </span>
      <span class="next" role="cell">
        {#if nextVAT}<button type="button" class="next-task" onclick={() => onopen(nextVAT.id)}>
            <span>
              {nextVAT.title.replace("Umsatzsteuer-", "")}<small>
                bis {dateLabel(nextVAT.due)}
              </small>
            </span><ChevronRightIcon size={16} aria-hidden="true" />
          </button>{:else}<small>Nichts offen</small>{/if}
      </span>
    </div>

    <div class="tax-row" role="row">
      <span class="what" role="cell">
        <strong><Term id="einkommensteuer">Einkommensteuer</Term></strong><small>
          Auf deinen Gewinn, mit Soli und ggf. Kirchensteuer, privat gezahlt
        </small>
      </span>
      <span class="num" role="cell">
        <button type="button" class="amount" onclick={() => (shown = taxes.incomeTaxPaid)}>
          {amountLabel(taxes.incomeTaxPaid.amount)}
        </button><small class="narrow-label">gezahlt</small>
      </span>
      <span class="num" role="cell">
        {#if reserve?.incomeTaxSettled}
          <small>als bezahlt markiert</small>
          <button
            type="button"
            class="mark"
            disabled={busy}
            onclick={() => settle("income", year, false)}
          >
            Zurücknehmen
          </button>
        {:else if reserve}
          <button type="button" class="amount" onclick={() => (shown = taxes.incomeTaxReserve)}>
            {amountLabel(taxes.incomeTaxReserve.amount)}
          </button><small>Rücklage</small>
          {#if !reserve.running}<button
              type="button"
              class="mark"
              disabled={busy}
              onclick={() => settle("income", year, true)}
            >
              Als bezahlt markieren
            </button>{/if}
        {/if}
      </span>
      <span class="next" role="cell">
        {#if current && taxes.incomeTaxNext}<small>
            <Term id="vorauszahlungen">Vorauszahlung</Term>
            {dateLabel(taxes.incomeTaxNext)}, falls festgesetzt
          </small>{/if}
        {#if annual}<button
            type="button"
            class="next-task"
            onclick={() => onopen(`annual:${annual.year}`)}
          >
            <span>
              Erklärung {annual.year}<small>
                {annual.filing
                  ? `übermittelt am ${dateLabel(annual.filing.submittedOn)}`
                  : `bis ${dateLabel(annual.due)}`}
              </small>
            </span><ChevronRightIcon size={16} aria-hidden="true" />
          </button>{/if}
      </span>
    </div>

    {#if trade}
      <div class="tax-row" role="row">
        <span class="what" role="cell">
          <strong><Term id="gewerbesteuer">Gewerbesteuer</Term></strong><small>
            {setup.activity === "trade"
              ? "Auf den Gewerbeertrag über 24.500 €, an die Gemeinde"
              : "Nur bei einem Gewerbe; lege die Tätigkeit im Steuerprofil fest"}
          </small>
        </span>
        <span class="num" role="cell">
          <button type="button" class="amount" onclick={() => (shown = taxes.tradeTaxPaid)}>
            {amountLabel(taxes.tradeTaxPaid.amount)}
          </button><small class="narrow-label">gezahlt</small>
        </span>
        <span class="num" role="cell">
          {#if !tradeReserved}
            {#if current && setup.activity === "trade"}<small>
                Ohne Hebesatz keine Rücklage, unter „Konto & Finanzen“
              </small>{/if}
          {:else if reserve?.tradeTaxSettled}
            <small>als bezahlt markiert</small>
            <button
              type="button"
              class="mark"
              disabled={busy}
              onclick={() => settle("trade", year, false)}
            >
              Zurücknehmen
            </button>
          {:else if reserve}
            <button type="button" class="amount" onclick={() => (shown = taxes.tradeTaxReserve)}>
              {amountLabel(taxes.tradeTaxReserve.amount)}
            </button><small>Rücklage</small>
            {#if !reserve.running}<button
                type="button"
                class="mark"
                disabled={busy}
                onclick={() => settle("trade", year, true)}
              >
                Als bezahlt markieren
              </button>{/if}
          {/if}
        </span>
        <span class="next" role="cell">
          {#if current && taxes.tradeTaxNext}<small>
              Vorauszahlung {dateLabel(taxes.tradeTaxNext)}, falls festgesetzt
            </small>{/if}
          <small>
            Gewinn laut EÜR {amountLabel(taxes.profit)}: {#if profit > allowance}über dem <Term
                id="freibetrag-gewerbesteuer"
              >
                Freibetrag
              </Term>, Erklärung abgeben{:else}unter dem <Term id="freibetrag-gewerbesteuer">
                Freibetrag
              </Term> von 24.500 €{/if}
          </small>
        </span>
      </div>
    {/if}
  </div>

  {#if earlier.length}
    <div class="earlier">
      <h3>Aus früheren Jahren noch zurückgelegt</h3>
      <p class="hint">
        Die Rücklage für ein Jahr bleibt, bis seine Steuer bezahlt ist: Der Bescheid kommt oft erst
        ein Jahr später, manchmal zusammen mit Vorauszahlungen für das laufende Jahr.
      </p>
      <ul>
        {#each earlier as y (y.tax + y.year)}
          <li>
            <span class="what">
              <strong>{y.name} {y.year}</strong><small>
                Schätzung {amountLabel(y.target)}, für {y.year} gezahlt {amountLabel(y.paid)}
              </small>
            </span>
            <span class="earlier-amount">{amountLabel(y.reserve)}</span>
            <button
              type="button"
              class="secondary"
              disabled={busy}
              onclick={() => settle(y.tax, y.year, true)}
            >
              Als bezahlt markieren
            </button>
          </li>
        {/each}
      </ul>
    </div>
  {/if}
</section>

{#if shown}
  <EntriesDialog
    title={shown.label}
    description={shown.explanation}
    entries={shown.entries ?? []}
    onclose={() => (shown = null)}
  />
{/if}

<style>
  /* Framed like the panels under "Konto & Finanzen". */
  .tax-year {
    padding: var(--ui-card-padding);
    background: var(--theme-surface);
    border: 1px solid var(--theme-border);
    border-radius: 12px;
    min-width: 0;
    /* The rows follow the panel's width, not the window's. */
    container-type: inline-size;
  }
  .tax-year-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
  }
  /* Size and weight come from the app's section title. */
  .tax-year-head h2 {
    margin: 0;
    color: var(--theme-text);
  }
  .year-select {
    width: auto;
    margin-left: auto;
  }
  .headline {
    margin: 8px 0 2px;
    font-size: 15px;
    color: var(--theme-text);
  }
  .headline strong {
    font-size: 22px;
    font-variant-numeric: tabular-nums;
  }
  .hint {
    margin: 0 0 14px;
    font-size: 12px;
    line-height: 1.5;
    color: var(--theme-muted);
  }
  .tax-rows {
    border: 1px solid var(--theme-border);
    border-radius: 10px;
    overflow: hidden;
  }
  .tax-row {
    display: grid;
    grid-template-columns: minmax(0, 1.6fr) minmax(7rem, 0.8fr) minmax(8rem, 0.9fr) minmax(
        0,
        1.5fr
      );
    gap: 4px 16px;
    align-items: start;
    padding: 12px 14px;
    border-top: 1px solid var(--theme-border);
    font-size: 13px;
  }
  .tax-row:first-child {
    border-top: 0;
  }
  .tax-row-head {
    padding-block: 8px;
    background: var(--theme-surface-muted);
    font-size: 12px;
    font-weight: 600;
    color: var(--theme-muted);
  }
  .what,
  .num,
  .next {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .what small,
  .num small,
  .next small {
    font-size: 12px;
    line-height: 1.45;
    color: var(--theme-muted);
    overflow-wrap: anywhere;
  }
  .num {
    align-items: flex-end;
    text-align: right;
  }
  .narrow-label {
    display: none;
  }
  .missing {
    color: var(--theme-warning-text);
  }
  .amount {
    padding: 0;
    border: 0;
    background: none;
    color: var(--theme-text);
    font: inherit;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    cursor: pointer;
    text-decoration: underline dotted var(--theme-muted);
    text-underline-offset: 3px;
  }
  .amount:hover {
    color: var(--theme-accent);
  }
  .mark {
    padding: 0;
    border: 0;
    background: none;
    color: var(--theme-accent);
    font: inherit;
    font-size: 12px;
    cursor: pointer;
  }
  .mark:hover {
    text-decoration: underline;
  }
  .earlier {
    margin-top: 16px;
  }
  .earlier h3 {
    margin: 0 0 2px;
    font-size: var(--ui-subsection-title-size);
    color: var(--theme-text);
  }
  .earlier .hint {
    margin-bottom: 8px;
  }
  .earlier ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--theme-border);
    border-radius: 10px;
  }
  .earlier li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding: 10px 14px;
    border-top: 1px solid var(--theme-border);
    font-size: 13px;
  }
  .earlier li:first-child {
    border-top: 0;
  }
  .earlier .what {
    flex: 1 1 14rem;
  }
  .earlier-amount {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .next-task {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
    padding: 6px 8px;
    margin: -2px 0 0 -8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--theme-text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .next-task span {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    font-weight: 600;
  }
  .next-task small {
    font-weight: 400;
  }
  .next-task:hover {
    background: var(--theme-surface-muted);
  }
  @container (max-width: 760px) {
    .tax-row {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .tax-row-head {
      display: none;
    }
    .tax-row .what {
      grid-row: span 2;
    }
    .narrow-label {
      display: block;
    }
    .tax-row .num {
      grid-column: 2;
    }
    .tax-row .next {
      grid-column: 1 / -1;
    }
  }
</style>
