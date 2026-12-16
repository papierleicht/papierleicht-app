<script lang="ts">
  import Term from "../../components/Term.svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    RemainderAdvance,
    RemainderTotal,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import type { InvoiceDraft } from "../../../bindings/papierleicht.de/core/model/models";
  import { amountLabel, dateLabel } from "../../lib/format";
  import AdvanceSupply from "./AdvanceSupply.svelte";
  import {
    netAmount,
    remainderGroups,
    remainderOpenNotice,
    remainderOf,
    restLine,
    totalHint,
    totalLabel,
    type RemainderGroup,
  } from "../../lib/remainder";

  let {
    draft,
    busy,
    oncreate,
    onrevoked = async () => {},
    onsavesupply,
  }: {
    draft: InvoiceDraft;
    busy: boolean;
    /** Creates the draft of the remainder invoice. True once it exists. */
    oncreate: (ids: string[], totals: RemainderTotal[]) => Promise<boolean>;
    /** A write-off was revoked here, so the payments of the invoices changed. */
    onrevoked?: () => Promise<void>;
    /** Records the day of the supply, the last line of the card. */
    onsavesupply: (on: string) => Promise<boolean>;
  } = $props();

  let advances = $state<RemainderAdvance[]>([]);
  let loaded = $state(false);
  let open = $state(false);
  let chosen = $state<string[]>([]);
  let totals = $state<Record<string, string>>({});
  let problem = $state("");
  let confirming = $state("");
  let revoking = $state(false);
  let reload = $state(0);

  const applies = $derived(
    draft.kind === "invoice" && draft.advancePayment === true && draft.status !== "draft",
  );
  // The advance is offered as long as no invoice has taken it over.
  const available = $derived(loaded && advances.some((a) => a.id === draft.id));
  const groups = $derived(remainderGroups(advances, new Set(chosen)));
  const openNotice = $derived(remainderOpenNotice(advances, new Set(chosen)));

  $effect(() => {
    const id = draft.id;
    void reload;
    loaded = false;
    if (reload === 0) {
      open = false;
      advances = [];
    }
    if (!applies || !id) return;
    let current = true;
    API.RemainderAdvances(id).then(
      (list) => {
        if (!current) return;
        advances = list ?? [];
        loaded = true;
      },
      () => {
        // Without the list there is no remainder to bill; the day of the supply stays.
        if (current) loaded = true;
      },
    );
    return () => (current = false);
  });

  const writtenOff = (a: RemainderAdvance) => Number(a.writtenOff ?? 0) > 0;

  function start() {
    chosen = advances.some((a) => a.id === draft.id && !writtenOff(a)) ? [draft.id] : [];
    confirming = "";
    totals = {};
    problem = "";
    open = true;
  }
  function toggle(id: string) {
    chosen = chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id];
  }
  function restOf(group: RemainderGroup): number | null {
    const total = netAmount(totals[group.key] ?? "");
    return total === null ? null : remainderOf(total, group.received + group.skonto);
  }
  const ready = $derived(
    chosen.length > 0 &&
      groups.length > 0 &&
      groups.every((g) => {
        const rest = restOf(g);
        return rest !== null && rest >= 0;
      }) &&
      groups.some((g) => (restOf(g) ?? 0) > 0),
  );

  // The write-off stays in the log; afterwards the advance can be chosen.
  async function revoke(advance: RemainderAdvance) {
    problem = "";
    revoking = true;
    try {
      for (const id of advance.writeOffIds ?? []) {
        await API.RevokePayment(
          id,
          "Aufgehoben, um die Anzahlung mit der Restrechnung abzurechnen",
        );
      }
      confirming = "";
      if (!chosen.includes(advance.id)) chosen = [...chosen, advance.id];
      reload++;
      await onrevoked();
    } catch (e) {
      problem =
        e instanceof Error && e.message ? e.message : "Die Ausbuchung ließ sich nicht aufheben.";
    } finally {
      revoking = false;
    }
  }

  async function create() {
    problem = "";
    const list: RemainderTotal[] = groups.map((g) => ({
      category: g.category,
      rate: g.rate,
      net: String(netAmount(totals[g.key] ?? "") ?? 0),
    }));
    if (!(await oncreate(chosen, list))) problem = "Der Entwurf ließ sich nicht anlegen.";
  }
</script>

