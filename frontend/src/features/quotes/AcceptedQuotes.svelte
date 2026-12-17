<script lang="ts">
  import { onMount } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    InvoiceView,
    QuoteSummary,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import Icon from "../../components/Icon.svelte";
  import ListHeader from "../../components/ListHeader.svelte";
  import { cached, remember } from "../../lib/cache";
  import { amountLabel, dateLabel } from "../../lib/format";
  import { quoteBillingLine, quotesToBill, quotesToBillLabel } from "../../lib/quotes";
  import { supplyDateOptional } from "../../lib/tax";
  import QuoteAdvanceDialog from "./QuoteAdvanceDialog.svelte";
  import QuoteRemainderDialog from "./QuoteRemainderDialog.svelte";

  let {
    busy,
    run,
    notify,
    onopeninvoice,
    onopenquote,
  }: {
    busy: boolean;
    run: <T>(op: () => Promise<T>) => Promise<T | undefined>;
    notify: (message: string) => void;
    /** A draft was created from a quote: the caller opens it in the editor. */
    onopeninvoice: (id: string) => Promise<void> | void;
    onopenquote: (id: string) => void;
  } = $props();

  // Shares the quote list's cache, so the rows are there when the tab opens.
  let quotes = $state<QuoteSummary[]>(cached<QuoteSummary[]>("quotes:list") ?? []);
  const open = $derived(quotesToBill(quotes));
  let billing = $state<{ quote: QuoteSummary; kind: "advance" | "remainder" } | null>(null);

  onMount(async () => {
    try {
      quotes = remember("quotes:list", (await API.ListQuotes()) ?? []);
    } catch {
      // Without the list the invoices still show; the quotes tab reports the failure.
    }
  });

  async function created(view: InvoiceView, text: string) {
    billing = null;
    notify(text);
    await onopeninvoice(view.draft.id);
  }
  async function writeInvoice(quote: QuoteSummary) {
    const view = await run(() => API.ConvertQuoteToInvoice(quote.id));
    if (!view) return;
    await created(
      view,
      `Rechnungsentwurf erstellt. Prüfe noch ${supplyDateOptional(view.draft) ? "das" : "Leistungsdatum und"} Zahlungsziel.`,
    );
  }
</script>

{#if open.length}
  <ListHeader count={quotesToBillLabel(open.length)} />
  <div class="invoice-rows quotes-to-bill">
    {#each open as quote (quote.id)}
      {@const partial = quote.status === "partial"}
      <div class="invoice-entry quote-to-bill">
        <button
          class="quote-to-bill-open invoice-entry-title"
          disabled={busy}
          title="Angebot öffnen"
          onclick={() => onopenquote(quote.id)}
        >
          <strong>{quote.number}</strong>
          <small>
            <span class="entry-customer" title={quote.customerName || undefined}>
              {quote.customerName || "Ohne Kunde"}
            </span>{#if partial}{" · "}{quoteBillingLine(quote)}{/if}
          </small>
        </button>
        <span class="invoice-entry-date">{dateLabel(quote.issueDate)}</span>
        <strong class="invoice-entry-amount">{amountLabel(quote.gross)}</strong>
        <span class="quote-to-bill-actions">
          <button
            class="text"
            disabled={busy}
            onclick={() => (billing = { quote, kind: "advance" })}
          >
            {partial ? "Weitere Anzahlung" : "Anzahlung anfordern"}
          </button>
          <button
            class="text"
            disabled={busy || (quote.advances ?? []).some((a) => a.status === "draft")}
            title={(quote.advances ?? []).some((a) => a.status === "draft")
              ? "Stell die Anzahlungsrechnung zuerst aus."
              : undefined}
            onclick={() =>
              partial ? (billing = { quote, kind: "remainder" }) : void writeInvoice(quote)}
          >
            {partial ? "Restrechnung schreiben" : "Rechnung schreiben"}
          </button>
        </span>
        <button
          class="quote-to-bill-next"
          disabled={busy}
          aria-label={`Angebot ${quote.number} öffnen`}
          title="Angebot öffnen"
          onclick={() => onopenquote(quote.id)}
        >
          <Icon name="next" size={16} />
        </button>
      </div>
    {/each}
  </div>
{/if}

{#if billing?.kind === "advance"}<QuoteAdvanceDialog
    quote={billing.quote}
    onclose={() => (billing = null)}
    oncreated={(view) =>
      created(
        view,
        view.draft.deliveryDate
          ? "Anzahlungsrechnung angelegt. Prüfe sie und stell sie aus."
          : "Anzahlungsrechnung angelegt. Trag noch den voraussichtlichen Tag der Leistung ein.",
      )}
  />{:else if billing?.kind === "remainder"}<QuoteRemainderDialog
    quote={billing.quote}
    onclose={() => (billing = null)}
    oncreated={(view) =>
      created(view, "Restrechnung angelegt. Prüfe noch Leistungsdatum und Zahlungsziel.")}
  />{/if}

<style>
  /* The rows of the invoice list, with the two ways to bill the quote before the
     chevron. The number and the chevron open the quote. */
  .quotes-to-bill {
    margin-bottom: 24px;
  }
  .quotes-to-bill .quote-to-bill {
    grid-template-columns: minmax(120px, 2fr) 90px 100px minmax(0, auto) 16px;
  }
  .quote-to-bill:hover {
    background: var(--theme-surface);
  }
  .quote-to-bill-open {
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .quote-to-bill-open:hover strong {
    text-decoration: underline;
  }
  .entry-customer {
    display: inline-block;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    vertical-align: bottom;
  }
  .quote-to-bill-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 4px 16px;
    min-width: 0;
  }
  .quote-to-bill-actions button {
    padding: 4px 0;
    white-space: nowrap;
  }
  .quote-to-bill-next {
    display: grid;
    place-items: center;
    width: 16px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--theme-muted);
    cursor: pointer;
  }
  @media screen and (max-width: 1050px) {
    .quotes-to-bill .quote-to-bill {
      grid-template-columns: minmax(0, 1.5fr) 84px 90px minmax(0, auto) 16px;
    }
    .quote-to-bill-actions {
      flex-direction: column;
      align-items: flex-end;
    }
  }
</style>
