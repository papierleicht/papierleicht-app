<script lang="ts">
  import { untrack } from "svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import Icon from "../../components/Icon.svelte";
  import { amountLabel, dateLabel } from "../../lib/format";
  import {
    correctionGrounds,
    correctionPurposes,
    type CorrectionPurpose,
  } from "../../lib/correction";
  import type { InvoiceDraft } from "../../../bindings/papierleicht.de/core/model/models";
  import type { PaymentBalance } from "../../../bindings/papierleicht.de/core/store/models";
  let {
    invoice,
    balance,
    current = "",
    currentGround = "",
    busy = false,
    error = "",
    onchoose,
    onclose,
  }: {
    /** The issued invoice to correct. */
    invoice: Pick<InvoiceDraft, "number" | "issueDate" | "customer" | "currency">;
    /** Its payments; without them the rows speak of an open invoice. */
    balance?: PaymentBalance;
    /** The purpose of the draft this window changes; empty when starting one. */
    current?: CorrectionPurpose | "";
    currentGround?: string;
    busy?: boolean;
    error?: string;
    onchoose: (purpose: CorrectionPurpose, ground: string) => void;
    onclose: () => void;
  } = $props();

  const customer = $derived(invoice.customer?.name || "Dein Kunde");
  const paid = $derived(Number(balance?.paid ?? 0));
  const open = $derived(Number(balance?.remaining ?? balance?.gross ?? 0));
  const payState = $derived(
    paid > 0 && open > 0
      ? "teilweise bezahlt"
      : paid > 0
        ? "bezahlt"
        : balance?.state === "überfällig"
          ? "überfällig"
          : "offen",
  );
  // What happens with the money, said before the choice.
  function money(purpose: CorrectionPurpose): string {
    if (purpose === "cancel") {
      if (paid > 0 && open > 0)
        return `Die Rechnung gilt nicht mehr. Was ${customer} bezahlt hat, ${amountLabel(paid)}, erstattest du.`;
      if (paid > 0)
        return `Die Rechnung gilt nicht mehr. ${customer} hat bezahlt: Du erstattest ${amountLabel(paid)}.`;
      return `Die Rechnung gilt nicht mehr. ${customer} zahlt nichts, es fließt kein Geld.`;
    }
    if (purpose === "reduce")
      return paid > 0 && open <= 0
        ? "Nachlass, Rückgabe oder entfallene Leistung. Du erstattest den Unterschied."
        : "Nachlass, Rückgabe oder entfallene Leistung. Der offene Betrag sinkt.";
    if (purpose === "charge")
      return "Neue Rechnung mit Bezug auf diese, für Vergessenes oder Mehraufwand.";
    return paid > 0
      ? "Stornieren und gleich richtig neu schreiben. Die Zahlung geht auf die neue Rechnung über, es fließt kein Geld."
      : `Stornieren und gleich richtig neu schreiben. ${customer} zahlt nur die neue Rechnung.`;
  }
  // Changing the purpose of a draft: the window marks it and asks for the ground.
  // The window opens anew for each draft, so its first ground is enough.
  let ground = $state(untrack(() => currentGround) || "discount");
  const changing = $derived(current !== "");
</script>

<FormDialog
  title={`${invoice.number} stornieren oder korrigieren`}
  description={`${customer} · ${dateLabel(invoice.issueDate)} · ${amountLabel(balance?.gross ?? "0")} · ${payState}`}
  size="wide"
  {busy}
  {error}
  {onclose}
  onsubmit={changing ? () => onchoose(current as CorrectionPurpose, ground) : undefined}
>
  <div class="purposes">
    {#each correctionPurposes as purpose (purpose.id)}
      {@const chosen = purpose.id === current}
      <button
        type="button"
        class="purpose"
        class:chosen
        aria-pressed={chosen}
        disabled={busy}
        onclick={() => onchoose(purpose.id, purpose.id === "reduce" ? ground : "")}
      >
        <span class="purpose-text">
          <strong>{purpose.label}</strong>
          <small>{money(purpose.id)}</small>
        </span>
        {#if chosen}<span class="chosen-mark" title="Gewählt">
            <Icon name="check" size={14} />
          </span>{:else}<Icon name="next" size={16} />{/if}
      </button>
      {#if chosen && purpose.id === "reduce"}
        <label class="ground">
          Grund
          <select bind:value={ground}>
            {#each correctionGrounds as item (item.id)}<option value={item.id}>
                {item.label}
              </option>{/each}
          </select>
        </label>
      {/if}
    {/each}
  </div>
  <p class="hint">
    Zahlt dein Kunde nicht? Dann nicht stornieren, sondern unter „Zahlungseingang“ als
    uneinbringlich ausbuchen.
  </p>
  {#if changing}<p class="hint">
      Einen anderen Zweck wählst du mit einem Klick. Die Positionen setzt die App dann neu.
    </p>{/if}
  {#snippet footer()}
    <button type="button" class="secondary" disabled={busy} onclick={onclose}>Abbrechen</button>
    {#if changing}<button type="submit" class="primary" disabled={busy}>Übernehmen</button>{/if}
  {/snippet}
</FormDialog>

<style>
  .purposes {
    display: grid;
    gap: 0;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    overflow: hidden;
  }
  .purpose {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-width: 0;
    padding: 12px 14px;
    border: 0;
    border-top: 1px solid var(--theme-border);
    border-radius: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .purpose:first-child {
    border-top: 0;
  }
  .purpose:hover:not(:disabled) {
    background: var(--theme-hover);
  }
  .purpose.chosen,
  .ground {
    background: var(--theme-surface-muted);
  }
  .purpose-text {
    display: grid;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }
  .purpose-text small {
    color: var(--theme-muted);
    overflow-wrap: anywhere;
  }
  .ground {
    display: grid;
    gap: 4px;
    padding: 0 14px 12px;
  }
  .ground select {
    max-width: 280px;
  }
  .hint {
    margin: 12px 0 0;
    color: var(--theme-muted);
  }
</style>
