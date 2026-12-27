<script lang="ts">
  import Term from "../../components/Term.svelte";
  import DateField from "../../components/DateField.svelte";
  import { onDestroy, tick, untrack } from "svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import PaymentQRControls from "./PaymentQRControls.svelte";
  import { clone, dueAfter, paymentDaysBetween } from "../../lib/invoiceDraft";
  import { supplyDateOptional } from "../../lib/tax";
  import type { Company, InvoiceDraft } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    draft,
    company,
    part,
    kind = "invoice",
    validUntil = "",
    focusField = "",
    onsave,
    ondirtychange,
    oncancel,
    onchoose,
  }: {
    draft: InvoiceDraft;
    company: Company;
    part: string;
    /** Quotes share these dialogs; they name their dates differently and have no due date. */
    kind?: "invoice" | "quote";
    validUntil?: string;
    focusField?: string;
    onsave: (draft: InvoiceDraft, quote: { validUntil: string }) => void;
    ondirtychange: (dirty: boolean) => void;
    oncancel: () => void;
    onchoose: () => void;
  } = $props();
  let working: InvoiceDraft = $state(untrack(() => clone(draft)));
  let workingValidUntil = $state(untrack(() => validUntil));
  const initial = untrack(() => JSON.stringify([draft, validUntil]));
  const title = $derived(
    part === "customer"
      ? "Empfänger"
      : part === "dates"
        ? kind === "quote"
          ? "Angebotsdaten"
          : "Rechnungsdaten"
        : part === "qr"
          ? "QR-Code-Einstellungen"
          : "Zahlung und Hinweise",
  );
  function updateDue() {
    working.dueDate = dueAfter(working.issueDate, working.customer.paymentTermDays ?? undefined);
  }
  function updateTerm() {
    const days = paymentDaysBetween(working.issueDate, working.dueDate);
    if (days !== undefined) working.customer.paymentTermDays = days;
  }
  // The sheet names the planned day on every advance invoice, so the field does too.
  const advance = $derived(
    kind === "invoice" && working.kind !== "credit-note" && !!working.advancePayment,
  );
  // § 19 invoices need no date of supply; what is there already stays visible.
  let supplyDates = $state(
    untrack(
      () =>
        kind === "quote" ||
        focusField === "deliveryDate" ||
        !supplyDateOptional(draft) ||
        !!(draft.deliveryDate || draft.periodStart || draft.periodEnd),
    ),
  );
  let dates: HTMLElement | undefined = $state();
  // Shows what a due date reads like on the sheet instead of a fixed term that
  // may contradict it.
  const termsExample = $derived.by(() => {
    const [y, m, d] = (working.dueDate || "").split("-");
    return y && m && d
      ? `Zum Beispiel: Zahlbar ohne Abzug bis ${d}.${m}.${y}.`
      : "Zum Beispiel: Zahlbar ohne Abzug innerhalb von 14 Tagen.";
  });
  // A period is rare: it shows when set, asked for or chosen with "+ Zeitraum angeben".
  let period = $state(
    untrack(
      () =>
        !!(draft.periodStart || draft.periodEnd) ||
        focusField === "periodStart" ||
        focusField === "periodEnd",
    ),
  );
  let periodStart: HTMLElement | undefined = $state();
  async function addPeriod() {
    period = true;
    await tick();
    periodStart?.querySelector<HTMLElement>("input, button")?.focus();
  }
  // The country of delivery only matters for customers abroad; a stored value stays visible.
  const home = untrack(() => company.address?.country || "DE");
  const deliveryCountry = $derived(
    !!working.deliveryCountry ||
      focusField === "deliveryCountry" ||
      (working.customer.address.country || home) !== home,
  );
  async function addSupplyDates() {
    supplyDates = true;
    await tick();
    dates?.querySelector<HTMLElement>("input, button")?.focus();
  }
  $effect(() => ondirtychange(JSON.stringify([working, workingValidUntil]) !== initial));
  onDestroy(() => ondirtychange(false));
</script>

<FormDialog
  {title}
  {focusField}
  onclose={oncancel}
  onsubmit={() => onsave(working, { validUntil: workingValidUntil })}
