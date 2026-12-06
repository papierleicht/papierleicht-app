<script lang="ts">
  import { Events } from "@wailsio/runtime";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    BankStatement,
    BankStatementAccount,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import DateField from "../../components/DateField.svelte";
  import EntryRow from "../../components/EntryRow.svelte";
  import FilePicker from "../../components/FilePicker.svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import ListHeader from "../../components/ListHeader.svelte";
  import Notice from "../../components/Notice.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import { dateLabel } from "../../lib/format";
  import { encodeInvoiceFile } from "../../lib/received";
  import {
    monthBounds,
    monthLabel,
    missingText,
    periodLabel,
    previousMonth,
  } from "../../lib/bankStatements";

  let {
    name,
    disabled = false,
    revision = 0,
  }: {
    /** The name the page shows for an account (IBAN or CSV label). */
    name: (account: string) => string;
    disabled?: boolean;
    /** Changes when bookings changed, so the missing months are read again. */
    revision?: unknown;
  } = $props();

  // How many statements an account shows before "Alle anzeigen".
  const shown = 6;

  let accounts = $state<BankStatementAccount[]>([]);
  let loadError = $state("");
  let notice = $state("");
  let expanded = $state<Record<string, boolean>>({});

  async function load() {
    try {
      accounts = (await API.BankStatements()) ?? [];
      loadError = "";
    } catch (error) {
      loadError = serviceErrorMessage(error, "Die Kontoauszüge ließen sich nicht laden.");
    }
  }
  $effect(() => {
    void revision;
    void load();
  });

  // Filing a statement.
  let adding = $state<{ account: string; from: string; to: string } | null>(null);
  let file = $state<{ name: string; encoded: string } | null>(null);
  let busy = $state(false);
  let error = $state("");

  function openAdd(account: string, month = "") {
    const missing = accounts.find((a) => a.account === account)?.missing ?? [];
    const [from, to] = monthBounds(month || missing[0] || previousMonth());
    adding = { account, from, to };
    file = null;
    error = "";
  }
  async function pick(picked: File) {
    error = "";
    try {
      file = { name: picked.name, encoded: await encodeInvoiceFile(picked) };
    } catch (e) {
      error = serviceErrorMessage(e, "Die Datei ließ sich nicht lesen.");
    }
  }
  $effect(() =>
    Events.On("bank:statement-drop", (event) => {
      if (!adding || busy) return;
      const dropped = event.data as { filename: string; encoded: string; error: string };
      error = dropped.error;
      if (!dropped.error) file = { name: dropped.filename, encoded: dropped.encoded };
    }),
  );
  async function add() {
    if (!adding || !file || busy) return;
    busy = true;
    error = "";
    try {
      const saved = await API.AddBankStatement(
        adding.account,
        adding.from,
        adding.to,
        file.name,
        file.encoded,
      );
      notice = `Kontoauszug ${periodLabel(saved.from, saved.to)} für ${name(saved.account)} abgelegt.`;
      adding = null;
      await load();
    } catch (e) {
      error = serviceErrorMessage(e, "Der Kontoauszug ließ sich nicht ablegen.");
    } finally {
      busy = false;
    }
  }

  // A filed statement, opened from its row.
  let open = $state<BankStatement | null>(null);
  let withdrawing = $state(false);
  let reason = $state("");
  function show(statement: BankStatement) {
    open = statement;
    withdrawing = false;
    reason = "";
    error = "";
  }
  async function view() {
    if (!open) return;
    error = "";
    try {
      await API.OpenBankStatement(open.id);
    } catch (e) {
      error = serviceErrorMessage(e, "Der Kontoauszug ließ sich nicht öffnen.");
    }
  }
  async function withdraw() {
    if (!open || busy || !reason.trim()) return;
    busy = true;
    error = "";
    try {
      await API.WithdrawBankStatement(open.id, reason);
      notice = `Kontoauszug ${periodLabel(open.from, open.to)} zurückgezogen. Die Datei bleibt mit dem Grund erhalten.`;
      open = null;
      await load();
    } catch (e) {
      error = serviceErrorMessage(e, "Der Kontoauszug ließ sich nicht zurückziehen.");
    } finally {
      busy = false;
    }
  }
</script>

