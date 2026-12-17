<script lang="ts">
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import * as MigrationAPI from "../../../bindings/papierleicht.de/core/service/migrationservice";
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
    LegacyDocument,
  } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    draft,
    company,
    invoices = [],
    focusField = "",
    onsave,
    oncorrect,
    ondirtychange,
    oncancel,
  }: {
    draft: InvoiceDraft;
    company: Company;
    /** Issued invoices to this customer, newest first. */
    invoices?: InvoiceSummary[];
    focusField?: string;
    onsave: (draft: InvoiceDraft) => void;
    /** "Weiter" with an invoice of the app: the window "Stornieren oder korrigieren" takes over. */
    oncorrect?: (invoiceId: string) => void;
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
  const LEGACY = "legacy:";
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
    const fromList = reference !== NONE && reference !== OTHER;
    reference = value;
    const item =
      invoices.find((entry) => entry.id === value) ??
      legacy.find((entry) => LEGACY + entry.id === value);
    if (item) {
      working.precedingInvoiceNumber = item.number;
      working.precedingInvoiceDate = "issueDate" in item ? item.issueDate : item.date;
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
  // Invoices taken over from the old program ("Umzug & Altbestand") of this
  // customer, by name: the archive knows no customer number of the app.
  let legacy = $state<LegacyDocument[]>([]);
  onMount(() => {
    const name = draft.customer?.name?.trim();
    if (!name) return;
    MigrationAPI.Archive({ year: "", direction: "outgoing", source: "", query: name }).then(
      (docs) => {
        const folded = name.toLocaleLowerCase("de");
        legacy = (docs ?? []).filter(
          (d) =>
            d.number &&
            d.kind !== "credit-note" &&
            d.partner.trim().toLocaleLowerCase("de") === folded,
        );
        const number = (draft.precedingInvoiceNumber ?? "").trim();
        const match = legacy.find((d) => d.number === number);
        if (reference === OTHER && match) reference = LEGACY + match.id;
      },
      () => {},
    );
  });
  // A Berichtigte Rechnung is only for invoices from outside the app.
  const own = $derived(kind === "corrected-invoice" ? [] : invoices);
  const pickFromList = $derived(
    (kind === "credit-note" || kind === "corrected-invoice") && own.length + legacy.length > 0,
  );
  // An invoice of the app goes on to the window, which asks what should happen.
  const goesOn = $derived(
    kind === "credit-note" && !!oncorrect && invoices.some((item) => item.id === reference),
  );
  // A correction of an invoice outside the app cannot be set off by the app
  // itself: the user says whether the customer has paid it.
  const asksPaid = $derived(
    kind === "credit-note" && !invoices.some((item) => item.id === reference),
  );
  let paid = $state<"" | "yes" | "no">(
    untrack(() =>
      draft.setOffPreceding
        ? "no"
        : draft.kind === "credit-note" && draft.status === "draft" && draft.precedingInvoiceNumber
          ? "yes"
          : "",
    ),
  );
  // Terms the app wrote itself follow the answer; terms of the user stay.
  const ownTerms =
    /^(Erstattung oder Verrechnung nach Vereinbarung\.|Der Betrag wird erstattet\.|Wird mit Rechnung .* verrechnet\.)?$/;
  function answerPaid() {
    working.setOffPreceding = asksPaid && paid === "no";
    if (!asksPaid || !paid || !ownTerms.test((working.paymentTerms ?? "").trim())) return;
    const number = (working.precedingInvoiceNumber ?? "").trim();
    working.paymentTerms =
      paid === "no" && number
        ? `Wird mit Rechnung ${number} verrechnet.`
        : "Der Betrag wird erstattet.";
  }
  function choose(id: DocumentKind) {
    applyDocumentKind(working, id);
    // A correction starts at the newest invoice; a Berichtigte Rechnung never
    // names one of the app.
    if (id === "credit-note" && reference === NONE && invoices[0]) pickReference(invoices[0].id);
    if (id === "corrected-invoice" && invoices.some((item) => item.id === reference))
      pickReference(NONE);
  }
  function invoiceOption(item: InvoiceSummary): string {
    const state = item.status === "paid" ? " · bezahlt" : "";
    return `${item.number} vom ${dateLabel(item.issueDate)} · ${amountLabel(item.gross)}${state}`;
  }
  function legacyOption(item: LegacyDocument): string {
    return `${item.number}${item.date ? ` vom ${dateLabel(item.date)}` : ""}${item.gross ? ` · ${amountLabel(item.gross)}` : ""}`;
  }
  $effect(() => ondirtychange(JSON.stringify(working) !== initial));
  onDestroy(() => ondirtychange(false));
</script>

{#snippet paidQuestion()}
  <fieldset class="kind-paid" data-field="setOffPreceding">
    <legend>Hat dein Kunde diese Rechnung schon bezahlt?</legend>
    <label>
      <input type="radio" name="preceding-paid" value="no" required bind:group={paid} />
      Nein, noch nicht. Der Betrag wird mit der Rechnung verrechnet, du erstattest nichts.
    </label>
    <label>
      <input type="radio" name="preceding-paid" value="yes" required bind:group={paid} />
      Ja. Du erstattest den Betrag.
    </label>
  </fieldset>
{/snippet}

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
      if (goesOn) oncorrect?.(reference);
      else {
        // A credit note to an invoice from outside the app lowers its amount.
        if (working.kind === "credit-note" && !working.correctionPurpose)
          working.correctionPurpose = "reduce";
        if (working.kind !== "credit-note" && working.correctionPurpose !== "charge")
          working.correctionPurpose = "";
        answerPaid();
        onsave(working);
      }
    }}
    aria-labelledby="invoice-kind-title"
  >
    <header>
      <h2 id="invoice-kind-title">Rechnungsart</h2>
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
          {#if choice.id === "corrected-invoice"}<p class="kind-group">Sonderfall</p>{/if}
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
          {#if kind === choice.id && pickFromList}
            <div class="kind-reference">
              <label>
                Zu Rechnung<select
                  data-field="precedingInvoice"
                  value={reference}
                  onchange={(event) => pickReference(event.currentTarget.value)}
                >
                  {#if kind !== "credit-note"}<option value={NONE}>Bitte wählen</option>{/if}
                  {#if own.length && legacy.length}<optgroup label="In papierleicht">
                      {#each own as item (item.id)}<option value={item.id}>
                          {invoiceOption(item)}
                        </option>{/each}
                    </optgroup><optgroup label="Altbestand">
                      {#each legacy as item (item.id)}<option value={LEGACY + item.id}>
                          {legacyOption(item)}
                        </option>{/each}
                    </optgroup>{:else}
                    {#each own as item (item.id)}<option value={item.id}>
                        {invoiceOption(item)}
                      </option>{/each}
                    {#each legacy as item (item.id)}<option value={LEGACY + item.id}>
                        {legacyOption(item)}
                      </option>{/each}
                  {/if}
                  <option value={OTHER}>Andere Rechnung, nicht in papierleicht …</option>
                </select>
              </label>
              {#if reference === OTHER}<p class="form-help">
                  Liegt sie noch im alten Programm? Übernimm sie unter „Umzug & Altbestand“, dann
                  kannst du sie hier wählen.
                </p>{:else if kind === "credit-note"}<p class="form-help">
                  Danach wählst du: ganz stornieren, Betrag mindern, mehr berechnen oder Fehler
                  beheben.
                </p>{/if}
              {#if asksPaid}{@render paidQuestion()}{/if}
            </div>
          {/if}
        {/each}
      </div>
      {#if kind === "advance" && basis}<p class="form-help">{advanceKindHint(basis)}</p>{/if}
      {#if refersToInvoice(kind, working) && (!pickFromList || reference === OTHER) && !goesOn}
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
          {#if asksPaid && !pickFromList}<div class="wide-setting">
              {@render paidQuestion()}
            </div>{/if}
          <p class="form-help wide-setting">
            {#if kind === "corrected-invoice"}
              Negative Mengen mindern den ursprünglichen Betrag, positive Mengen erhöhen ihn.
              Einzelpreise bleiben positiv. Die ursprüngliche Rechnung bleibt unverändert erhalten.
            {:else if kind === "credit-note"}
              Nummer und Datum der Rechnung, die nicht in papierleicht steht. Sie bleibt
              unverändert.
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
        {goesOn ? "Weiter" : "Übernehmen"}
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
    display: grid;
    gap: 6px;
    max-width: 30rem;
    margin: 0 0 4px 30px;
  }
  .kind-reference label {
    display: grid;
    gap: var(--ui-label-gap);
  }
  .kind-paid {
    display: grid;
    gap: 6px;
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  .kind-paid legend {
    margin-bottom: 4px;
    padding: 0;
    color: var(--theme-muted);
    font-size: var(--ui-label-font-size);
    font-weight: 600;
  }
  .kind-paid label {
    display: flex;
    font-size: 13px;
    gap: 8px;
    align-items: baseline;
  }
  .kind-group {
    margin: 8px 0 0;
    color: var(--theme-muted);
    font-size: var(--ui-label-font-size);
  }
</style>