{#if applies && available}
  <section class="sheet-card remainder" aria-labelledby="remainder-title">
    <div class="remainder-head">
      <h3 id="remainder-title">Rest abrechnen</h3>
      <p>
        Die <Term id="restrechnung">Restrechnung</Term> nennt nur, was nach den Anzahlungen übrig ist,
        und die Umsatzsteuer darauf. Die Anzahlungen stehen darin nicht mehr.
      </p>
    </div>
    {#if open}
      <form
        onsubmit={(event) => {
          event.preventDefault();
          void create();
        }}
      >
        <fieldset class="remainder-advances">
          <legend>Diese Anzahlungen abrechnen</legend>
          {#each advances as advance (advance.id)}
            <div class="remainder-item">
              <label class="remainder-choice" class:muted={writtenOff(advance)}>
                <input
                  type="checkbox"
                  checked={chosen.includes(advance.id)}
                  disabled={busy || revoking || writtenOff(advance)}
                  onchange={() => toggle(advance.id)}
                />
                <span>
                  <strong>{advance.number}</strong> vom {dateLabel(advance.issueDate)}
                  <small>
                    {#if writtenOff(advance)}
                      Am {dateLabel(advance.writeOffDate ?? "")} ausgebucht ({amountLabel(
                        advance.writtenOff ?? "0",
                      )}). Gehört der Betrag in die Restrechnung, hebe die Ausbuchung auf.
                    {:else}
                      {amountLabel(advance.received)} von {amountLabel(advance.gross)} bezahlt{Number(
                        advance.skonto ?? 0,
                      ) > 0
                        ? `, ${amountLabel(advance.skonto ?? "0")} Skonto`
                        : ""}{Number(advance.open) > 0
                        ? `, ${amountLabel(advance.open)} offen`
                        : ""}
                    {/if}
                  </small>
                </span>
              </label>
              {#if writtenOff(advance)}
                {#if confirming === advance.id}
                  <div class="remainder-revoke">
                    <p>
                      Die Ausbuchung wird aufgehoben und bleibt im Protokoll sichtbar. Danach steht
                      der Betrag wieder offen, und dein Kunde zahlt ihn mit der Restrechnung.
                    </p>
                    <div class="remainder-actions">
                      <button
                        class="secondary"
                        type="button"
                        disabled={busy || revoking}
                        onclick={() => revoke(advance)}
                      >
                        Ausbuchung aufheben
                      </button>
                      <button
                        class="text"
                        type="button"
                        disabled={revoking}
                        onclick={() => (confirming = "")}
                      >
                        Abbrechen
                      </button>
                    </div>
                  </div>
                {:else}
                  <button
                    class="text remainder-revoke-start"
                    type="button"
                    disabled={busy || revoking}
                    onclick={() => (confirming = advance.id)}
                  >
                    Ausbuchung aufheben …
                  </button>
                {/if}
              {/if}
            </div>
          {/each}
        </fieldset>
        {#if openNotice}<p class="remainder-open">{openNotice}</p>{/if}
        {#if groups.length > 0}
          <div class="remainder-totals">
            <p class="remainder-total-hint">{totalHint(groups)}</p>
            {#each groups as group (group.key)}
              <label>
                {totalLabel(group, groups.length > 1)}
                <input
                  inputmode="decimal"
                  placeholder="z. B. 10.000,00"
                  autocomplete="off"
                  bind:value={totals[group.key]}
                  disabled={busy}
                />
              </label>
              {#if restOf(group) !== null}
                <p class="remainder-rest" class:negative={(restOf(group) ?? 0) < 0}>
                  {restLine(group, restOf(group) ?? 0)}
                </p>
              {/if}
            {/each}
          </div>
        {/if}
        {#if problem}<p class="remainder-problem" role="alert">{problem}</p>{/if}
        <div class="remainder-actions">
          <button class="secondary" disabled={busy || !ready}>Entwurf anlegen</button>
          <button class="text" type="button" disabled={busy} onclick={() => (open = false)}>
            Abbrechen
          </button>
        </div>
      </form>
    {:else}
      <div class="remainder-actions">
        <button class="secondary" disabled={busy} onclick={start}>Rest abrechnen …</button>
      </div>
    {/if}
    <AdvanceSupply {draft} {busy} onsave={onsavesupply} embedded />
  </section>
{:else if !applies || loaded}
  <!-- Once another invoice took the advance over, only a recorded day is left to show. -->
  <AdvanceSupply {draft} {busy} onsave={onsavesupply} />
{/if}

<style>
  .remainder {
    display: grid;
    gap: 16px;
    font-size: 13px;
    line-height: 1.5;
  }
  .remainder h3,
  .remainder p {
    margin: 0;
  }
  .remainder h3 {
    font-size: var(--ui-subsection-title-size);
    font-weight: 600;
  }
  .remainder-head {
    display: grid;
    gap: 4px;
  }
  .remainder-head p,
  .remainder-choice small {
    color: var(--theme-muted);
  }
  .remainder form {
    display: grid;
    gap: 16px;
  }
  .remainder-advances {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  .remainder-advances legend {
    padding: 0;
    margin-bottom: 4px;
    font-weight: 600;
  }
  .remainder-choice {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    min-width: 0;
  }
  .remainder-item {
    display: grid;
    gap: 6px;
    justify-items: start;
    min-width: 0;
  }
  .remainder-choice.muted strong {
    color: var(--theme-muted);
  }
  .remainder-revoke-start,
  .remainder-revoke {
    margin-left: 26px;
  }
  .remainder-revoke {
    display: grid;
    gap: 8px;
  }
  .remainder-choice input {
    flex: none;
    margin-top: 3px;
  }
  .remainder-choice span {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .remainder-totals {
    display: grid;
    gap: 8px;
  }
  .remainder-totals label {
    display: grid;
    gap: 4px;
    max-width: 320px;
  }
  .remainder-rest,
  .remainder-open,
  .remainder-total-hint {
    color: var(--theme-muted);
  }
  .remainder-rest.negative,
  .remainder-problem {
    color: var(--theme-error-text);
  }
  .remainder-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 12px;
    align-items: center;
  }
</style>