{#if accounts.length || loadError}<section
    class="bank-statements"
    aria-labelledby="bank-statements-title"
  >
    <h2 id="bank-statements-title">Kontoauszüge</h2>
    <p class="form-help">
      Die Kontoauszüge deiner Bank sind die Belege zu den Umsätzen. Lege sie als PDF aus dem
      Online-Banking ab. Die App bewahrt sie unverändert auf und nimmt sie in Sicherung und
      Prüferexport mit. Aufzubewahren sind sie in der Regel 8 Jahre.
    </p>
    {#if loadError}<Notice tone="error" role="alert"><p>{loadError}</p></Notice>{/if}
    {#if notice}<Notice tone="success"><p>{notice}</p></Notice>{/if}
    {#each accounts as item (item.account)}
      {@const all = item.statements ?? []}
      {@const missing = item.missing ?? []}
      <div class="statement-account">
        <ListHeader
          count="{name(item.account)} · {all.length}
          {all.length === 1 ? 'Kontoauszug' : 'Kontoauszüge'}"
        >
          {#snippet aside()}
            <button
              class="secondary"
              type="button"
              {disabled}
              onclick={() => openAdd(item.account)}
            >
              Auszug ablegen
            </button>
          {/snippet}
        </ListHeader>
        {#if missing.length}<Notice tone="warning" title="Auszüge fehlen">
            <p>{missingText(missing)}</p>
            {#snippet actions()}
              <button
                class="secondary"
                type="button"
                {disabled}
                onclick={() => openAdd(item.account, missing[0])}
              >
                {monthLabel(missing[0])} ablegen
              </button>
            {/snippet}
          </Notice>{/if}
        {#if all.length}<div class="invoice-rows">
            {#each expanded[item.account] ? all : all.slice(0, shown) as statement (statement.id)}
              <EntryRow
                title={periodLabel(statement.from, statement.to)}
                subtitle="{statement.filename} · {statement.source === 'fints'
                  ? 'Von der Bank abgerufen'
                  : 'Von Hand abgelegt'}"
                meta={dateLabel(statement.addedAt.slice(0, 10))}
                tooltip="Kontoauszug ansehen"
                {disabled}
                onclick={() => show(statement)}
              >
                {#snippet status()}
                  {#if statement.withdrawn}<span class="badge">Zurückgezogen</span>{/if}
                {/snippet}
              </EntryRow>
            {/each}
          </div>
          {#if all.length > shown}<button
              class="text-button more"
              type="button"
              onclick={() => (expanded[item.account] = !expanded[item.account])}
            >
              {expanded[item.account] ? "Weniger anzeigen" : `Alle ${all.length} anzeigen`}
            </button>{/if}
        {:else if !missing.length}<p class="form-help">Noch kein Kontoauszug abgelegt.</p>{/if}
      </div>
    {/each}
  </section>{/if}

{#if adding}<FormDialog
    title="Kontoauszug ablegen"
    description="Das PDF deiner Bank für {name(adding.account)}."
    {busy}
    {error}
    onclose={() => (adding = null)}
    onsubmit={() => void add()}
  >
    <div class="dialog-stack">
      {#if accounts.length > 1}<label>
          Konto<select bind:value={adding.account} disabled={busy}>
            {#each accounts as item (item.account)}<option value={item.account}>
                {name(item.account)}
              </option>{/each}
          </select>
        </label>{/if}
      <div class="period">
        <label>Von<DateField bind:value={adding.from} required disabled={busy} /></label>
        <label>Bis<DateField bind:value={adding.to} required disabled={busy} /></label>
      </div>
      <p class="form-help">
        Den Zeitraum findest du oben auf dem Auszug. Für einen ganzen Monat ist er schon
        eingetragen.
      </p>
      <label id="bank-statement-drop" data-file-drop-target={busy ? undefined : ""}>
        PDF-Datei<FilePicker
          accept=".pdf,application/pdf"
          disabled={busy}
          filename={file?.name ?? ""}
          empty="Keine Datei ausgewählt – du kannst sie auch hier ablegen."
          onpick={(picked) => void pick(picked)}
        />
      </label>
    </div>
    {#snippet footer()}
      <button class="secondary" type="button" disabled={busy} onclick={() => (adding = null)}>
        Abbrechen
      </button>
      <button class="primary" type="submit" disabled={busy || !file}>Ablegen</button>
    {/snippet}
  </FormDialog>{/if}

{#if open}<FormDialog
    title="Kontoauszug {periodLabel(open.from, open.to)}"
    description="{name(open.account)} · {open.filename}"
    {busy}
    {error}
    onclose={() => (open = null)}
    onsubmit={() => void withdraw()}
  >
    <div class="dialog-stack">
      <dl class="statement-facts">
        <dt>Zeitraum</dt>
        <dd>{dateLabel(open.from)} bis {dateLabel(open.to)}</dd>
        <dt>Herkunft</dt>
        <dd>
          {open.source === "fints" ? "Von der Bank per FinTS abgerufen" : "Von Hand abgelegt"} am
          {dateLabel(open.addedAt.slice(0, 10))}
        </dd>
        {#if open.withdrawn}<dt>Zurückgezogen</dt>
          <dd>am {dateLabel(open.withdrawn.at.slice(0, 10))}: {open.withdrawn.reason}</dd>{/if}
      </dl>
      {#if withdrawing}<label>
          Grund<input
            bind:value={reason}
            required
            maxlength="200"
            disabled={busy}
            placeholder="z. B. falsches Konto oder falscher Monat"
          />
        </label>
        <p class="form-help">
          Der Auszug zählt dann nicht mehr für seinen Zeitraum. Die Datei bleibt mit dem Grund im
          Archiv und im Änderungsprotokoll.
        </p>{/if}
    </div>
    {#snippet footer()}
      {#if withdrawing}<button
          class="secondary"
          type="button"
          disabled={busy}
          onclick={() => (withdrawing = false)}
        >
          Abbrechen
        </button>
        <button class="primary" type="submit" disabled={busy || !reason.trim()}>
          Zurückziehen
        </button>
      {:else}{#if !open?.withdrawn}<button
            class="text-button danger-text"
            type="button"
            disabled={busy || disabled}
            onclick={() => (withdrawing = true)}
          >
            Falsch abgelegt …
          </button>{/if}
        <button class="secondary" type="button" onclick={() => (open = null)}>Schließen</button>
        <button class="primary" type="button" onclick={() => void view()}>Öffnen</button>{/if}
    {/snippet}
  </FormDialog>{/if}

<style>
  .bank-statements {
    display: grid;
    gap: 12px;
    min-width: 0;
    margin: 24px 0 20px;
  }
  .bank-statements h2 {
    margin: 0;
    font-size: 17px;
  }
  .bank-statements > p {
    margin: 0;
  }
  /* 12px between header, notice and rows, as below the account list. */
  .statement-account {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .statement-account > :global(.list-header) {
    margin-bottom: 0;
  }
  .statement-account + .statement-account {
    margin-top: 8px;
  }
  .more {
    justify-self: start;
  }
  .period {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 12rem), 1fr));
    gap: 12px;
  }
  .statement-facts {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 16px;
    margin: 0;
  }
  .statement-facts dt {
    color: var(--theme-muted);
  }
  .statement-facts dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
