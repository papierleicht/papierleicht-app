<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { isMail } from "../../lib/mailFile";
  import { paidLabels, yearsLabel } from "../../lib/expenses";
  import type { Category } from "../../../bindings/papierleicht.de/core/taxforms/models";
  import { onMount, onDestroy, tick } from "svelte";
  import { scrollPageToTop } from "../../lib/scrollPage";
  import { Dialogs, Events } from "@wailsio/runtime";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    ReceivedInvoice,
    ReceivedPreview,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import { paymentMoney } from "../../lib/paymentWorkflow";
  import InvoicePayments from "../payments/InvoicePayments.svelte";
  import PaymentStatus from "../payments/PaymentStatus.svelte";
  import type {
    Expense,
    PaymentOverview,
  } from "../../../bindings/papierleicht.de/core/store/models";
  import ReceivedAttachments from "./ReceivedAttachments.svelte";
  import ReceivedImportDialog from "./ReceivedImportDialog.svelte";
  import ReceivedManageDialog from "./ReceivedManageDialog.svelte";
  import Icon from "../../components/Icon.svelte";
  import PageHeader from "../../components/PageHeader.svelte";
  import ValidationReport from "../../components/ValidationReport.svelte";
  import ExpenseEditor from "../expenses/ExpenseEditor.svelte";
  import ReceivedTaxBlock from "../expenses/ReceivedTaxBlock.svelte";
  import {
    awaitsInputTaxDecision,
    decodeInvoiceFile,
    documentKindLabel,
    encodeInvoiceFile,
    inspectionLabel,
    isPlainPDF,
    originalOf,
    precedingLabel,
    receiptSubtitle,
  } from "../../lib/received";
  import { serviceErrorMessage } from "../../lib/errors";
  import Slot from "../../editions/Slot.svelte";
  import { cached, remember } from "../../lib/cache";
  import ActionTiles from "../../components/ActionTiles.svelte";
  import Tabs from "../../components/Tabs.svelte";
  import ListHeader from "../../components/ListHeader.svelte";
  import EntryRow from "../../components/EntryRow.svelte";
  import { amountLabel, dateLabel } from "../../lib/format";
  import ReceiptIcon from "@lucide/svelte/icons/receipt";
  import FileWarningIcon from "@lucide/svelte/icons/file-warning";
  import RefreshCwIcon from "@lucide/svelte/icons/refresh-cw";
  import ArchiveIcon from "@lucide/svelte/icons/archive";
  import ArchiveRestoreIcon from "@lucide/svelte/icons/archive-restore";
  import FileXIcon from "@lucide/svelte/icons/file-x";
  import TrashIcon from "@lucide/svelte/icons/trash";
  import MoreMenu, { type MoreMenuItem } from "../../components/MoreMenu.svelte";
  import { receiptQuestionDetail } from "../../lib/dashboard";
  import {
    addReceiptTile,
    isOpen,
    openTile,
    openTotals,
    type ActionTile,
  } from "../../lib/actionTiles";

  let {
    onbusychange,
    pickFile,
    back,
  }: {
    onbusychange: (busy: boolean) => void;
    pickFile: <T>(open: () => Promise<T>) => Promise<T | undefined>;
    /** Leads an opened receipt back to the edition's page it came from. */
    back?: () => void;
  } = $props();
  let disposed = false;
  onDestroy(() => {
    disposed = true;
    onbusychange(false);
  });

  let paymentOverview = $state<PaymentOverview | null>(
    cached<PaymentOverview>("payments:overview") ?? null,
  );
  async function refreshPayments() {
    paymentOverview = remember("payments:overview", await API.Payments());
  }
  let items: ReceivedInvoice[] = $state(cached<ReceivedInvoice[]>("received:list") ?? []);
  let selected: ReceivedInvoice | null = $state(null);
  // The expense captured for a PDF without invoice data shows in its place.
  let linked = $state<Expense | null>(null);
  let pending: { filename: string; encoded: string; preview: ReceivedPreview } | null =
    $state(null);
  let management: "misimport" | "delete" | null = $state(null);
  // The views of the page; the current one also holds the recorded expenses.
  type View = "active" | "archived" | "misimport";
  let tab = $state<View>("active");
  const statusLabels: Record<string, string> = {
    active: "Aktuelle Belege",
    archived: "Archiv",
    misimport: "Fehlimporte",
    imported: "Hinzugefügt",
    rechecked: "Neu geprüft",
  };
  let busy = $state(false),
    error = $state(""),
    message = $state(""),
    query = $state("");
  let input: HTMLInputElement;
  let editor = $state<ExpenseEditor>();
  // The status tiles narrow the list to receipts that need attention.
  let focus = $state<"" | "open" | "review">("");
  // The expenses warmed by the prefetch, so list and review count do not jump.
  type Recorded = { expenses: Expense[]; categories: Category[]; smallBusiness: boolean };
  let recorded = $state<Recorded>(
    cached<Recorded>("expenses:data") ?? { expenses: [], categories: [], smallBusiness: false },
  );
  // PDFs whose amounts were captured as an expense; the expense carries the date.
  const captured = $derived(
    new Map(
      recorded.expenses
        .filter((x) => x.receivedId && !x.cancelledAt)
        .map((x) => [x.receivedId!, x]),
    ),
  );
  async function refreshExpenses() {
    const [expenses, categories, setup] = await Promise.all([
      API.Expenses(),
      API.ExpenseCategories(),
      API.TaxSetup(),
    ]);
    recorded = remember("expenses:data", {
      expenses: expenses ?? [],
      categories: categories ?? [],
      smallBusiness: setup.smallBusiness,
    });
  }
  const categoryLabel = (id: string) => recorded.categories.find((c) => c.id === id)?.label ?? id;
  // Cancelled expenses stay for the record but leave the everyday list.
  let showCancelled = $state(false);
  const needsReview = (item: ReceivedInvoice) =>
    item.status !== "misimport" &&
    !captured.has(item.id) &&
    (!item.inspection.issueDate || awaitsInputTaxDecision(item.inspection));
  const incoming = $derived(
    (paymentOverview?.invoices ?? []).filter((b) => b.direction === "incoming" && !b.credit),
  );
  const openIds = $derived(new Set(incoming.filter(isOpen).map((b) => b.id)));
  // The same totals as the overview's tile; null until the payments are loaded.
  const payables = $derived(paymentOverview ? openTotals(incoming) : null);
  const reviewCount = $derived(items.filter(needsReview).length);
  // The received invoice that the open receipt corrects, if both are in the list.
  const original = $derived(selected ? originalOf(selected, items) : undefined);
  function toggleFocus(next: "open" | "review") {
    focus = focus === next ? "" : next;
    selected = null;
    tab = "active";
  }
  const misimports = $derived(items.filter((item) => item.status === "misimport").length);
  const tabs = $derived<{ id: View; label: string }[]>([
    { id: "active", label: "Belege" },
    { id: "archived", label: "Archiv" },
    // Rare: only offered while there are any, or while it is open.
    ...(misimports || tab === "misimport"
      ? [{ id: "misimport" as const, label: "Fehlimporte" }]
      : []),
  ]);
  const tiles = $derived<ActionTile[]>([
    {
      ...addReceiptTile(() => input.click()),
      primary: true,
      disabled: !!pending || !!management,
      // main.go accepts native file drops only on this element.
      attrs: {
        id: "received-file-drop",
        "data-file-drop-target": busy || pending || management ? undefined : "",
      },
    },
    {
      id: "expense",
      icon: ReceiptIcon,
      label: "Von Hand erfassen",
      hint: "Beleg auch später ergänzen",
      onclick: () => {
        error = "";
        editor?.create();
      },
    },
    {
      id: "review",
      status: true,
      icon: FileWarningIcon,
      alert: reviewCount > 0,
      pressed: focus === "review",
      disabled: !reviewCount && focus !== "review",
      label: reviewCount
        ? `${reviewCount} ${reviewCount === 1 ? "Rückfrage" : "Rückfragen"}`
        : "Keine Rückfragen",
      hint: reviewCount ? "Datum oder Steuerfrage" : "Nichts zu klären",
      title: reviewCount ? receiptQuestionDetail(recorded.smallBusiness) : undefined,
      onclick: () => toggleFocus("review"),
    },
    {
      ...openTile("out", payables, () => toggleFocus("open")),
      pressed: focus === "open",
      disabled: !payables?.count && focus !== "open",
    },
  ]);

  $effect(() => {
    const visibleMessage = message;
    if (!visibleMessage) return;
    const timer = window.setTimeout(() => {
      if (message === visibleMessage) message = "";
    }, 5000);
    return () => window.clearTimeout(timer);
  });

  const matches = (...parts: (string | undefined)[]) =>
    parts.join(" ").toLocaleLowerCase().includes(query.toLocaleLowerCase());
  const loose = $derived(
    focus || tab !== "active" ? [] : recorded.expenses.filter((x) => !x.receivedId),
  );
  const cancelledCount = $derived(loose.filter((x) => x.cancelledAt).length);
  // E-invoices and recorded expenses in one list, the newest first.
  type Row = { id: string; date: string; item?: ReceivedInvoice; expense?: Expense };
  const filtered = $derived<Row[]>(
    [
      ...items
        .filter(
          (item) =>
            (focus === "review"
              ? needsReview(item)
              : focus === "open"
                ? openIds.has(item.id)
                : (item.status || "active") === tab) &&
            matches(
              item.filename,
              item.inspection.invoiceNumber,
              item.inspection.sellerName,
              captured.get(item.id)?.supplier,
            ),
        )
        .map((item) => {
          const expense = captured.get(item.id);
          return {
            id: item.id,
            date: item.inspection.issueDate || expense?.date || item.importedAt.slice(0, 10),
            item,
            expense,
          };
        }),
      ...loose
        .filter(
          (x) =>
            (showCancelled || !x.cancelledAt) &&
            matches(x.supplier, x.note, categoryLabel(x.category), x.number, x.documentNumber),
        )
        .map((expense) => ({ id: `expense:${expense.id}`, date: expense.date, expense })),
    ].sort((a, b) => b.date.localeCompare(a.date)),
  );
  const expenseStatus = (x: Expense) =>
    x.cancelledAt
      ? { title: "Storniert", description: x.cancelReason }
      : x.paidDate
        ? {
            title: "Bezahlt",
            description:
              `${paidLabels[x.paidWith] ?? ""} am ${dateLabel(x.paidDate)}`.trim() +
              (x.paidWith === "bank" && !x.bookingId ? " · Bankumsatz nicht zugeordnet" : ""),
            paid: true,
          }
        : { title: "Offen", description: "noch nicht bezahlt" };
  async function perform(action: () => Promise<void>) {
    if (busy) return;
    busy = true;
    onbusychange(true);
    error = "";
    message = "";
    try {
      await action();
    } catch (e) {
      error = serviceErrorMessage(e, "Das hat leider nicht geklappt. Versuche es noch einmal.");
    } finally {
      busy = false;
      if (!disposed) onbusychange(false);
    }
  }
  // The first load runs outside perform(): going busy would disable the
  // controls and flash "Datei wird gelesen …" every time the page opens.
  let loaded = $state(cached("received:list") !== undefined);
  onMount(() => {
    void (async () => {
      try {
        items = remember("received:list", (await API.ListReceivedInvoices()) ?? []);
        await Promise.all([refreshPayments(), refreshExpenses()]);
      } catch (e) {
        error = serviceErrorMessage(e, "Das hat leider nicht geklappt. Versuche es noch einmal.");
      } finally {
        loaded = true;
      }
    })();
    return Events.On("received:file-drop", (event) => {
      if (busy || pending || management) return;
      const file = event.data as { filename: string; encoded: string; error: string };
      if (file.error) {
        error = file.error;
        message = "";
        return;
      }
      void perform(async () => {
        await prepare(decodeInvoiceFile(file.filename, file.encoded), file.encoded);
      });
    });
  });
  async function addFile(event: Event) {
    const element = event.currentTarget as HTMLInputElement;
    const file = element.files?.[0];
    element.value = "";
    if (!file) return;
    await perform(async () => {
      await prepare(file, await encodeInvoiceFile(file));
    });
  }
  // E-invoices are checked before they are added. Everything else becomes an
  // expense right away, with the file as its document.
  async function prepare(file: File, encoded: string) {
    if (isMail(file.name)) {
      // From an e-mail the app takes the attached invoice; without one the mail is the proof.
      const mail = await API.ReadMail(encoded);
      if (!mail.attachments?.some((a) => a.invoice)) return editor?.create(file);
      const invoice = await API.MailInvoice(encoded);
      encoded = invoice.encoded;
      file = decodeInvoiceFile(invoice.filename, encoded);
    }
    if (!/\.(pdf|xml)$/i.test(file.name)) return editor?.create(file);
    const preview = await API.PrepareReceivedInvoice(file.name, encoded);
    const document = { filename: file.name, encoded, preview };
    if (!preview.duplicate && isPlainPDF(file.name, preview.inspection) && file.size <= 10 << 20)
      editor?.create(file, () => {
        pending = document;
        void confirmImport();
      });
    else pending = document;
  }
  async function confirmImport() {
    if (!pending) return;
    const file = pending;
    await perform(async () => {
      const result = await API.ImportReceivedInvoice(file.filename, file.encoded);
      selected = result.invoice;
      tab = (selected.status || "active") as View;
      query = "";
      pending = null;
      items = (await API.ListReceivedInvoices()) ?? [];
      await refreshPayments();
      message = result.duplicate
        ? "Dieser Beleg ist schon gespeichert."
        : isPlainPDF(file.filename, file.preview.inspection)
          ? "Gespeichert. Die Beträge erfasst du, wann es dir passt."
          : "Original gespeichert. Das Prüfergebnis findest du unten.";
    });
  }
  function openExisting() {
    if (!pending?.preview.duplicate) return;
    selected = pending.preview.duplicate;
    tab = (selected.status || "active") as View;
    query = "";
    pending = null;
  }
  async function changeStatus(status: string, reason = "") {
    if (!selected) return;
    const id = selected.id;
    await perform(async () => {
      selected = await API.ChangeReceivedStatus(id, status, reason);
      items = items.map((item) => (item.id === id ? selected! : item));
      management = null;
      tab = status as View;
      await refreshPayments();
      message =
        status === "active"
          ? "Beleg wiederhergestellt."
          : status === "archived"
            ? "Beleg archiviert. Das Original bleibt erhalten."
            : "Fehlimport gekennzeichnet. Das Original bleibt erhalten.";
    });
  }
  async function confirmManagement(reason: string, filename: string, confirmed: boolean) {
    if (management === "misimport") {
      await changeStatus("misimport", reason);
      return;
    }
    if (!selected) return;
    const id = selected.id;
    await perform(async () => {
      await API.DeleteReceived(id, reason, filename, confirmed);
      items = items.filter((item) => item.id !== id);
      selected = null;
      management = null;
      await refreshPayments();
      message = "Beleg gelöscht. Das Änderungsprotokoll hält fest, dass es ihn gab.";
    });
  }
  async function recheck() {
    if (!selected) return;
    const item = selected;
    await perform(async () => {
      const inspection = await API.RecheckReceivedInvoice(item.id);
      selected = { ...item, inspection };
      items = items.map((row) => (row.id === item.id ? selected! : row));
      message = "Prüfung aktualisiert. Die Originaldatei bleibt unverändert.";
    });
  }
  async function saveOriginal() {
    if (!selected) return;
    const item = selected;
    await perform(async () => {
      const path = await pickFile(() =>
        Dialogs.SaveFile({ Title: "Original speichern", Filename: item.filename }),
      );
      if (!path) return;
      await API.SaveReceivedOriginal(item.id, path);
      message = "Originaldatei gespeichert.";
    });
  }
  // Less frequent receipt actions sit in one "Mehr" menu next to the main buttons.
  const moreItems = $derived.by((): MoreMenuItem[] => {
    if (!selected) return [];
    const item = selected;
    const manage = (action: "misimport" | "delete") => () => {
      error = "";
      management = action;
    };
    return [
      {
        id: "recheck",
        icon: RefreshCwIcon,
        label: "Erneut prüfen",
        hint: "Prüft die Rechnungsdaten neu. Die Datei bleibt unverändert.",
        onclick: recheck,
      },
      (item.status || "active") === "active"
        ? {
            id: "archive",
            icon: ArchiveIcon,
            label: "Archivieren",
            hint: "Nimmt den Beleg aus der Liste. Das Original bleibt erhalten.",
            onclick: () => changeStatus("archived"),
          }
        : {
            id: "restore",
            icon: ArchiveRestoreIcon,
            label: "Wiederherstellen",
            hint: "Holt den Beleg zurück in die Liste.",
            onclick: () => changeStatus("active"),
          },
      ...(item.status !== "misimport"
        ? [
            {
              id: "misimport",
              icon: FileXIcon,
              label: "Als Fehlimport kennzeichnen",
              hint: "Für doppelte oder falsche Dateien. Sie zählen dann nicht mehr mit.",
              onclick: manage("misimport"),
              disabled: !!item.locked,
            },
          ]
        : []),
      {
        id: "delete",
        icon: TrashIcon,
        danger: true,
        label: item.status === "misimport" ? "Endgültig löschen …" : "Löschen …",
        // A locked receipt says why instead of failing after the dialog.
        hint: item.locked
          ? `Festgeschrieben: ${item.locked}`
          : "Für Testdateien und Fehlimporte, die nicht aufbewahrt werden müssen.",
        onclick: manage("delete"),
        disabled: !!item.locked,
      },
    ];
  });
  export function showList() {
    selected = null;
    error = "";
  }
  /** Opens a receipt from elsewhere, e.g. an edition's page. */
  export function showReceived(item: ReceivedInvoice) {
    focus = "";
    query = "";
    tab = (item.status || "active") as View;
    open(item);
  }
  /**
   * Opens a recorded expense in its dialog. Opened from an edition's page
   * (back), closing the dialog leads back there: the dialog has no page of
   * its own to return from.
   */
  export async function showExpense(expense: Expense) {
    selected = null;
    focus = "";
    tab = "active";
    await tick();
    editor?.edit(expense, back);
  }
  function open(item: ReceivedInvoice) {
    selected = item;
    message = "";
    error = "";
    void tick().then(() => scrollPageToTop());
  }
