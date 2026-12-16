<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    InvoiceSummary,
    RecurringInvoice,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import Icon from "../../components/Icon.svelte";
  import ListHeader from "../../components/ListHeader.svelte";
  import InvoiceList from "../invoices/InvoiceList.svelte";
  import { amountLabel, dateLabel } from "../../lib/format";
  import { clone } from "../../lib/invoiceDraft";
  import {
    recurringBadgeClass,
    recurringDraftsLabel,
    recurringIntervalLabel,
    recurringPlansLabel,
    recurringStatusLabel,
    repeatableInvoices,
  } from "../../lib/recurring";
  import RecurringDialog from "./RecurringDialog.svelte";
  let {
    busy,
    error,
    run,
    confirm,
    notify,
    onchanged,
    invoices = [],
    revision = 0,
    onrepeat,
  }: {
    busy: boolean;
    error: string;
    run: <T>(op: () => Promise<T>) => Promise<T | undefined>;
    confirm: (title: string, message: string, action: string) => Promise<boolean>;
    notify: (message: string) => void;
    /** Saved dates can be due at once, so the run follows every change. */
    onchanged: () => Promise<void>;
    /** All invoices; the issued ones can become the template of a plan. */
    invoices?: InvoiceSummary[];
    /** Changes when a plan was saved outside this list. */
    revision?: number;
    /** Opens the plan that repeats an issued invoice. True once it is open. */
    onrepeat?: (invoiceId: string) => Promise<boolean>;
  } = $props();
  let plans = $state<RecurringInvoice[]>([]);
  let loaded = $state(false);
  let editing = $state<RecurringInvoice | null>(null);
  async function load() {
    plans = (await run(() => API.ListRecurringInvoices())) ?? [];
    loaded = true;
  }
  $effect(() => {
    void revision;
    untrack(() => void load());
  });
  // A new plan starts from an issued invoice, chosen here.
  let choosing = $state(false);
  let query = $state("");
  const templates = $derived(repeatableInvoices(invoices, query));
  async function choose(invoice: InvoiceSummary) {
    if (await onrepeat?.(invoice.id)) choosing = false;
  }
  async function save() {
    if (!editing) return;
    const input = editing;
    if (!(await run(() => API.SaveRecurringInvoice(input)))) return;
    editing = null;
    notify("Dauerrechnung gespeichert");
    await onchanged();
    await load();
  }
  async function togglePause() {
    if (!editing) return;
    const { id, paused } = editing;
    if (!(await run(() => API.SetRecurringPaused(id, !paused)))) return;
    editing = null;
    notify(paused ? "Dauerrechnung fortgesetzt" : "Dauerrechnung pausiert");
    await load();
  }
  async function remove() {
    if (!editing) return;
    const { id, name } = editing;
    if (
      !(await confirm(
        "Dauerrechnung löschen?",
        `„${name}“ legt danach keine Entwürfe mehr an. Vorhandene Entwürfe und Rechnungen bleiben.`,
        "Löschen",
      ))
    )
      return;
    const removed = await run(async () => {
      await API.DeleteRecurringInvoice(id);
      return true;
    });
    if (!removed) return;
    editing = null;
    notify("Dauerrechnung gelöscht");
    await load();
  }
</script>

{#if loaded && onrepeat}<ListHeader count={recurringPlansLabel(plans.length)}>
    {#snippet aside()}
      <button
        class="secondary"
        disabled={busy}
        onclick={() => {
          query = "";
          choosing = true;
        }}
      >
        <Icon name="plus" size={16} /> Dauerrechnung anlegen
      </button>
    {/snippet}
  </ListHeader>{/if}
{#if plans.length}<div class="invoice-rows">
    {#each plans as plan (plan.id)}
      {@const details = [
        recurringIntervalLabel(plan.interval),
        recurringDraftsLabel(plan.openDrafts),
      ]
        .filter(Boolean)
        .join(" · ")}
      <button
        class="invoice-entry"
        disabled={busy}
        title="Dauerrechnung bearbeiten"
        onclick={() => (editing = clone(plan))}
      >
        <span class="invoice-entry-title">
          <strong class="plan-name" title={plan.name}>{plan.name}</strong>
          <small>
            {#if plan.template.customer.name}<span
                class="entry-customer"
                title={plan.template.customer.name}
              >
                {plan.template.customer.name}
              </span>{#if details}{" · "}{/if}{/if}{details}
          </small>
        </span>
        <span class="invoice-entry-date" title="Nächste Rechnung">
          {plan.status === "ended" ? "" : dateLabel(plan.nextDate)}
        </span>
        <strong class="invoice-entry-amount">{amountLabel(plan.gross)}</strong>
        <span class="badge {recurringBadgeClass(plan.status)}">
          {recurringStatusLabel(plan.status)}
        </span>
        <Icon name="next" size={16} />
      </button>
    {/each}
  </div>{:else if loaded}<div class="empty-state">
    <h2>Noch keine <Term id="dauerrechnung">Dauerrechnung</Term></h2>
    <p>
      Wähle eine ausgestellte Rechnung als Vorlage, etwa für Miete, Wartung oder Hosting. Die App
      legt dann zu jedem Termin einen Entwurf an, den du prüfst und ausstellst.
    </p>
  </div>{/if}
{#if choosing}<FormDialog
    title="Welche Rechnung soll sich wiederholen?"
    description="Kunde, Positionen und Preise der Rechnung werden die Vorlage. Den Rhythmus legst du im nächsten Schritt fest."
    size="wide"
    {busy}
    {error}
    onclose={() => (choosing = false)}
  >
    {#if repeatableInvoices(invoices, "").length}
      <ListHeader
        count="{templates.length} {templates.length === 1 ? 'Rechnung' : 'Rechnungen'}"
        placeholder="Rechnungen suchen"
        bind:query
      />
      {#if templates.length}<InvoiceList
          invoices={templates}
          onopen={choose}
          {busy}
          actionLabel="Als Vorlage der Dauerrechnung nehmen"
        />{:else}<p class="form-help">Keine Rechnung passt zu deiner Suche.</p>{/if}
    {:else}
      <p>
        Du hast noch keine Rechnung ausgestellt. Stelle zuerst die Rechnung aus, die sich
        wiederholen soll, und komm dann hierher zurück.
      </p>
    {/if}
    {#snippet footer()}
      <button type="button" class="secondary" onclick={() => (choosing = false)}>Abbrechen</button>
    {/snippet}
  </FormDialog>{/if}
{#if editing}<RecurringDialog
    bind:plan={editing}
    {busy}
    {error}
    onsave={save}
    onpause={togglePause}
    ondelete={remove}
    onclose={() => (editing = null)}
  />{/if}

<style>
  /* Long plan names stop after two lines and long customer names after one,
     with the full text on hover, so the interval stays visible. */
  .plan-name {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }
  .entry-customer {
    display: inline-block;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    vertical-align: bottom;
  }
</style>
