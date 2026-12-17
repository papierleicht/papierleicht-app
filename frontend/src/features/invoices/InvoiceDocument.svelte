<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { draftPurpose } from "../../lib/correction";
  import PaletteIcon from "@lucide/svelte/icons/palette";
  import IssuedInvoicePDF from "./IssuedInvoicePDF.svelte";
  import InvoiceHTML from "./InvoiceHTML.svelte";
  import InvoiceFieldsDialog from "./InvoiceFieldsDialog.svelte";
  import InvoiceKindDialog from "./InvoiceKindDialog.svelte";
  import InvoiceNumberDialog from "./InvoiceNumberDialog.svelte";
  import { applyNumberChoice } from "../../lib/invoiceNumber";
  import { documentKindFixed, documentKindLine } from "../../lib/invoiceKind";
  import Icon from "../../components/Icon.svelte";
  import { taxLabel } from "../../lib/tax";
  import { linkText } from "../../lib/links";
  import type {
    Company,
    InvoiceDraft,
    InvoiceSummary,
  } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    draft = $bindable(),
    company,
    kind = "invoice",
    validUntil = $bindable(""),
    editable,
    load,
    renderKey = "",
    disabled = false,
    previewPending = false,
    onchange,
    onsettings,
    onedittax,
    oneditcompany,
    oneditdesign,
    onchangecustomer,
    oneditline,
    oneditorstatechange,
    invoices = [],
    oncorrect,
    onchangecorrection,
  }: {
    draft: InvoiceDraft;
    company: Company;
    /** Quotes use the same editor; their document carries the quote's own state. */
    kind?: "invoice" | "quote";
    validUntil?: string;
    /** Defaults to the draft status; a quote decides by its own status. */
    editable?: boolean;
    load?: (draft: InvoiceDraft) => Promise<string>;
    renderKey?: string;
    disabled?: boolean;
    previewPending?: boolean;
    onchange: () => void;
    /** Opens the invoice or quote settings dialog. */
    onsettings: () => void;
    onedittax: () => void;
    oneditcompany: () => void;
    /** Opens the settings of the documents' look; without it, nothing offers them. */
    oneditdesign?: () => void;
    onchangecustomer: () => void;
    oneditline: (index: number) => void;
    oneditorstatechange: (dirty: boolean) => void;
    /** Issued invoices to this customer, newest first: what a credit note may refer to. */
    invoices?: InvoiceSummary[];
    /** "Stornieren oder korrigieren" chosen under "Rechnungsart" for an invoice of the app. */
    oncorrect?: (invoiceId: string) => void;
    /** "Ändern" on a correction: its own window instead of "Rechnungsart". */
    onchangecorrection?: () => void;
  } = $props();
  let editing = $state(""),
    focusField = $state("");
  const canEdit = $derived(editable ?? draft.status === "draft");
  // The tax case only shows when it does not come from the defaults.
  const deviatingTax = $derived(draft.taxSource !== "company");
  const taxSourceLabel = $derived(
    draft.taxSource === "customer"
      ? "Aus Kundenvorgaben"
      : kind === "invoice"
        ? "Nur für diese Rechnung"
        : "Nur für dieses Angebot",
  );
  function edit(part: string) {
    if (disabled || !canEdit) return;
    focusField = "";
    if (part === "number" && kind !== "invoice") part = "dates";
    if (part === "company") oneditcompany();
    else if (part === "lines") oneditline(0);
    else editing = part;
  }
  // A credit note on a remainder invoice either cancels it or only lowers the
  // price; the store decides on issue (see model.RemainderEffect).
  function toggleRemainderEffect() {
    if (disabled || !canEdit) return;
    draft.remainderEffect = draft.remainderEffect === "reduce" ? "cancel" : "reduce";
    onchange();
  }
  export function editField(field: string) {
    const part = ["disablePaymentQR", "hidePaymentQRDetails"].includes(field)
      ? "qr"
      : field === "number"
        ? "number"
        : ["kind", "advancePayment", "precedingInvoiceNumber", "precedingInvoiceDate"].includes(
              field,
            )
          ? "kind"
          : field.startsWith("customer.")
            ? "customer"
            : ["paymentTerms", "paymentReference", "notes", "taxExemptionReason"].includes(field)
              ? "payment"
              : "dates";
    edit(part);
    focusField = field;
  }
  function save(value: InvoiceDraft, quote: { validUntil: string }) {
    if (value.taxExemptionReason !== draft.taxExemptionReason) draft.taxSource = "manual";
    if (editing === "qr") {
      draft.disablePaymentQR = value.disablePaymentQR;
      draft.hidePaymentQRDetails = value.hidePaymentQRDetails;
    } else if (editing === "customer") draft.customer = value.customer;
    else if (editing === "dates") {
      for (const key of [
        "issueDate",
        "deliveryDate",
        "periodStart",
        "periodEnd",
        "dueDate",
        "deliveryCountry",
        "buyerReference",
      ] as const)
        draft[key] = value[key];
      draft.customer.paymentTermDays = value.customer.paymentTermDays;
      if (kind === "quote") validUntil = quote.validUntil;
    } else
      for (const key of [
        "paymentTerms",
        "paymentReference",
        "notes",
        "taxExemptionReason",
      ] as const)
        draft[key] = value[key];
    editing = "";
    onchange();
  }
