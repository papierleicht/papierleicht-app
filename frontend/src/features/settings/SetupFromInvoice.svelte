<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { onDestroy } from "svelte";
  import { Dialogs } from "@wailsio/runtime";
  import type { Company } from "../../../bindings/papierleicht.de/core/model/models";
  import { serviceErrorMessage } from "../../lib/errors";
  import { isFileDialogCancellation, waitForFileDialog } from "../../lib/fileDialog";
  import { migration, type SetupInvoice } from "../../lib/migration-api";
  import { applySetupInvoice, partyLine, type TakenInvoice } from "../../lib/setupInvoice";
  import Notice from "../../components/Notice.svelte";

  // Who already wrote an e-invoice starts from it.
  let {
    company,
    taken = $bindable(),
    ontaken,
  }: {
    company: Company;
    taken: TakenInvoice | null;
    ontaken: (invoice: SetupInvoice) => void;
  } = $props();

  let asked = $state<{ path: string; invoice: SetupInvoice } | null>(null);
  let opening = $state(false);
  let error = $state("");
  const closing = new AbortController();
  onDestroy(() => closing.abort());

  const day = (value: string) => value.split("-").reverse().join(".");

  async function open() {
    if (opening) return;
    opening = true;
    error = "";
    try {
      const picked = await waitForFileDialog(
        () =>
          Dialogs.OpenFile({
            Title: "E-Rechnung wählen",
            CanChooseFiles: true,
            AllowsMultipleSelection: false,
            Filters: [{ DisplayName: "E-Rechnungen", Pattern: "*.pdf;*.xml" }],
          }),
        closing.signal,
      );
      const path = Array.isArray(picked) ? picked[0] : picked;
      if (!path) return;
      asked = { path, invoice: await migration.previewSetupInvoice(path) };
    } catch (cause) {
      if (!isFileDialogCancellation(cause))
        error = serviceErrorMessage(cause, "Die Rechnung ließ sich nicht öffnen.");
    } finally {
      opening = false;
    }
  }

  function accept() {
    if (!asked) return;
    applySetupInvoice(company, asked.invoice);
    taken = {
      ...asked,
      customer: Boolean(asked.invoice.customer.name),
      number: Boolean(asked.invoice.next),
    };
    ontaken(asked.invoice);
    asked = null;
  }
</script>

<section class="from-invoice" aria-labelledby="from-invoice-title">
  {#if asked}
    <h2 id="from-invoice-title">Bist du der Absender dieser Rechnung?</h2>
    <dl>
      <div>
        <dt>Rechnung</dt>
        <dd>
          {asked.invoice.number}{asked.invoice.issueDate && ` vom ${day(asked.invoice.issueDate)}`}
        </dd>
      </div>
      <div>
        <dt>Absender</dt>
        <dd>{partyLine(asked.invoice.company)}</dd>
      </div>
      <div>
        <dt>Empfänger</dt>
        <dd>{partyLine(asked.invoice.customer)}</dd>
      </div>
    </dl>
    <div class="actions">
      <button type="button" class="primary" onclick={accept}>Ja, Angaben übernehmen</button>
      <button type="button" class="secondary" onclick={open}>Andere Rechnung</button>
      <button type="button" class="text" onclick={() => (asked = null)}>Abbrechen</button>
    </div>
  {:else if taken}
    <h2 id="from-invoice-title">Übernommen aus Rechnung {taken.invoice.number}</h2>
    <p class="form-help">
      Prüfe deine Angaben auf den nächsten Seiten. Die Rechnung kommt am Ende unverändert in den
      Altbestand.
    </p>
    {#if taken.invoice.customer.name}<label>
        <input type="checkbox" bind:checked={taken.customer} />
        <span>{taken.invoice.customer.name} als Kunden anlegen</span>
      </label>{/if}
    {#if taken.invoice.next}<label>
        <input type="checkbox" bind:checked={taken.number} />
        <span>
          Das ist meine neueste Rechnung, weiter mit Nummer {taken.invoice.next}
        </span>
      </label>{/if}
    <div class="actions">
      <button type="button" class="text" onclick={open}>Andere Rechnung</button>
      <button type="button" class="text" onclick={() => (taken = null)}>
        Nur die Angaben behalten
      </button>
    </div>
  {:else}
    <div class="offer">
      <div>
        <h2 id="from-invoice-title">
          Schon eine <Term id="e-rechnung">E-Rechnung</Term> geschrieben?
        </h2>
        <p class="form-help">
          Öffne sie als <Term id="zugferd">ZUGFeRD</Term>-PDF oder <Term id="xrechnung">
            XRechnung
          </Term>. Die App füllt deine Angaben daraus aus und zählt die Rechnungsnummer weiter.
        </p>
      </div>
      <button type="button" class="secondary" disabled={opening} onclick={open}>
        Rechnung öffnen
      </button>
    </div>
  {/if}
  {#if error}<Notice tone="error" role="alert"><p>{error}</p></Notice>{/if}
</section>

<style>
  .from-invoice {
    display: grid;
    gap: 12px;
    margin: 0 0 20px;
    padding: 16px 0;
    border-block: 1px solid var(--theme-border);
  }
  h2 {
    margin: 0;
    font-size: var(--ui-subsection-title-size);
  }
  .form-help {
    margin: 4px 0 0;
  }
  .offer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 20px;
  }
  .offer > div {
    flex: 1 1 20rem;
    min-width: 0;
  }
  dl {
    display: grid;
    gap: 4px;
    margin: 0;
    font-size: 13px;
  }
  dl > div {
    display: grid;
    grid-template-columns: 6rem minmax(0, 1fr);
    gap: 12px;
  }
  dt {
    color: var(--theme-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  label {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    font-size: 13px;
    font-weight: 400;
  }
  label input {
    flex: none;
    width: auto;
    min-height: 0;
    margin: 2px 0 0;
    accent-color: var(--theme-accent);
  }
  label span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  button.text {
    padding-inline: 0;
    font-size: 13px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
  }
</style>