</script>

<input
  bind:this={input}
  type="file"
  class="hidden-file"
  accept=".xml,.pdf,.eml,.jpg,.jpeg,.png,.heic,application/pdf,application/xml,text/xml,message/rfc822,image/*"
  onchange={addFile}
  disabled={busy}
/>
{#if selected}
  <!-- A receipt opens as its own page, like a customer or an invoice. -->
  <PageHeader
    back={back ? "Zurück" : "Alle Belege"}
    onback={() => {
      if (back) return back();
      selected = null;
      error = "";
    }}
    title={selected.inspection.sellerName || linked?.supplier || selected.filename}
    description="{selected.receiptNumber ? `${selected.receiptNumber} · ` : ''}{selected.inspection
      .invoiceNumber || 'Ohne Rechnungsnummer'} · {selected.filename} · {Math.ceil(
      selected.size / 1024,
    )} KB"
    badge={selected.status === "archived"
      ? "Archiviert"
      : selected.status === "misimport"
        ? "Fehlimport"
        : ""}
    disabled={busy}
  >
    {#snippet actions()}
      {#if selected!.kind === "pdf"}<button
          class="secondary"
          disabled={busy}
          onclick={() =>
            perform(async () => {
              await API.OpenReceivedPDF(selected!.id);
            })}
        >
          <Icon name="open" size={16} /> PDF öffnen
        </button>{/if}
      <button class="secondary" disabled={busy} onclick={saveOriginal}>
        <Icon name="download" size={16} /> Original speichern
      </button>
      <MoreMenu items={moreItems} disabled={busy} title="Weitere Aktionen für diesen Beleg" />
    {/snippet}
  </PageHeader>
  <section
    class="invoice-dashboard received-detail card-stack"
    aria-busy={busy}
    aria-label="Beleg und Prüfergebnis"
  >
    {#if error}<p class="received-error" role="alert">{error}</p>{/if}
    <p class="received-status" role="status">{busy ? "Wird verarbeitet …" : message}</p>
    <div class="sheet-card received-summary">
      <dl class="received-metadata">
        <div>
          <dt>Lieferant</dt>
          <dd>{selected.inspection.sellerName || linked?.supplier || "—"}</dd>
        </div>
        <div>
          <dt>Empfänger</dt>
          <dd>{selected.inspection.buyerName || "—"}</dd>
        </div>
        <div>
          <dt>Rechnungsdatum</dt>
          <dd>
            {selected.inspection.issueDate || linked?.date
              ? dateLabel(selected.inspection.issueDate || linked!.date)
              : "—"}
          </dd>
        </div>
        <div>
          <dt>Gesamtbetrag</dt>
          <dd>
            {selected.inspection.totals.gross || linked?.gross
              ? paymentMoney(
                  selected.inspection.totals.gross || linked!.gross,
                  selected.inspection.currency || "EUR",
                )
              : "—"}
          </dd>
        </div>
        {#if precedingLabel(selected.inspection)}
          <div>
            <dt>{documentKindLabel(selected.inspection) || "Bezug"} zu Rechnung</dt>
            <dd>
              {precedingLabel(selected.inspection)}
              {#if original}<button class="text" disabled={busy} onclick={() => open(original)}>
                  Rechnung öffnen
                </button>{/if}
            </dd>
          </div>
        {/if}
        {#if selected.inspection.totals.prepaid}
          <div>
            <dt>Bereits gezahlt (abgezogen)</dt>
            <dd>
              {paymentMoney(
                selected.inspection.totals.prepaid,
                selected.inspection.currency || "EUR",
              )}
            </dd>
          </div>
          <div>
            <dt>Zu zahlen</dt>
            <dd>
              {paymentMoney(selected.inspection.totals.due, selected.inspection.currency || "EUR")}
            </dd>
          </div>
        {/if}
      </dl>
      {#if selected.inspection.totals.prepaid}<p class="form-help">
          Diese Rechnung setzt bereits gezahlte Beträge ab. Der offene Betrag richtet sich nach dem
          Zahlbetrag.
        </p>{/if}
      {#if original && !selected.inspection.inputTax?.choice && !original.inspection.inputTax?.choice}<p
          class="form-help"
        >
          Eine <Term id="rechnungskorrektur">Berichtigung</Term> kann die Ursprungsrechnung ersetzen oder
          ergänzen. Ersetzt sie sie, steht deren Vorsteuer doppelt in der Übersicht. Prüfe, welche Rechnung
          gilt, und entscheide es unten oder in der Ursprungsrechnung.
        </p>{/if}
    </div>
    <ReceivedAttachments id={selected.id} {pickFile} />
    <ReceivedTaxBlock
      bind:linked
      item={selected}
      onexpense={() => {
        void refreshExpenses().catch(() => {});
      }}
      ondecision={(inspection) => {
        const id = selected!.id;
        selected = { ...selected!, inspection };
        items = items.map((row) => (row.id === id ? selected! : row));
      }}
    />
    <Slot
      name="expense.dialog.aside"
      props={{
        kind: "received",
        id: selected.id,
        supplier: selected.inspection.sellerName || linked?.supplier || "",
        amount: selected.inspection.totals.gross || linked?.gross || "",
        date: selected.inspection.issueDate || linked?.date || "",
        paidWith: linked?.paidWith ?? "",
      }}
    />
    <!-- Without an amount there is nothing to pay; its expense takes the payment. -->
    {#if selected.status !== "misimport" && selected.inspection.totals.gross}<InvoicePayments
        invoiceID={selected.id}
        direction="incoming"
        onchanged={refreshPayments}
        {onbusychange}
      />{/if}
    <div class="detail-list">
      <details>
        <summary>
          <span class="detail-title">Rechnungsprüfung</span><span
            class="detail-state"
            class:good={selected.inspection.validation.state === "valid"}
            class:bad={selected.inspection.validation.state !== "valid"}
          >
            {selected.inspection.validation.state === "valid"
              ? "Bestanden"
              : inspectionLabel(selected.inspection)}
          </span>
        </summary><ValidationReport
          result={selected.inspection.validation}
          received
          harmless={selected.inspection.inputTax?.allowed}
        />
        <p class="received-note">
          Geprüft werden die strukturierten Rechnungsdaten. PDF/A-Konformität, Signaturen und die
          Übereinstimmung mit dem sichtbaren PDF-Inhalt werden nicht geprüft. Kontrolliere Inhalt
          und Zahlungsempfänger bitte selbst.
        </p>
      </details>
      {#if selected.inspection.profile}<details>
          <summary>
            <span class="detail-title">Technisches Format</span><span class="detail-state">
              {selected.inspection.syntax.toUpperCase()}
            </span>
          </summary>
          <p class="received-profile">
            {selected.inspection.syntax.toUpperCase()} · {selected.inspection.profile}
          </p>
        </details>{/if}

      {#if selected.history?.length}<details>
          <summary>
            <span class="detail-title">Verlauf</span><span class="detail-state">
              {selected.history.length}
              {selected.history.length === 1 ? "Eintrag" : "Einträge"}
            </span>
          </summary>
          <ul class="received-history">
            {#each selected.history as event}<li>
                <strong>{statusLabels[event.action] || event.action}</strong> · {new Date(
                  event.at,
                ).toLocaleString("de-DE")}{#if event.reason}<p>{event.reason}</p>{/if}
              </li>{/each}
          </ul>
        </details>{/if}
    </div>
  </section>
{:else}
  <header class="topbar">
    <div>
      <h1>Ausgaben & Belege</h1>
    </div>
  </header>
  <section class="invoice-dashboard received-workspace" aria-busy={busy}>
    <ActionTiles {tiles} disabled={busy} />
    {#if error}<p class="received-error" role="alert">{error}</p>{/if}
    <p class="received-status" role="status">{busy ? "Datei wird gelesen …" : message}</p>
    <Tabs
      {tabs}
      active={tab}
      label="Belegansichten"
      disabled={busy}
      onchange={(next) => {
        tab = next;
        focus = "";
      }}
    />
    <ListHeader
      count="{filtered.length} {filtered.length === 1 ? 'Beleg' : 'Belege'}"
      placeholder="Belege suchen"
      bind:query
      filter={focus === "review"
        ? "Nur Belege mit Rückfrage"
        : focus === "open"
          ? "Nur offene Rechnungen"
          : ""}
      onclearfilter={() => (focus = "")}
    />
    {#if cancelledCount}<label class="cancelled-toggle">
        <input type="checkbox" bind:checked={showCancelled} /> Stornierte anzeigen ({cancelledCount})
      </label>{/if}
    {#if filtered.length}<div class="invoice-rows">
        {#each filtered as { id, date, item, expense } (id)}
          {#if item}
            {@const balance = paymentOverview?.invoices?.find(
              (b) => b.id === item.id && b.direction === "incoming",
            )}
            <EntryRow
              title={item.inspection.sellerName || expense?.supplier || item.filename}
              subtitle="{item.receiptNumber ? `${item.receiptNumber} · ` : ''}{receiptSubtitle(
                item,
              )}"
              meta={dateLabel(date)}
              amount={item.inspection.totals.gross
                ? paymentMoney(item.inspection.totals.gross, item.inspection.currency || "EUR")
                : expense
                  ? amountLabel(expense.gross)
                  : ""}
              tooltip="Beleg öffnen"
              disabled={busy}
              onclick={() => open(item)}
            >
              {#snippet status()}
                {#if balance}<PaymentStatus {balance} />{:else if expense}<PaymentStatus
                    summary={expenseStatus(expense)}
                  />{:else}<span></span>{/if}
              {/snippet}
            </EntryRow>
          {:else if expense}
            <EntryRow
              title={expense.supplier}
              subtitle="{expense.number ? `${expense.number} · ` : ''}{categoryLabel(
                expense.category,
              )}{expense.years ? ` · ${yearsLabel(expense.years)}` : ''}"
              meta={dateLabel(date)}
              amount={amountLabel(expense.gross)}
              tooltip="Ausgabe öffnen"
              disabled={busy}
              onclick={() => editor?.edit(expense)}
            >
              {#snippet status()}<PaymentStatus summary={expenseStatus(expense)} />{/snippet}
            </EntryRow>
          {/if}
        {/each}
      </div>{:else if loaded}<div class="empty-state">
        <h2>
          {query
            ? "Keine Treffer"
            : tab === "active"
              ? "Noch keine Belege"
              : "Keine Belege in dieser Ansicht"}
        </h2>
        <p>
          {query
            ? "Versuche es mit einem anderen Lieferanten, einer Rechnungsnummer oder einem Dateinamen."
            : tab === "active"
              ? "Lege eine E-Rechnung, ein PDF oder ein Foto auf „Prüfen & hinzufügen“ oder klicke darauf. Du siehst den Beleg zuerst. Gespeichert wird erst, wenn du bestätigst."
              : "Archivierte Belege und Fehlimporte erscheinen hier."}
        </p>
      </div>{/if}
  </section>
{/if}

<ExpenseEditor
  bind:this={editor}
  categories={recorded.categories}
  smallBusiness={recorded.smallBusiness}
  onsaved={async (text) => {
    error = "";
    message = text;
    await refreshExpenses().catch(() => {});
  }}
  onerror={(text) => (error = text)}
/>
{#if pending}<ReceivedImportDialog
    {...pending}
    {busy}
    {error}
    onclose={() => {
      pending = null;
      error = "";
    }}
    onconfirm={confirmImport}
    onexisting={openExisting}
  />{/if}
{#if management && selected}<ReceivedManageDialog
    invoice={selected}
    action={management}
    {busy}
    {error}
    onclose={() => {
      management = null;
      error = "";
    }}
    onconfirm={confirmManagement}
  />{/if}

<style>
  .cancelled-toggle {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 10px;
    font-size: 13px;
    color: var(--theme-muted);
  }
  .received-history {
    padding-left: 18px;
    font-size: 12px;
  }
  .received-history li {
    margin: 12px 0;
    overflow-wrap: anywhere;
  }
  .received-history p {
    margin: 4px 0;
  }
  .received-status:empty {
    display: none;
  }
  .received-workspace {
    padding: 0 0 24px;
  }
  .received-status {
    min-height: 1.4em;
    margin: 0 0 12px;
    color: var(--theme-muted);
  }
  .received-error {
    color: var(--theme-error-text);
  }
  .received-detail {
    min-width: 0;
    font-size: 13px;
  }
  .received-detail > :is(.received-status, .received-error) {
    margin: 0;
  }
  .received-summary {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }
  .received-summary :global(.form-help) {
    margin: 0;
  }
  h2 {
    margin: 0;
    font-size: 18px;
  }
  .received-profile {
    overflow-wrap: anywhere;
  }
  .received-metadata {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
    margin: 0;
  }
  .received-metadata > div {
    min-width: 0;
  }
  dt {
    color: var(--theme-muted);
    font-size: 12px;
    margin-bottom: 4px;
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .received-note {
    margin: 16px 0 0;
    font-size: 12px;
    color: var(--theme-muted);
    line-height: 1.5;
  }
</style>
