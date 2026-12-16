<script lang="ts">
  import Term from "../../components/Term.svelte";
  import type {
    InvoiceDraft,
    Link,
    PurchaseAssignment,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import { linkKey } from "../../lib/links";
  import { roundPrice, typedPrice } from "../../lib/priceInput";
  import { amountLabel } from "../../lib/format";
  import { marginLines } from "../../lib/marginScheme";
  import PurchaseSourceField from "./PurchaseSourceField.svelte";

  let {
    draft,
    busy,
    onsave,
  }: {
    draft: InvoiceDraft;
    busy: boolean;
    /** Saves price and document per line ID; empty values remove them. */
    onsave: (prices: Record<string, PurchaseAssignment>) => Promise<void> | void;
  } = $props();
  const lines = $derived(marginLines(draft));
  type Entry = { price: string; source: Link | null };
  let typed: Record<string, Entry> = $state({});
  const stored = (line: (typeof lines)[number]): Entry => ({
    price: roundPrice(line.purchasePrice ?? ""),
    source: line.purchaseLink ?? null,
  });
  // The stored values fill the fields again whenever the invoice reloads.
  $effect(() => {
    typed = Object.fromEntries(lines.map((line) => [line.id, stored(line)]));
  });
  const missing = $derived(lines.filter((line) => !line.purchasePrice).length);
  const changed = $derived(
    lines.some((line) => {
      const now = typed[line.id],
        was = stored(line);
      return (
        !!now && (now.price.trim() !== was.price || linkKey(now.source) !== linkKey(was.source))
      );
    }),
  );
</script>

{#if lines.length}
  <section class="sheet-card purchase-prices" aria-labelledby="purchase-prices-title">
    <div class="purchase-head">
      <h3 id="purchase-prices-title">
        Einkaufspreise für die <Term id="differenzbesteuerung">Differenzbesteuerung</Term>
      </h3>
      <p>
        {missing
          ? "Ohne Einkaufspreis fehlt die Umsatzsteuer auf deine Marge in Finanzen, Voranmeldung und EÜR."
          : "Die App rechnet die Umsatzsteuer auf deine Marge mit diesen Preisen aus."}
        Trage den Preis ein oder übernimm ihn aus dem Ankaufbeleg. Er erscheint nicht auf der Rechnung,
        Änderungen stehen im Änderungsprotokoll.
      </p>
    </div>
    <form
      onsubmit={(event) => {
        event.preventDefault();
        void onsave(
          Object.fromEntries(
            lines.map((line) => {
              const e = typed[line.id] ?? stored(line);
              return [line.id, { price: typedPrice(e.price), source: e.source }];
            }),
          ),
        );
      }}
    >
      <ul>
        {#each lines as line (line.id)}
          {#if typed[line.id]}
            <li>
              <span class="purchase-line">
                {line.name}<small>{line.quantity} × {amountLabel(line.unitPrice)}</small>
                <PurchaseSourceField
                  source={typed[line.id].source}
                  quantity={line.quantity}
                  invoiceNumber={draft.number}
                  disabled={busy}
                  onchange={(choice) => {
                    typed[line.id].source = choice?.link ?? null;
                    if (choice?.price) typed[line.id].price = choice.price;
                  }}
                />
              </span>
              <span class="input-suffix">
                <input
                  aria-label={`Einkaufspreis je Einheit für ${line.name}`}
                  inputmode="decimal"
                  bind:value={typed[line.id].price}
                  placeholder="Einkaufspreis"
                  disabled={busy}
                  onblur={() => {
                    const rounded = roundPrice(typedPrice(typed[line.id].price));
                    if (rounded) typed[line.id].price = rounded;
                  }}
                /><span>€</span>
              </span>
            </li>
          {/if}
        {/each}
      </ul>
      <button class="secondary" disabled={busy || !changed}>Einkaufspreise speichern</button>
    </form>
  </section>
{/if}

<style>
  .purchase-prices {
    display: grid;
    gap: 16px;
    font-size: 13px;
    line-height: 1.5;
  }
  .purchase-prices h3,
  .purchase-prices p {
    margin: 0;
  }
  .purchase-prices h3 {
    font-size: var(--ui-subsection-title-size);
    font-weight: 600;
  }
  .purchase-head {
    display: grid;
    gap: 4px;
  }
  .purchase-head p {
    color: var(--theme-muted);
  }
  .purchase-prices form {
    display: grid;
    gap: 16px;
    justify-items: start;
  }
  .purchase-prices ul {
    display: grid;
    gap: 12px;
    width: 100%;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .purchase-prices li {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 16px;
    align-items: center;
    justify-content: space-between;
  }
  .purchase-line {
    display: grid;
    flex: 1 1 220px;
    gap: 4px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .purchase-line small {
    color: var(--theme-muted);
  }
  .purchase-prices input {
    width: 9em;
  }
</style>
