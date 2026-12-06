<script lang="ts">
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import DateField from "../../components/DateField.svelte";
  import Icon from "../../components/Icon.svelte";
  import { dismissDialog } from "../../lib/dismissDialog";
  import { clone } from "../../lib/invoiceDraft";
  import {
    advanceKindHint,
    applyDocumentKind,
    documentKind,
    documentKindChoices,
    refersToInvoice,
    type DocumentKind,
  } from "../../lib/invoiceKind";
  import { onDestroy, onMount, untrack } from "svelte";
  import type { Company, InvoiceDraft } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    draft,
    company,
    focusField = "",
    onsave,
    ondirtychange,
    oncancel,
  }: {
    draft: InvoiceDraft;
    company: Company;
    focusField?: string;
    onsave: (draft: InvoiceDraft) => void;
    ondirtychange: (dirty: boolean) => void;
    oncancel: () => void;
  } = $props();
  let dialog: HTMLDialogElement;
  // A draft without a reference leaves both fields out; the inputs need a text.
  let working: InvoiceDraft = $state(
    untrack(() => ({
      ...clone(draft),
      precedingInvoiceNumber: draft.precedingInvoiceNumber ?? "",
      precedingInvoiceDate: draft.precedingInvoiceDate ?? "",
    })),
  );
  const initial = untrack(() => JSON.stringify(working));
  const kind = $derived(documentKind(working));
  const choices = documentKindChoices();
  // Only Soll-Versteuerung ties the tax of an advance to the payment; a
  // Kleinunternehmer has no tax to place and gets no sentence on it.
  let basis = $state<"" | "soll" | "ist">("");
  onMount(() => {
    dialog.showModal();
    (
      (focusField && dialog.querySelector<HTMLElement>(`[data-field="${focusField}"]`)) ||
      dialog.querySelector<HTMLElement>("input[type=radio]:checked")
    )?.focus();
    if (company.smallBusiness) return;
    API.TaxSetup().then(
      (setup) => (basis = setup.taxBasis === "ist" ? "ist" : "soll"),
      () => {},
    );
  });
  function choose(id: DocumentKind) {
    applyDocumentKind(working, id);
  }
  $effect(() => ondirtychange(JSON.stringify(working) !== initial));
  onDestroy(() => ondirtychange(false));
</script>

<dialog
  use:dismissDialog
  aria-labelledby="invoice-kind-title"
  bind:this={dialog}
  class="invoice-settings-dialog"
  oncancel={(event) => {
    event.preventDefault();
    oncancel();
  }}
>
  <form
    class="modal page-settings invoice-kind-dialog"
    onsubmit={(event) => {
      event.preventDefault();
      onsave(working);
    }}
    aria-labelledby="invoice-kind-title"
  >
    <header>
      <h2 id="invoice-kind-title">Art des Belegs</h2>
      <button
        type="button"
        aria-label="Schließen"
        class="dialog-close"
        title="Schließen (Esc)"
        onclick={oncancel}
      >
        <Icon name="close" />
      </button>
    </header>
    <div class="page-settings-body">
      <div
        class="choice-rows"
        role="radiogroup"
        aria-labelledby="invoice-kind-title"
        data-field="kind"
      >
        {#each choices as choice (choice.id)}
          <label class="choice-row" class:selected={kind === choice.id}>
            <input
              type="radio"
              name="document-kind"
              value={choice.id}
              checked={kind === choice.id}
              onchange={() => choose(choice.id)}
            />
            <span class="choice-row-text">
              <strong>{choice.label}</strong>
              <small>{choice.hint}</small>
            </span>
          </label>
        {/each}
      </div>
      {#if kind === "advance" && basis}<p class="form-help">{advanceKindHint(basis)}</p>{/if}
      {#if refersToInvoice(kind, working)}
        <div class="form-grid cols-2">
          <label>
            Ursprüngliche Rechnungsnummer<input
              data-field="precedingInvoiceNumber"
              required={kind === "corrected-invoice"}
              bind:value={working.precedingInvoiceNumber}
            />
          </label>
          <label>
            Ursprüngliches Rechnungsdatum<DateField
              data-field="precedingInvoiceDate"
              bind:value={working.precedingInvoiceDate}
            />
          </label>
          <p class="form-help wide-setting">
            {#if kind === "corrected-invoice"}
              Negative Mengen mindern den ursprünglichen Betrag, positive Mengen erhöhen ihn.
              Einzelpreise bleiben positiv. Die ursprüngliche Rechnung bleibt unverändert erhalten.
            {:else if kind === "credit-note"}
              Gehört die Gutschrift zu einer Rechnung, nenne ihre Nummer und ihr Datum. Die
              ursprüngliche Rechnung bleibt unverändert erhalten.
            {:else}
              Die Rechnung nennt diese frühere Rechnung als Bezug. Leere die Nummer, wenn sie keinen
              hat.
            {/if}
          </p>
        </div>
      {/if}
    </div>
    <footer>
      <button type="button" class="secondary" onclick={oncancel}>Abbrechen</button><button
        class="primary"
      >
        Übernehmen
      </button>
    </footer>
  </form>
</dialog>

<style>
  .invoice-kind-dialog .page-settings-body {
    display: grid;
    gap: 14px;
  }
  .invoice-kind-dialog .form-help {
    margin: 0;
  }
</style>
