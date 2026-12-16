<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { JournalEntry } from "../../../bindings/papierleicht.de/core/service/models";
  import type { Expense, Income } from "../../../bindings/papierleicht.de/core/store/models";
  import type { Category } from "../../../bindings/papierleicht.de/core/taxforms/models";
  import ChoiceChips from "../../components/ChoiceChips.svelte";
  import EntryRow from "../../components/EntryRow.svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import ListHeader from "../../components/ListHeader.svelte";
  import ExpenseCancelDialog from "../expenses/ExpenseCancelDialog.svelte";
  import ExpenseDialog from "../expenses/ExpenseDialog.svelte";
  import IncomeDetails from "../payments/IncomeDetails.svelte";
  import IncomeDialog from "../payments/IncomeDialog.svelte";
  import PaymentStatus from "../payments/PaymentStatus.svelte";
  import { cached, remember } from "../../lib/cache";
  import { serviceErrorMessage } from "../../lib/errors";
  import { fromSupplier } from "../../lib/incomes";
  import { amountLabel, dateLabel, localToday } from "../../lib/format";
  import {
    saveBookingOrder,
    savedBookingOrder,
    sortByDate,
    type BookingOrder,
  } from "../../lib/bankAccounts";
  import { paymentMoney as money } from "../../lib/paymentWorkflow";
  import {
    filterJournal,
    isTask,
    journalChoices,
    journalGroups,
    journalState,
    journalSums,
    journalYears,
    knownGroup,
    shortAccount,
    type JournalFilter,
    type JournalGroup,
    type JournalHint,
  } from "../../lib/journal";

  // Everything that moved money in one list, also what has no invoice; what
  // still waits for the user is one click away.
  let {
    revision = 0,
    hints = {},
    show = $bindable(""),
    onassign,
    onopen,
    onchanged = async () => {},
  }: {
    /** Changes when bookings or assignments changed. */
    revision?: number;
    /** What the app found for bookings not assigned yet, by booking. */
    hints?: Record<string, JournalHint>;
    /** A group to switch to, e.g. "open" from a link; cleared once shown. */
    show?: JournalGroup;
    /** Opens a booking without an invoice: to assign it or to undo that. */
    onassign: (bookingId: string) => void;
    /** Opens an issued ("invoice") or received invoice with its payments. */
    onopen: (kind: "invoice" | "received", id: string) => void;
    onchanged?: () => Promise<void>;
  } = $props();

  const thisYear = Number(localToday().slice(0, 4));
  // An opened invoice leads away; back here the filters are still set.
  const last = cached<JournalFilter & { year: number; month: string }>("journal:filter");
  let year = $state(last?.year ?? thisYear);
  let month = $state(last?.month ?? "");
  let group = $state<JournalGroup>(untrack(() => show) || knownGroup(last?.group));
  $effect(() => {
    if (!show) return;
    group = show;
    show = "";
  });
  let category = $state(last?.category ?? "");
  let account = $state(last?.account ?? "");
  let query = $state(last?.query ?? "");
  $effect(() => {
    remember("journal:filter", { year, month, group, category, account, query });
  });
  let rows = $state<JournalEntry[]>(cached<JournalEntry[]>("journal:rows") ?? []);
  // Bookings to assign and entries without a document, of all years.
  let tasks = $state<JournalEntry[]>(cached<JournalEntry[]>("journal:tasks") ?? []);
  let order = $state<BookingOrder>(savedBookingOrder());
  function setOrder(next: BookingOrder) {
    order = next;
    saveBookingOrder(next);
  }
  let loaded = $state(false);
  let error = $state("");
  let notice = $state("");
  let limit = $state(200);

  let since = $state(cached<number>("journal:since") ?? thisYear);
  const years = $derived(journalYears(thisYear, Math.min(since, year)));
  const months = Array.from({ length: 12 }, (_, i) => ({
    id: String(i + 1).padStart(2, "0"),
    label: new Date(2026, i, 1).toLocaleDateString("de-DE", { month: "long" }),
  }));
  const period = $derived(
    month
      ? {
          from: `${year}-${month}-01`,
          to: `${year}-${month}-${String(new Date(year, Number(month), 0).getDate()).padStart(2, "0")}`,
        }
      : { from: `${year}-01-01`, to: `${year}-12-31` },
  );

  let request = 0;
  async function load() {
    const current = ++request;
    try {
      const [list, waiting] = await Promise.all([
        API.Journal(period.from, period.to),
        API.JournalTasks(),
      ]);
      if (current !== request) return;
      rows = remember("journal:rows", list ?? []);
      tasks = remember("journal:tasks", waiting ?? []);
      error = "";
    } catch (cause) {
      if (current === request)
        error = serviceErrorMessage(cause, "Das Journal konnte nicht geladen werden.");
    } finally {
      if (current === request) loaded = true;
    }
  }
  $effect(() => {
    void revision;
    void period;
    void load();
  });
  $effect(() => {
    if (category && !categories.includes(category)) category = "";
    if (account && !accounts.includes(account)) account = "";
  });

  const task = $derived(isTask(group));
  const source = $derived(task ? tasks : rows);
  // Only what the chosen group holds can be filtered for.
  const choices = $derived(filterJournal(source, { group, category: "", account: "", query: "" }));
  const categories = $derived(journalChoices(choices, "category"));
  const accounts = $derived(journalChoices(choices, "account"));
  const shown = $derived(
    sortByDate(
      filterJournal(source, { group, category, account, query }),
      (row) => row.date,
      order,
    ),
  );
  const sums = $derived(journalSums(shown));
  const waiting = (id: JournalGroup) =>
    filterJournal(tasks, { group: id, category: "", account: "", query: "" }).length;
  const chips = $derived(
    journalGroups.map((g) => ({ ...g, count: isTask(g.id) ? waiting(g.id) : undefined })),
  );
  const entries = (n: number) => `${n} ${n === 1 ? "Eintrag" : "Einträge"}`;
  const count = $derived(
    group === "open"
      ? `${shown.length} ${shown.length === 1 ? "Bankumsatz" : "Bankumsätze"} ohne Zuordnung, aus allen Jahren`
      : group === "noproof"
        ? `${entries(shown.length)} ohne Beleg, aus allen Jahren`
        : [
            entries(shown.length),
            group !== "out" && group !== "other" ? `Einnahmen ${amountLabel(sums.income)}` : "",
            group !== "in" && group !== "other" ? `Ausgaben ${amountLabel(sums.expenses)}` : "",
            group === "other" ? "zählen nicht als Einnahme oder Ausgabe" : "",
          ]
            .filter(Boolean)
            .join(" · "),
  );
  const empty = $derived(
    source.length && (category || account || query.trim())
      ? { title: "Keine Treffer", text: "Ändere die Filter oder die Suche." }
      : group === "open"
        ? {
            title: "Alles zugeordnet",
            text: "Eindeutige Zahlungseingänge ordnet die App automatisch zu. Nur unklare Bankumsätze musst du selbst prüfen.",
          }
        : group === "noproof"
          ? {
              title: "Kein Beleg fehlt",
              text: "Zu jeder Einnahme und Ausgabe liegt ein Beleg vor.",
            }
          : rows.length
            ? { title: "Keine Treffer", text: "Ändere die Filter oder die Suche." }
            : {
                title: "Noch keine Einträge",
                text: "Hier erscheinen alle Zahlungen, Ausgaben, Einnahmen und Bankumsätze dieses Zeitraums.",
              },
  );

  let expenses = $state<Category[]>([]);
  let smallBusiness = $state(false);
  let taxBasis = $state("soll");
  let creatingIncome = $state(false);
  let cancelling = $state<Expense | null>(null);
  let expense = $state<Partial<Expense> | null>(null);
  let income = $state<Income | null>(null);
  // A bank booking that paid several invoices: the user picks the one to open.
  let split = $state<JournalEntry | null>(null);
  const side = (row: JournalEntry) => (row.direction === "incoming" ? "received" : "invoice");
  async function loadSetup() {
    const [cats, setup] = await Promise.all([API.ExpenseCategories(), API.TaxSetup()]);
    expenses = cats ?? [];
    smallBusiness = setup.smallBusiness;
    taxBasis = setup.taxBasis;
  }
  onMount(() => {
    void loadSetup().catch(() => {});
  });
  async function loadSince() {
    try {
      since = remember("journal:since", await API.JournalSince());
    } catch {
      // The current year stays available.
    }
  }
  $effect(() => {
    void revision;
    void loadSince();
  });

  /** Opens the form for a new income or expense; the page offers both next to its tabs. */
  export async function create(kind: "income" | "expense") {
    error = "";
    notice = "";
    try {
      await loadSetup();
      if (kind === "income") creatingIncome = true;
      else expense = {};
    } catch (cause) {
      error = serviceErrorMessage(cause, "Das Formular konnte nicht geöffnet werden.");
    }
  }

  async function open(row: JournalEntry) {
    error = "";
    notice = "";
    try {
      if (row.kind === "open" || row.kind === "treatment") onassign(row.bookingId);
      else if (row.kind === "payment" && (row.parts?.length ?? 0) > 1) split = row;
      else if (row.kind === "payment") onopen(side(row), row.refId);
      else if (row.kind === "expense")
        expense = ((await API.Expenses()) ?? []).find((x) => x.id === row.id) ?? null;
      else income = ((await API.Incomes()) ?? []).find((x) => x.id === row.id) ?? null;
    } catch (cause) {
      error = serviceErrorMessage(cause, "Der Eintrag konnte nicht geöffnet werden.");
    }
  }
  async function saved(message: string) {
    expense = null;
    income = null;
    creatingIncome = false;
    cancelling = null;
    notice = message;
    await Promise.all([load(), loadSince()]);
    await onchanged();
  }
