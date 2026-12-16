<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { onMount, onDestroy, tick, untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    Reconciliation,
    BookingReview,
    LegacyMatch,
    PaymentBooking,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import PlusHint from "../../components/PlusHint.svelte";
  import FilePicker from "../../components/FilePicker.svelte";
  import Notice from "../../components/Notice.svelte";
  import AssignDialog from "./AssignDialog.svelte";
  import IncomeDialog from "./IncomeDialog.svelte";
  import ExpenseDialog from "../expenses/ExpenseDialog.svelte";
  import { decodeCSV } from "../../lib/paymentWorkflow";
  import { Events } from "@wailsio/runtime";
  import type { Expense } from "../../../bindings/papierleicht.de/core/store/models";
  import type { Category } from "../../../bindings/papierleicht.de/core/taxforms/models";
  import { splitSummary, treatmentLabel } from "../../lib/treatments";
  import { paymentMoney as money } from "../../lib/paymentWorkflow";
  import { fromSupplier } from "../../lib/incomes";
  import { dateLabel } from "../../lib/format";
  import { serviceErrorMessage } from "../../lib/errors";
  import { cached, remember } from "../../lib/cache";
  import { reviewHint, type JournalHint } from "../../lib/journal";
  let {
    revision = 0,
    csvOpen = $bindable(false),
    openBooking = $bindable(""),
    accountID = "",
    onchanged = async () => {},
    onallaccounts = () => {},
    onbusychange = (_busy: boolean) => {},
    onpendingchange = (_count: number, _hints: Record<string, JournalHint>) => {},
  }: {
    revision?: number;
    csvOpen?: boolean;
    /** A booking to assign, or one without an invoice to look at; cleared once it is open. */
    openBooking?: string;
    /** The account the bank page has open; a CSV import starts with it. */
    accountID?: string;
    onchanged?: () => Promise<void>;
    onallaccounts?: () => void;
    onbusychange?: (busy: boolean) => void;
    /** Reports the bookings still waiting for an assignment once they are known,
        with what the app found for each. */
    onpendingchange?: (count: number, hints: Record<string, JournalHint>) => void;
  } = $props();
  // The last result shows right away while the page reconciles again.
  let result = $state<Reconciliation | null>(
      cached<Reconciliation>("payments:reconciliation") ?? null,
    ),
    busy = $state(false),
    error = $state(""),
    notice = $state("");
  let activeBooking = $state("");
  let csv = $state(""),
    csvFilename = $state(""),
    account = $state(""),
    preview = $state<PaymentBooking[] | null>(null),
    // Lines that probably repeat a stored booking and go in anyway.
    includeSimilar = $state<string[]>([]),
    csvAccounts = $state<string[]>([]),
    previewCSV = $state(""),
    importedRows = $state(0),
    previewAccount = $state("");
  let removeBooking = $state(""),
    removeReason = $state("");
  // Outgoing bookings without invoice can become a receipt (bank fee,
  // subscription, card payment).
  let expenseDraft = $state<Partial<Expense> | null>(null),
    expenseCategories = $state<Category[]>([]),
    smallBusiness = $state(false);
  let freelance = $state(false);
  onMount(() => {
    API.TaxSetup().then(
      (setup) => (freelance = setup.activity === "freelance"),
      () => {},
    );
  });
  async function captureExpense(review: BookingReview) {
    error = "";
    try {
      const [cats, setup] = await Promise.all([API.ExpenseCategories(), API.TaxSetup()]);
      expenseCategories = cats ?? [];
      smallBusiness = setup.smallBusiness;
      const date = review.booking.data.booking_date;
      expenseDraft = {
        bookingId: review.booking.id,
        supplier: review.booking.data.counterparty_name || review.booking.data.description || "",
        note: review.booking.data.description || "",
        gross: review.remaining.replace("-", ""),
        paidDate: date,
        paidWith: "bank",
      };
    } catch (cause) {
      error = serviceErrorMessage(
        cause,
        "Der Beleg konnte nicht vorbereitet werden. Versuche es noch einmal.",
      );
    }
  }
  // Bank receipts without an invoice of this app become an income.
  let incomeReview = $state<BookingReview | null>(null),
    incomeLegacy = $state<LegacyMatch | null>(null),
    legacyMatches = $state<LegacyMatch[]>([]),
    taxBasis = $state("soll");
  async function captureIncome(review: BookingReview, legacy: LegacyMatch | null = null) {
    error = "";
    try {
      const [cats, setup] = await Promise.all([API.ExpenseCategories(), API.TaxSetup()]);
      expenseCategories = cats ?? [];
      smallBusiness = setup.smallBusiness;
      taxBasis = setup.taxBasis;
      incomeLegacy = legacy;
      incomeReview = review;
    } catch (cause) {
      error = serviceErrorMessage(
        cause,
        "Die Einnahme konnte nicht vorbereitet werden. Versuche es noch einmal.",
      );
    }
  }
  const takesIncome = (review: BookingReview) =>
    !review.remaining.startsWith("-") && review.booking.data.currency === "EUR";
  // Archived invoices that fit the booking; only strong matches are suggested.
  async function suggestLegacy(review: BookingReview) {
    legacyMatches = [];
    if (!takesIncome(review)) return;
    try {
      const found = (await API.LegacyMatches("outgoing", review.booking.id, "")) ?? [];
      if (activeBooking === review.booking.id)
        legacyMatches = found
          .filter((m) => m.reasons?.includes("Rechnungsnummer") || (m.reasons?.length ?? 0) > 1)
          .slice(0, 3);
    } catch {
      // Without suggestions the dialog still offers the search.
    }
  }
  const csvExample = [
    "Buchungstag;Betrag;Währung;Name Zahlungsbeteiligter;IBAN Zahlungsbeteiligter;Verwendungszweck",
    "28.11.2026;1.190,00;EUR;Muster GmbH;DE02120300000000202051;RE-2026-0012",
    "29.11.2026;-24,00;EUR;Parkhaus Mitte;;Parken Kundentermin",
  ].join("\n");
  let disposed = false,
    request = 0;
  const pending = $derived(result?.pending ?? []);
  $effect(() => {
    if (!result) return;
    const hints: Record<string, JournalHint> = {};
    for (const r of pending) {
      // Partly assigned, only the rest is listed.
      const whole = bookingMoney(r.booking);
      const rest = money(r.remaining, r.booking.data.currency) !== whole;
      hints[r.booking.id] = { ...reviewHint(r), note: rest ? `Rest von ${whole}` : "" };
    }
    onpendingchange(pending.length, hints);
  });
  let restoringId = $state("");
  const active = $derived(pending.find((r) => r.booking.id === activeBooking));
  const removing = $derived(pending.find((r) => r.booking.id === removeBooking));
  /** Where the stored twin of a booking came from, for the hint. */
  const twinSource = (b: PaymentBooking) =>
    b.source === "bank" ? "per FinTS abgerufen" : "aus einer früheren CSV-Datei";
  const hidden = $derived(result?.other ?? []);
  const restoring = $derived(hidden.find((r) => r.booking.id === restoringId));
  const availableInvoices = $derived(
    // A booking only settles what is still open, in its own direction.
    result?.overview.invoices?.filter(
      (b) =>
        b.currency === active?.booking.data.currency &&
        Number(b.remaining) > 0 &&
        // A credit note turns the direction of the money around.
        ((b.direction === "outgoing") !== b.credit) === !active?.remaining.startsWith("-"),
    ) ?? [],
  );
  const scale = (currency: string) =>
    new Intl.NumberFormat("de-DE", { style: "currency", currency }).resolvedOptions()
      .maximumFractionDigits ?? 2;
  const bookingMoney = (b: PaymentBooking) =>
    money(b.data.amount / 10 ** scale(b.data.currency), b.data.currency);
  // The result on screen may be older than the booking that is to be opened.
  let refreshing = $state(true);
  async function refresh() {
    const v = ++request;
    refreshing = true;
    try {
      const r = await API.ReconcilePayments();
      if (disposed || v !== request) return;
      result = remember("payments:reconciliation", r);
      if (r.automatic)
        notice = `${r.automatic} ${r.automatic === 1 ? "Zahlung" : "Zahlungen"} automatisch zugeordnet.`;
      await onchanged();
    } catch (e) {
      if (!disposed && v === request)
        error = serviceErrorMessage(
          e,
          "Der Bankabgleich hat nicht geklappt. Versuche es gleich noch einmal.",
        );
    } finally {
      if (v === request) refreshing = false;
    }
  }
  $effect(() => {
    const r = revision;
    void r;
    void refresh();
  });
  onDestroy(() => {
    disposed = true;
    request++;
    onbusychange(false);
  });
  async function run(action: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    onbusychange(true);
    error = "";
    notice = "";
    try {
      await action();
      await refresh();
    } catch (e) {
      error = serviceErrorMessage(
        e,
        "Die Zuordnung konnte nicht gespeichert werden. Versuche es noch einmal.",
      );
    } finally {
      busy = false;
      if (!disposed) onbusychange(false);
    }
  }
  $effect(() => {
    if (!openBooking || !result) return;
    const id = openBooking;
    const review = result.pending?.find((r) => r.booking.id === id);
    const treated = result.other?.some((r) => r.booking.id === id);
    if (!review && !treated && refreshing) return;
    openBooking = "";
    untrack(() => {
      error = "";
      notice = "";
      if (review) choose(review, null);
      else if (treated) restoringId = id;
    });
  });
  let reviewTrigger: HTMLButtonElement | null = null;
  function closeReview() {
    if (busy) return;
    activeBooking = "";
    removeBooking = "";
    void tick().then(() => {
      if (reviewTrigger?.isConnected) reviewTrigger.focus({ preventScroll: true });
    });
  }
  function choose(r: BookingReview, trigger: HTMLButtonElement | null) {
    reviewTrigger = trigger;
    error = "";
    activeBooking = r.booking.id;
    void suggestLegacy(r);
  }
  function chooseRemove(r: BookingReview) {
    error = "";
    removeReason = r.twin ? "doppelt importiert" : "";
    activeBooking = "";
    removeBooking = r.booking.id;
  }
  async function remove() {
    if (!removing) return;
    const id = removing.booking.id;
    await run(async () => {
      await API.RemovePaymentBooking(id, removeReason);
      removeBooking = "";
      notice =
        "Bankumsatz entfernt. Das Änderungsprotokoll hält fest, was entfernt wurde und warum.";
    });
  }
  async function restore() {
    if (!restoring) return;
    const id = restoring.booking.id;
    await run(async () => {
      await API.SetBookingTreatment(id, "", "Einordnung ohne Rechnung aufgehoben");
      restoringId = "";
      notice = "Einordnung aufgehoben. Der Bankumsatz steht wieder unter „Zuordnen“.";
    });
  }
  // Takes the CSV the user picked or dropped; the preview starts over.
  function takeCSV(name: string, data: ArrayBuffer) {
    csv = decodeCSV(data);
    csvFilename = name;
    preview = null;
    includeSimilar = [];
  }
  // The same account always gets the same label: a different one would make
  // every booking of the next import look new.
  $effect(() => {
    if (!csvOpen) return;
    void API.PaymentBookings()
      .then((rows) => {
        const ids = [
          ...new Set((rows ?? []).filter((b) => b.source === "csv").map((b) => b.accountId)),
        ].sort();
        csvAccounts = ids;
        if (account) return;
        if (accountID && ids.includes(accountID)) account = accountID;
        else if (ids.length === 1) account = ids[0];
      })
      .catch(() => {});
  });
  // A bank statement dropped on the "CSV importieren" tile or into the open
  // dialog: main.go reads the file and reports it here.
  $effect(() =>
    Events.On("payments:csv-drop", (event) => {
      if (busy) return;
      const file = event.data as { filename: string; encoded: string; error: string };
      csvOpen = true;
      if (file.error) {
        error = file.error;
        return;
      }
      error = "";
      takeCSV(file.filename, Uint8Array.from(atob(file.encoded), (c) => c.charCodeAt(0)).buffer);
    }),
  );
  async function checkCSV() {
    await run(async () => {
      preview = await API.PreviewPaymentCSV(account, csv);
      includeSimilar = [];
      previewCSV = csv;
      previewAccount = account;
    });
  }
  async function importCSV() {
    if (!preview || csv !== previewCSV || account !== previewAccount) return;
    await run(async () => {
      const n = await API.ImportPaymentCSVWith(account, csv, includeSimilar);
      onallaccounts();
      preview = null;
      csv = "";
      csvFilename = "";
      includeSimilar = [];
      csvOpen = false;
      notice = `${n} Bankumsätze importiert. Ordne sie jetzt zu.`;
      importedRows = n;
    });
  }
</script>

<section class="bank-review" aria-label="Bankabgleich">
  {#if error && !active && !restoring && !csvOpen}<p role="alert" class="error">
      {error}
    </p>{/if}{#if notice}<p role="status" class="success">
      {notice}
    </p>{/if}{#if importedRows}<PlusHint
      id="bank-csv-done"
      topic="fints"
      text={`Das waren ${importedRows} Bankumsätze von Hand. Mit Plus holst du sie künftig per Klick von deiner Bank.`}
    />{/if}
  {#if expenseDraft}<ExpenseDialog
      initial={expenseDraft}
      categories={expenseCategories}
      {smallBusiness}
      onclose={() => (expenseDraft = null)}
      onsaved={async (saved) => {
        expenseDraft = null;
        notice = `Als Ausgabe erfasst: ${saved.supplier}. Der Bankumsatz ist damit geklärt.`;
        await onchanged();
        await refresh();
      }}
    />{/if}
  {#if incomeReview}<IncomeDialog
      review={incomeReview}
      legacy={incomeLegacy}
      categories={expenseCategories}
      {smallBusiness}
      {taxBasis}
      onclose={() => (incomeReview = null)}
      onsaved={async (saved) => {
        incomeReview = null;
        notice = `${fromSupplier(saved.kind) ? "Erstattung" : "Einnahme"} ${saved.number} erfasst: ${saved.partner}.`;
        await onchanged();
        await refresh();
      }}
    />{/if}
  {#if active}{#key active.booking.id}<AssignDialog
        review={active}
        invoices={availableInvoices}
        {legacyMatches}
        amountLabel={bookingMoney(active.booking)}
        {freelance}
        {twinSource}
        {busy}
        {error}
        onclose={closeReview}
        onexpense={() => {
          const review = active!;
          activeBooking = "";
          void captureExpense(review);
        }}
        onincome={(match) => {
          const review = active!;
          activeBooking = "";
          void captureIncome(review, match);
        }}
        onremove={() => chooseRemove(active!)}
        onassign={(action, done) =>
          void run(async () => {
            await action();
            activeBooking = "";
            notice = done;
          })}
      />{/key}{/if}
  {#if removing}<FormDialog
      title="Bankumsatz entfernen"
      description={[
        dateLabel(removing.booking.data.booking_date),
        bookingMoney(removing.booking),
        removing.booking.data.counterparty_name,
        removing.booking.data.description,
      ]
        .filter(Boolean)
        .join(" · ")}
      {busy}
      {error}
      onclose={closeReview}
      onsubmit={() => void remove()}
    >
      <div class="dialog-stack">
        <p>
          Für Zeilen, die doppelt oder versehentlich importiert wurden. Der Bankumsatz verschwindet
          aus der App, das Änderungsprotokoll hält ihn mit Grund fest. Bleibt das Original
          gespeichert, erkennt die Vorschau ihn bei einem späteren Import wieder als doppelt.
        </p>
        <label>
          Grund<input
            bind:value={removeReason}
            maxlength="2000"
            required
            placeholder="z. B. doppelt importiert"
            disabled={busy}
          />
        </label>
      </div>
      {#snippet footer()}
        <button class="secondary" type="button" disabled={busy} onclick={closeReview}>
          Abbrechen
        </button>
        <button class="primary" type="submit" disabled={busy || !removeReason.trim()}>
          Bankumsatz entfernen
        </button>
      {/snippet}
    </FormDialog>{/if}
  {#if restoring}<FormDialog
      title="Bankumsatz ohne Rechnung"
      description={[
        dateLabel(restoring.booking.data.booking_date),
        bookingMoney(restoring.booking),
        restoring.booking.data.counterparty_name,
        restoring.booking.data.description,
      ]
        .filter(Boolean)
        .join(" · ")}
      {busy}
      {error}
      onclose={() => {
        restoringId = "";
        closeReview();
      }}
      onsubmit={() => void restore()}
    >
      <p class="plain">
        Eingeordnet als „{treatmentLabel(
          restoring.treatment.kind,
        )}“{#if restoring.treatment.parts?.length}
          ({splitSummary(restoring.treatment.parts)}){/if}{#if restoring.treatment.note}:
          {restoring.treatment.note}{/if}. Hebst du die Einordnung auf, steht der Bankumsatz wieder
        unter „<Term id="zuordnen">Zuordnen</Term>“.
      </p>
      {#snippet footer()}
        <button
          class="secondary"
          type="button"
          disabled={busy}
          onclick={() => {
            restoringId = "";
            closeReview();
          }}
        >
          Abbrechen
        </button>
        <button class="primary" type="submit" disabled={busy}>Einordnung aufheben</button>
      {/snippet}
    </FormDialog>{/if}
  {#if csvOpen}<FormDialog
      title="Bankumsätze aus CSV importieren"
      description="Für Konten ohne FinTS-Abruf: Bankumsätze als CSV-Datei einlesen."
      {busy}
      {error}
      onclose={() => (csvOpen = false)}
      onsubmit={() => void importCSV()}
    >
      <div class="dialog-stack">
        <p class="form-help">
          Lade die Umsätze im Online-Banking als CSV herunter und wähle die Datei aus. Die App
          erkennt Spalten, Datum und Beträge selbst. Prüfe die Vorschau, bevor du den Import
          bestätigst. Verwende für dasselbe Konto immer dieselbe Kennung. Bankumsätze, die schon da
          sind, auch aus einem anderen Exportformat oder per <Term id="fints">FinTS</Term>, erkennt
          die Vorschau und lässt sie weg.
        </p>
        <Notice title="Kontoauszüge aufbewahren" role="note">
          <p>
            Die CSV-Datei dient nur zum Einlesen und ist kein Beleg. Lege den Kontoauszug deiner
            Bank als PDF unter „Konten“ bei den Kontoauszügen ab.
          </p>
        </Notice>
        <PlusHint
          id="bank-csv"
          topic="fints"
          text="Mit Plus rufst du Bankumsätze per FinTS ab – ohne CSV-Export."
        />
        <label>
          Kontokennung (IBAN)<input
            bind:value={account}
            list="bank-csv-accounts"
            required
            disabled={busy}
          />
        </label>
        <datalist id="bank-csv-accounts">
          {#each csvAccounts as id}<option value={id}></option>{/each}
        </datalist>
        <label
          id="bank-csv-dialog-drop"
          class="csv-field"
          data-file-drop-target={busy ? undefined : ""}
        >
          CSV-Datei<FilePicker
            accept=".csv,.txt,text/csv"
            disabled={busy}
            filename={csvFilename}
            empty="Keine Datei ausgewählt – du kannst sie auch hier ablegen."
            onpick={async (f) => {
              if (f.size > 5_000_000) {
                error = "Die CSV-Datei ist zu groß (maximal 5 MB).";
                return;
              }
              takeCSV(f.name, await f.arrayBuffer());
            }}
          />
        </label>
        <label>
          CSV-Inhalt<textarea
            bind:value={csv}
            rows="5"
            disabled={busy}
            spellcheck="false"
            placeholder={csvExample}></textarea>
        </label>
        <p class="form-help">
          Nötig sind eine Spalte für das Datum (Buchungstag, Buchungsdatum oder Datum) und eine für
          den Betrag (Betrag oder Umsatz, auch Soll und Haben). Getrennt wird mit Semikolon, Komma,
          Tab oder senkrechtem Strich.
        </p>
        <button
          class="secondary start"
          type="button"
          disabled={busy || !csv || !account}
          onclick={() => void checkCSV()}
        >
          Vorschau & Duplikatprüfung
        </button>
        {#if preview}{@const fresh = preview.filter((b) => !b.duplicate && !b.similar).length}
          <p>
            {fresh}
            {fresh === 1 ? "neuer Bankumsatz" : "neue Bankumsätze"} · {preview.filter(
              (b) => b.similar,
            ).length}
            wahrscheinlich doppelt · {preview.filter((b) => b.duplicate).length} bereits vorhanden
          </p>
          {#if preview.some((b) => b.similar)}<p class="form-help">
              „Wahrscheinlich doppelt“: Am selben Tag gibt es schon einen Bankumsatz über denselben
              Betrag mit ähnlichem Text, etwa aus einem anderen Exportformat. Diese Zeilen bleiben
              draußen. Waren es wirklich zwei Zahlungen, hake sie an.
            </p>{/if}
          <div class="table-wrap">
            <table>
              <thead>
                <tr><th>Datum</th><th>Betrag</th><th>Partner / Zweck</th><th>Prüfung</th></tr>
              </thead><tbody>
                {#each preview as b}<tr>
                    <td class="nowrap">{dateLabel(b.data.booking_date)}</td><td class="nowrap">
                      {bookingMoney(b)}
                    </td><td class="purpose">
                      {b.data.counterparty_name} · {b.data.description}
                    </td><td>
                      {#if b.duplicate}Bereits vorhanden{:else if b.similar}Wahrscheinlich doppelt<label
                          class="similar-choice"
                        >
                          <input
                            type="checkbox"
                            bind:group={includeSimilar}
                            value={b.id}
                            disabled={busy}
                          /> Trotzdem importieren
                        </label>{:else}Neu{/if}
                    </td>
                  </tr>{/each}
              </tbody>
            </table>
          </div>{/if}
      </div>
      {#snippet footer()}
        <button class="secondary" type="button" disabled={busy} onclick={() => (csvOpen = false)}>
          Abbrechen
        </button>
        <button
          class="primary"
          type="submit"
          disabled={busy || !preview || csv !== previewCSV || account !== previewAccount}
        >
          Import bestätigen
        </button>
      {/snippet}
    </FormDialog>{/if}
</section>

<style>
  .start {
    justify-self: start;
  }
  .plain {
    margin: 0;
  }
  .similar-choice {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 4px;
    color: var(--theme-muted);
    font-weight: 400;
    font-size: 12px;
    white-space: nowrap;
  }
  /* The file field is a native drop target; the runtime marks it while a file hovers. */
  .csv-field {
    border-radius: 8px;
  }
  .csv-field:global(.file-drop-target-active) {
    outline: 2px solid var(--theme-focus);
    outline-offset: 4px;
    background: var(--theme-hover);
  }
  input,
  textarea {
    width: 100%;
    min-width: 0;
  }
  textarea {
    resize: vertical;
  }
  .table-wrap {
    overflow: auto;
    overscroll-behavior: contain;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    text-align: left;
    padding: 8px;
    border-bottom: 1px solid var(--theme-border);
    vertical-align: top;
  }
  td.nowrap {
    white-space: nowrap;
  }
  td.purpose {
    overflow-wrap: anywhere;
  }
  .error {
    color: var(--theme-error-text);
  }
  .success {
    color: var(--theme-success-text);
    font-size: 13px;
  }
  .error,
  .success {
    overflow-wrap: anywhere;
  }
</style>
