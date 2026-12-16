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
  import { amountLabel, dateLabel } from "../../lib/format";
  import { onDestroy, onMount, untrack } from "svelte";
  import type {
    Company,
    InvoiceDraft,
    InvoiceSummary,
  } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    draft,
    company,
    invoices = [],
    focusField = "",
    onsave,
    ondirtychange,
    oncancel,
  }: {
    draft: InvoiceDraft;
    company: Company;
    /** Issued invoices to this customer, newest first. */
    invoices?: InvoiceSummary[];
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
  // A credit note picks the invoice it belongs to from the customer's issued
  // invoices; only one from outside the app needs its number typed. Issuing
  // then links the two as "Stornieren oder korrigieren" does.
  const OTHER = "other";
  const NONE = "";
  let reference = $state(
    untrack(() => {
      const number = (draft.precedingInvoiceNumber ?? "").trim();
      if (!number) return NONE;
      const match = invoices.find(
        (item) =>
          item.number === number &&
          (!draft.precedingInvoiceDate || item.issueDate === draft.precedingInvoiceDate),
      );
      return match ? match.id : OTHER;
    }),
  );
  function pickReference(value: string) {
    const fromList = invoices.some((item) => item.id === reference);
    reference = value;
    const item = invoices.find((entry) => entry.id === value);
    if (item) {
      working.precedingInvoiceNumber = item.number;
      working.precedingInvoiceDate = item.issueDate;
    } else if (value === NONE || fromList) {
      working.precedingInvoiceNumber = "";
      working.precedingInvoiceDate = "";
    }
  }
  const kind = $derived(documentKind(working));
  const choices = documentKindChoices();
  // Only Soll-Versteuerung ties the tax of an advance to the payment; a
  // Kleinunternehmer has no tax to place and gets no sentence on it.
  let basis = $state<"" | "soll" | "ist">("");
  onMount(() => {
    dialog.showModal();
    const field =
      focusField === "precedingInvoiceNumber" && pickFromList ? "precedingInvoice" : focusField;
    (
      (field && dialog.querySelector<HTMLElement>(`[data-field="${field}"]`)) ||
      dialog.querySelector<HTMLElement>("input[type=radio]:checked")
    )?.focus();
    if (company.smallBusiness) return;
    API.TaxSetup().then(
      (setup) => (basis = setup.taxBasis === "ist" ? "ist" : "soll"),
      () => {},
    );
  });
  const pickFromList = $derived(kind === "credit-note" && invoices.length > 0);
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
      {#if pickFromList}
        <div class="form-grid kind-reference">
          <label>
            Zu Rechnung<select
              data-field="precedingInvoice"
              value={reference}
              onchange={(event) => pickReference(event.currentTarget.value)}
            >
              <option value={NONE}>Ohne Bezug</option>
              {#each invoices as item (item.id)}
                <option value={item.id}>
                  {item.number} vom {dateLabel(item.issueDate)} · {amountLabel(item.gross)}
                </option>
              {/each}
              <option value={OTHER}>Andere Rechnung, nicht in papierleicht …</option>
            </select>
          </label>
        </div>
        {#if reference !== NONE && reference !== OTHER}<p class="form-help">
            Die Rechnung bleibt unverändert. Beim Ausstellen wird die Gutschrift mit ihr verrechnet.
          </p>{/if}
      {/if}
      {#if refersToInvoice(kind, working) && (!pickFromList || reference === OTHER)}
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
            {:else if kind === "credit-note" && pickFromList}
              Nummer und Datum der Rechnung, die nicht in papierleicht steht. Sie bleibt
              unverändert.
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
  .kind-reference {
    max-width: 30rem;
  }
</style>