</script>

<!-- Invoices and quotes share this editor: one toolbar above the clickable
     document. It names the kind and, only where it differs from the defaults,
     the tax case; the number is changed on the sheet itself. -->
{#if canEdit}
  <div class="document-edit-help no-print">
    {#if kind === "invoice" || deviatingTax}<span class="document-facts">
        {#if kind === "invoice"}<span class="document-fact">
            <span>Art: {documentKindLine(draft)}</span>
            {#if !documentKindFixed(draft)}<button
                type="button"
                class="text"
                aria-label="Rechnungsart ändern"
                {disabled}
                onclick={() =>
                  onchangecorrection && draftPurpose(draft) ? onchangecorrection() : edit("kind")}
              >
                Ändern
              </button>{/if}
          </span>{/if}
        {#if deviatingTax}<span class="document-fact">
            <span>Steuerfall: {taxLabel(draft.taxTreatment)} · {taxSourceLabel}</span>
            <button
              type="button"
              class="text"
              aria-label="Steuerfall ändern"
              {disabled}
              onclick={onedittax}
            >
              Ändern
            </button>
          </span>{/if}
      </span>{/if}
    <span class="document-edit-actions">
      {#if oneditdesign}<button class="text" {disabled} onclick={oneditdesign}>
          <PaletteIcon size={16} aria-hidden="true" />
          Design
        </button>{/if}
      <button class="text" {disabled} onclick={onsettings}>
        <Icon name="page-settings" size={16} />
        {kind === "invoice" ? "Rechnungseinstellungen" : "Angebotseinstellungen"}
      </button>
    </span>
  </div>
{/if}
<div class="document-stage">
  {#if !canEdit && kind === "invoice" && documentKindLine(draft) !== "Rechnung"}<p
      class="form-help tax-line kind-line"
    >
      <span>Art: {documentKindLine(draft)}</span>
    </p>{/if}
  {#if kind === "invoice" && draft.kind === "credit-note" && draft.remainderEffect}<p
      class="form-help tax-line"
    >
      <span>
        {#if draft.remainderEffect === "reduce"}Wirkung: mindert den Preis, die Anzahlungen bleiben
          abgerechnet{:else if canEdit}Wirkung: storniert die Restrechnung, wenn die Stornorechnung
          den ganzen Rest zurücknimmt. Ihre Anzahlungen sind dann wieder frei.{:else}Wirkung:
          storniert die Restrechnung, ihre Anzahlungen sind wieder frei{/if}
      </span>
      {#if canEdit}<button type="button" class="text" {disabled} onclick={toggleRemainderEffect}>
          {draft.remainderEffect === "reduce" ? "Stattdessen stornieren" : "Nur mindern"}
        </button>{/if}
    </p>{/if}
  {#if canEdit && kind === "invoice" && draft.disablePaymentQR}
    <div class="qr-settings-action no-print">
      <button type="button" class="text" {disabled} onclick={() => edit("qr")}>
        QR-Code-Einstellungen
      </button>
    </div>
  {/if}
  {#if draft.recurringName && draft.status === "draft"}<p class="recurring-draft-note no-print">
      Entwurf aus der <Term id="dauerrechnung">Dauerrechnung</Term> „{draft.recurringName}“. Prüfe
      Positionen, Zeitraum und Datum, bevor du ihn ausstellst.
    </p>{/if}
  {#if draft.links?.length}<p class="document-links no-print">
      Verknüpft (nur intern, nicht auf {kind === "quote" ? "dem Angebot" : "der Rechnung"}): {draft.links
        .map(linkText)
        .join(", ")}
    </p>{/if}
  {#snippet html()}
    <InvoiceHTML
      draft={canEdit === (draft.status === "draft")
        ? draft
        : { ...draft, status: canEdit ? "draft" : "issued" }}
      {company}
      {disabled}
      pending={previewPending}
      onedit={edit}
      {load}
      {renderKey}
      numberEditable={kind === "invoice"}
    />
  {/snippet}
  {#if kind === "invoice" && draft.id && !canEdit && draft.status !== "draft"}
    <IssuedInvoicePDF id={draft.id} fallback={html} />
  {:else}
    {@render html()}
  {/if}
</div>
{#if editing === "number"}<InvoiceNumberDialog
    {draft}
    onsave={(value) => {
      applyNumberChoice(draft, value);
      editing = "";
      onchange();
    }}
    ondirtychange={oneditorstatechange}
    oncancel={() => (editing = "")}
  />{:else if editing === "kind"}<InvoiceKindDialog
    {draft}
    {company}
    {invoices}
    {focusField}
    oncorrect={oncorrect
      ? (id) => {
          editing = "";
          oncorrect(id);
        }
      : undefined}
    onsave={(value) => {
      draft.kind = value.kind;
      draft.advancePayment = value.advancePayment;
      draft.precedingInvoiceNumber = value.precedingInvoiceNumber;
      draft.precedingInvoiceDate = value.precedingInvoiceDate;
      draft.correctionPurpose = value.correctionPurpose;
      draft.setOffPreceding = value.setOffPreceding;
      draft.paymentTerms = value.paymentTerms;
      editing = "";
      onchange();
    }}
    ondirtychange={oneditorstatechange}
    oncancel={() => (editing = "")}
  />{:else if editing}<InvoiceFieldsDialog
    {draft}
    {company}
    {kind}
    {validUntil}
    part={editing}
    {focusField}
    onsave={save}
    ondirtychange={oneditorstatechange}
    oncancel={() => (editing = "")}
    onchoose={() => {
      editing = "";
      onchangecustomer();
    }}
  />{/if}

<style>
  .document-links {
    max-width: 210mm;
    margin: 0 auto 12px;
    font-size: 12px;
    color: var(--theme-muted);
    overflow-wrap: anywhere;
  }
  /* Kind and tax case on the left, the document actions on the right; they
     wrap onto two lines in a narrow window instead of squeezing. */
  .document-edit-help {
    flex-wrap: wrap;
    gap: 8px 20px;
  }
  .document-facts {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 20px;
    min-width: 0;
    color: var(--theme-muted);
    font-size: 13px;
  }
  .document-fact {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .document-fact > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .document-fact > button {
    flex: none;
  }
  .document-edit-actions {
    display: inline-flex;
    flex: none;
    flex-wrap: wrap;
    gap: 16px;
    margin-left: auto;
  }
  /* "Ändern" stays at the end of the first line when a long tax label wraps. */
  .document-stage > .tax-line {
    flex-wrap: nowrap;
    align-items: baseline;
  }
  /* The kind and the tax treatment read as one block above the sheet. */
  .document-stage > .kind-line {
    padding-bottom: 0;
  }
  .tax-line > span {
    min-width: 0;
  }
  .tax-line > button {
    flex: none;
  }
  .qr-settings-action {
    max-width: 210mm;
    margin: 0 auto 12px;
    text-align: right;
  }
</style>