>
  <div class="form-grid cols-2">
    {#if part === "customer"}
      <label class="full-width">
        Name<input data-field="customer.name" bind:value={working.customer.name} />
      </label>
      <label>
        Ansprechpartner<input
          data-field="customer.contactName"
          bind:value={working.customer.contactName}
        />
      </label><label>
        E-Mail<input type="email" data-field="customer.email" bind:value={working.customer.email} />
      </label>
      <label class="full-width">
        Straße und Hausnummer<input
          data-field="customer.address.street"
          bind:value={working.customer.address.street}
        />
      </label>
      <label class="full-width">
        Adresszusatz<input
          data-field="customer.address.additional"
          bind:value={working.customer.address.additional}
        />
      </label>
      <label>
        Postleitzahl<input
          data-field="customer.address.postcode"
          bind:value={working.customer.address.postcode}
        />
      </label><label>
        Ort<input data-field="customer.address.city" bind:value={working.customer.address.city} />
      </label>
      <label>
        Land<input
          data-field="customer.address.country"
          maxlength="2"
          bind:value={working.customer.address.country}
        />
      </label><label>
        <Term id="ust-idnr">USt-IdNr.</Term><input
          data-field="customer.vatId"
          bind:value={working.customer.vatId}
        />
      </label>
      <button type="button" class="text choose-customer" onclick={onchoose}>
        Anderen Kunden auswählen
      </button>
    {:else if part === "dates"}
      <label>
        {kind === "quote" ? "Angebotsdatum" : "Rechnungsdatum"}<DateField
          data-field="issueDate"
          bind:value={working.issueDate}
          onchange={() => kind === "invoice" && updateDue()}
        />
      </label>
      {#if kind === "quote"}<label>
          Gültig bis<DateField data-field="validUntil" required bind:value={workingValidUntil} />
        </label>{/if}
      {#if supplyDates}
        <label bind:this={dates}>
          {#if advance}Voraussichtliches <Term id="leistungsdatum">Leistungsdatum</Term>{:else}<Term
              id="leistungsdatum"
            >
              Leistungsdatum
            </Term>{/if}<DateField
            data-field="deliveryDate"
            bind:value={working.deliveryDate}
            shortcuts={[{ label: "wie Rechnungsdatum", value: working.issueDate }]}
          />
        </label>
        {#if period}<label bind:this={periodStart}>
            Leistung von<DateField data-field="periodStart" bind:value={working.periodStart} />
          </label><label>
            Leistung bis<DateField data-field="periodEnd" bind:value={working.periodEnd} />
          </label>{:else}<button
            type="button"
            class="text add-period full-width"
            onclick={addPeriod}
          >
            + Zeitraum angeben
          </button>{/if}
      {/if}
      {#if kind === "invoice"}{#if supplyDateOptional(working)}<p class="form-help full-width">
            {#if supplyDates}
              Als <Term id="kleinunternehmer">Kleinunternehmer</Term> kannst du das Leistungsdatum weglassen.
              Was du einträgst, steht auf der Rechnung.
            {:else}
              Ein Leistungsdatum brauchst du als Kleinunternehmer nicht.
              <button type="button" class="text" onclick={addSupplyDates}>
                Leistungsdatum angeben
              </button>
            {/if}
          </p>{/if}
        <label>
          Fällig am<DateField
            data-field="dueDate"
            bind:value={working.dueDate}
            onchange={updateTerm}
          />
        </label>
        {#if deliveryCountry}<label>
            Lieferland<input
              maxlength="2"
              data-field="deliveryCountry"
              bind:value={working.deliveryCountry}
              placeholder={working.customer.address.country}
            />
          </label>{/if}{/if}
      <label class="full-width">
        Kundenreferenz<input data-field="buyerReference" bind:value={working.buyerReference} />
      </label>
    {:else if part === "qr"}
      <div class="full-width"><PaymentQRControls bind:draft={working} {company} /></div>
    {:else}
      <label class="full-width">
        Zahlungsbedingungen<textarea
          data-field="paymentTerms"
          bind:value={working.paymentTerms}
          placeholder={termsExample}></textarea>
      </label>
      {#if kind === "invoice"}<p class="form-help full-width">
          Skonto oder Rabatt vereinbart? Hier nennen, z. B. „2 % Skonto bei Zahlung innerhalb von 10
          Tagen“.
        </p>{/if}
      {#if kind === "invoice"}<label class="full-width">
          Zahlungsreferenz/Verwendungszweck<input
            data-field="paymentReference"
            bind:value={working.paymentReference}
          />
        </label>{/if}
      <label class="full-width">
        Hinweis<textarea data-field="notes" bind:value={working.notes}></textarea>
      </label>
      {#if !["standard", "zero-rated", "mixed"].includes(working.taxTreatment)}<label
          class="full-width"
        >
          Steuerlicher Befreiungshinweis<textarea
            data-field="taxExemptionReason"
            bind:value={working.taxExemptionReason}></textarea>
        </label>{/if}
    {/if}
  </div>
  {#snippet footer()}
    <button type="button" class="secondary" onclick={oncancel}>Abbrechen</button><button
      class="primary"
    >
      Übernehmen
    </button>
  {/snippet}
</FormDialog>

<style>
  .choose-customer,
  .add-period {
    justify-self: start;
    padding: 0;
  }
  .form-help button.text {
    padding: 0;
    font-size: inherit;
  }
</style>