</script>

<section aria-label="Journal" class="journal">
  <ChoiceChips label="Anzeigen" choices={chips} selected={group} onselect={(id) => (group = id)} />
  <div class="journal-filters">
    <select
      aria-label="Jahr"
      bind:value={year}
      disabled={task}
      title={task ? "Was noch zu erledigen ist, steht hier aus allen Jahren" : undefined}
    >
      {#each years as y (y)}<option value={y}>{y}</option>{/each}
    </select>
    <select
      aria-label="Monat"
      bind:value={month}
      disabled={task}
      title={task ? "Was noch zu erledigen ist, steht hier aus allen Jahren" : undefined}
    >
      <option value="">Ganzes Jahr</option>{#each months as m (m.id)}<option value={m.id}>
          {m.label}
        </option>{/each}
    </select>
    <select aria-label="Kategorie" bind:value={category}>
      <option value="">Alle Kategorien</option>{#each categories as c (c)}<option value={c}>
          {c}
        </option>{/each}
    </select>
    {#if accounts.length > 1}<select aria-label="Konto" bind:value={account}>
        <option value="">Alle Konten</option>{#each accounts as a (a)}<option value={a}>
            {shortAccount(a)}
          </option>{/each}
      </select>{/if}
  </div>
  <ListHeader {count} placeholder="Journal durchsuchen" bind:query sort={order} onsort={setOrder} />
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if notice}<p class="success" role="status">{notice}</p>{/if}
  {#if shown.length}
    <div class="invoice-rows">
      {#each shown.slice(0, limit) as row (row.key)}
        <EntryRow
          title={row.partner || row.number || "Bankumsatz"}
          subtitle={[
            row.number,
            row.kind === "open" ? hints[row.bookingId]?.note : "",
            row.text,
            accounts.length > 1 ? shortAccount(row.account) : "",
          ]
            .filter(Boolean)
            .join(" · ")}
          meta={dateLabel(row.date)}
          amount={money(row.amount, row.currency)}
          tooltip={row.kind === "open" ? "Bankumsatz prüfen und zuordnen" : "Eintrag öffnen"}
          onclick={() => void open(row)}
        >
          {#snippet status()}<PaymentStatus
              summary={journalState(row, hints[row.bookingId])}
            />{/snippet}
        </EntryRow>
      {/each}
    </div>
    {#if shown.length > limit}<button
        class="secondary journal-more"
        type="button"
        onclick={() => (limit += 200)}
      >
        Weitere Einträge zeigen
      </button>{/if}
  {:else if loaded}<div class="empty-state">
      <h2>{empty.title}</h2>
      <p>{empty.text}</p>
    </div>{/if}
</section>

{#if split}<FormDialog
    title="Auf {split.parts?.length} Rechnungen aufgeteilt"
    description={[
      dateLabel(split.date),
      money(split.amount, split.currency),
      shortAccount(split.account),
    ]
      .filter(Boolean)
      .join(" · ")}
    onclose={() => (split = null)}
  >
    <div class="row-list">
      {#each split.parts ?? [] as part (part.refId)}
        <div class="row">
          <div class="row-text">
            <strong>{part.number || "Rechnung"}</strong>
            <small>
              {[part.partner, money(part.amount, split.currency)].filter(Boolean).join(" · ")}
            </small>
          </div>
          <button
            type="button"
            class="secondary"
            onclick={async () => {
              const row = split!;
              split = null;
              // An open dialog blocks the way to another page.
              await tick();
              onopen(side(row), part.refId);
            }}
          >
            Öffnen
          </button>
        </div>
      {/each}
    </div>
    {#snippet footer()}
      <button class="secondary" type="button" onclick={() => (split = null)}>Schließen</button>
    {/snippet}
  </FormDialog>{/if}
{#if expense}<ExpenseDialog
    initial={expense}
    categories={expenses}
    {smallBusiness}
    onclose={() => (expense = null)}
    ondelete={expense.id && !expense.cancelledAt
      ? () => (cancelling = expense as Expense)
      : undefined}
    onsaved={(x) =>
      void saved(
        x.paidDate
          ? `Ausgabe gespeichert: ${x.supplier}.`
          : `Ausgabe gespeichert: ${x.supplier}. Sie steht unter „Ausgaben & Belege“, bis sie bezahlt ist.`,
      )}
    onopenfile={expense.id && (expense.attachmentName || expense.legacyId || expense.selfProof)
      ? () => void API.OpenExpenseAttachment(expense!.id!)
      : undefined}
  />{/if}
{#if cancelling}<ExpenseCancelDialog
    expense={cancelling}
    onclose={() => (cancelling = null)}
    oncancelled={() =>
      saved(
        cancelling?.bookingId
          ? "Beleg storniert. Der Bankumsatz steht wieder unter „Zuordnen“."
          : "Beleg storniert. Er bleibt unter „Ausgaben & Belege“ sichtbar.",
      )}
  />{/if}
{#if creatingIncome}<IncomeDialog
    categories={expenses}
    {smallBusiness}
    {taxBasis}
    onclose={() => (creatingIncome = false)}
    onsaved={async (x) => {
      await saved(`${fromSupplier(x.kind) ? "Erstattung" : "Einnahme"} gespeichert: ${x.partner}.`);
      // Its bank booking may already wait: the details offer it right away.
      try {
        if ((await API.BookingsForIncome(x.id))?.length) income = x;
      } catch {
        // Offered again whenever the income is opened.
      }
    }}
  />{/if}
{#if income}<IncomeDetails
    {income}
    onclose={() => (income = null)}
    onchanged={(message) => void saved(message)}
  />{/if}

<style>
  .journal {
    min-width: 0;
  }
  .success {
    margin: 0 0 12px;
    color: var(--theme-success-text);
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .journal-filters {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 12px;
  }
  .journal-filters select {
    min-width: 0;
    max-width: 168px;
  }
  .journal-more {
    margin: 12px auto 0;
    display: block;
  }
</style>
