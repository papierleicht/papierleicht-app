<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { onMount, untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { PaymentBooking } from "../../../bindings/papierleicht.de/core/service/models";
  import type { Income } from "../../../bindings/papierleicht.de/core/store/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import ProofRows from "../../components/ProofRows.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import { amountLabel, dateLabel } from "../../lib/format";
  import { encodeInvoiceFile } from "../../lib/received";
  import { paymentMoney as money } from "../../lib/paymentWorkflow";
  import {
    awaitsBooking,
    fromSupplier,
    incomeAccept,
    incomeFileError,
    incomeFileType,
    incomeKindLabel,
    incomeWay,
    incomeWayLabels,
    rateLabel,
  } from "../../lib/incomes";
  import { selfProofHints, selfProofLabel } from "../../lib/selfProof";

  let {
    income,
    onclose,
    onchanged,
  }: {
    income: Income;
    onclose: () => void;
    /** Called after the income was cancelled or got its file. */
    onchanged: (message: string) => void;
  } = $props();

  let cancelling = $state(false);
  let reason = $state("");
  let confirmSelf = $state(false);
  let proofReason = $state("");
  let note = $state("");
  let busy = $state(false);
  let error = $state("");
  const cancelled = $derived(!!income.cancelledAt);
  const name = $derived(fromSupplier(income.kind) ? "Erstattung" : "Einnahme");

  const rows = $derived(
    [
      ["Gehört zu", fromSupplier(income.kind) ? "Ausgaben" : ""],
      ["Art", incomeKindLabel(income.kind)],
      ["Von", income.partner],
      ["Rechnungs- oder Belegnummer", income.documentNumber],
      ["Betrag", money(income.gross, "EUR")],
      [
        "Erhalten",
        `${incomeWayLabels[incomeWay(income)] ?? ""}${awaitsBooking(income) ? " · Bankumsatz nicht zugeordnet" : ""}`,
      ],
      [
        "Umsatzsteuer",
        `${rateLabel(income.taxRate)}${Number(income.tax) ? ` · ${money(income.tax, "EUR")}` : ""}${income.declared ? " · schon anderweitig angemeldet" : ""}`,
      ],
      [
        "Datum für die Umsatzsteuer",
        income.taxDate !== income.date ? dateLabel(income.taxDate) : "",
      ],
      ["Kunde im Ausland", [income.country, income.vatId].filter(Boolean).join(" · ")],
      ["Wofür", income.note],
      [
        "Beleg",
        income.attachmentName ||
          (income.legacyId
            ? "Beleg im Altbestand"
            : income.selfProof
              ? selfProofLabel(income.proofReason ?? "")
              : ""),
      ],
      [
        "Storniert",
        cancelled ? `${dateLabel(income.cancelledAt!.slice(0, 10))}: ${income.cancelReason}` : "",
      ],
    ].filter(([, value]) => value) as [string, string][],
  );

  // Recorded by hand, the bank booking may have arrived since.
  const waits = untrack(() => awaitsBooking(income));
  let bookings = $state<PaymentBooking[]>([]);
  let bookingsLoaded = $state(false);
  onMount(() => {
    if (!waits) return;
    void API.BookingsForIncome(income.id)
      .then((list) => (bookings = list ?? []))
      .catch(() => (bookings = []))
      .finally(() => (bookingsLoaded = true));
  });

  async function run(action: () => Promise<unknown>, done: string) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await action();
      if (done) onchanged(done);
    } catch (cause) {
      error = serviceErrorMessage(cause, "Das hat nicht geklappt. Versuch es noch einmal.");
    } finally {
      busy = false;
    }
  }
  const attach = (file: File) =>
    run(async () => {
      const type = incomeFileType(file.name);
      if (!type) throw new Error(incomeFileError);
      if (file.size > 10 * 1024 * 1024)
        throw new Error("Die Datei ist größer als 10 MB. Wähle eine kleinere Datei.");
      await API.AttachIncomeFile(income.id, file.name, type, await encodeInvoiceFile(file));
    }, "Beleg gespeichert.");
</script>

<FormDialog
  title={cancelling ? `${name} stornieren` : `${name} ${income.number}`}
  description={`Geldeingang vom ${dateLabel(income.date)}${cancelled ? " · storniert" : ""}`}
  {busy}
  {error}
  {onclose}
  onsubmit={() =>
    void (cancelling
      ? run(
          () => API.CancelIncome(income.id, reason),
          `${name} storniert.${income.bookingId ? " Der Bankumsatz steht wieder unter „Zuordnen“." : ""}`,
        )
      : onclose())}
>
  <div class="dialog-stack">
    {#if cancelling}
      <p class="form-help">
        Die {name} zählt dann nicht mehr und bleibt mit dem Grund sichtbar.{#if income.bookingId}
          Der Bankumsatz lässt sich neu zuordnen.{/if}
      </p>
      <label>
        Grund<input
          bind:value={reason}
          maxlength="500"
          required
          placeholder="z. B. falsche Rechnung gewählt"
          disabled={busy}
        />
      </label>
    {:else}
      <dl>
        {#each rows as [name, value] (name)}<div>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>{/each}
      </dl>
      {#if waits && bookingsLoaded}<section aria-labelledby="income-booking">
          <h3 id="income-booking" class="field-title"><Term id="bankumsatz">Bankumsatz</Term></h3>
          <div class="row-list">
            {#each bookings as b (b.id)}<div class="row">
                <div class="row-text">
                  <strong>{b.data.counterparty_name || "Bankumsatz"}</strong>
                  <small>
                    {dateLabel(b.data.booking_date)} · {amountLabel(b.data.amount / 100)}. Das Datum
                    übernimmt die App aus dem Bankumsatz.
                  </small>
                </div>
                <button
                  class="secondary"
                  type="button"
                  disabled={busy}
                  onclick={() =>
                    void run(
                      () => API.AssignBookingToIncome(b.id, income.id),
                      "Bankumsatz zugeordnet.",
                    )}
                >
                  Zuordnen
                </button>
              </div>{:else}<p class="row row-note">
                Noch kein offener Bankumsatz über {money(income.gross, "EUR")}. Sobald er da ist,
                ordnest du ihn hier oder unter „<Term id="zuordnen">Zuordnen</Term>“ zu.
              </p>{/each}
          </div>
        </section>{/if}
      {#if !cancelled && !income.fileSum}<ProofRows
          accept={incomeAccept}
          formats="PDF, Foto, XML oder E-Mail"
          allowSelf={!income.legacyId && !income.selfProof}
          bind:selfProof={confirmSelf}
          bind:reason={proofReason}
          hints={selfProofHints({
            side: "in",
            kind: income.kind,
            gross: Number(income.gross),
            taxRate: income.taxRate,
            linked: !!income.bookingId,
            smallBusiness: false,
          })}
          disabled={busy}
          onfile={(file) => void attach(file)}
        >
          {#snippet selfAction()}<div class="confirm">
              {#if !income.note}<label>
                  Wofür war das?<input bind:value={note} maxlength="2000" disabled={busy} />
                </label>{/if}
              <button
                class="primary"
                type="button"
                disabled={busy || (!income.note && !note.trim())}
                onclick={() =>
                  void run(
                    () => API.ConfirmIncomeProof(income.id, note, proofReason),
                    "Die Buchung gilt jetzt als Eigenbeleg.",
                  )}
              >
                Als Eigenbeleg bestätigen
              </button>
            </div>{/snippet}
        </ProofRows>{/if}
    {/if}
  </div>
  {#snippet footer()}
    {#if cancelling}
      <button
        class="secondary"
        type="button"
        data-back
        disabled={busy}
        onclick={() => (cancelling = false)}
      >
        Zurück
      </button>
      <button class="primary" type="submit" disabled={busy || !reason.trim()}>
        {name} stornieren
      </button>
    {:else}
      {#if !cancelled}<button
          class="secondary"
          type="button"
          disabled={busy}
          onclick={() => (cancelling = true)}
        >
          Stornieren …
        </button>{/if}
      {#if income.fileSum || income.legacyId || income.selfProof}<button
          class="secondary"
          type="button"
          disabled={busy}
          onclick={() => void run(() => API.OpenIncomeFile(income.id), "")}
        >
          {income.selfProof && !income.fileSum && !income.legacyId
            ? "Eigenbeleg öffnen"
            : "Beleg öffnen"}
        </button>{/if}
      <button class="primary" type="submit" disabled={busy}>Schließen</button>
    {/if}
  {/snippet}
</FormDialog>

<style>
  dl div {
    display: grid;
    grid-template-columns: minmax(120px, 200px) minmax(0, 1fr);
    gap: 4px 12px;
    padding: 8px 0;
    border-top: 1px solid var(--theme-border);
  }
  dl div:first-child {
    padding-top: 0;
    border-top: 0;
  }
  dt {
    color: var(--theme-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .confirm {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: start;
    gap: 12px;
    margin-top: 12px;
  }
  .confirm label {
    display: grid;
    gap: var(--ui-label-gap);
    width: 100%;
  }
  @media (max-width: 560px) {
    dl div {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
