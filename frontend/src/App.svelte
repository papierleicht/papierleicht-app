<script lang="ts">
  import Term from "./components/Term.svelte";
  import { fromApp } from "./lib/fromApp";
  import CopyIcon from "@lucide/svelte/icons/copy";
  import { onMount, tick, untrack } from "svelte";
  import { fly } from "svelte/transition";
  import { Browser, Dialogs, Events } from "@wailsio/runtime";
  import * as API from "../bindings/papierleicht.de/core/service/invoiceservice";
  import * as WindowAPI from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/windowservice";
  import { createInvoiceActions } from "./lib/invoiceActions";
  import { createInvoicePreview } from "./lib/invoicePreview";
  import { announceUpdate, createUpdateMonitor } from "./lib/updateMonitor";
  import { scrollPageToTop } from "./lib/scrollPage";
  import { createBackTrail } from "./lib/backTrail";
  import { watchMouseBack } from "./lib/mouseBack";
  import type { SetupTaxProfile } from "./lib/onboarding";
  import type { TakenInvoice } from "./lib/setupInvoice";
  import PapierleichtLogo from "./components/PapierleichtLogo.svelte";
  import PlanLevel from "./components/PlanLevel.svelte";
  import AuditAlert from "./components/AuditAlert.svelte";
  import BackupAlert from "./components/BackupAlert.svelte";
  import * as UpdateAPI from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/updateservice";
  import StatisticsInvite from "./components/StatisticsInvite.svelte";
  import { RecordArea } from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/usageservice";
  import * as BackupAPI from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/backupservice";
  import type {
    DeletedInvoiceResult,
    RemainderTotal,
  } from "../bindings/papierleicht.de/core/service/models";
  import type {
    UpdateStatus,
    InstallLocation,
    VersionNotes,
  } from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/models";
  import * as AccountAPI from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/accountservice";
  import { setPlanStatus } from "./lib/plan";
  import { trialLaterNote } from "./lib/newsletter";
  import UpdateDialog from "./features/updates/UpdateDialog.svelte";
  import ReleaseNotesDialog from "./features/updates/ReleaseNotesDialog.svelte";
  import type {
    Bootstrap,
    Customer,
    ImportInspection,
    InvoiceDraft,
    InvoiceLine,
    InvoiceSummary,
    RecurringInvoice,
    InvoiceView,
    Product,
    PurchaseAssignment,
  } from "../bindings/papierleicht.de/core/model/models";
  import InvoiceSettingsDialog from "./features/invoices/InvoiceSettingsDialog.svelte";
  import PositionEditor from "./features/invoices/PositionEditor.svelte";
  import Icon from "./components/Icon.svelte";
  import FormDialog from "./components/FormDialog.svelte";
  import { resolveSettingsNavigation, type SettingsDecision } from "./lib/settingsNavigation";
  import InvoiceList from "./features/invoices/InvoiceList.svelte";
  import DocumentTabs from "./features/invoices/DocumentTabs.svelte";
  import ListHeader from "./components/ListHeader.svelte";
  import EntryRow from "./components/EntryRow.svelte";
  import ActionTiles from "./components/ActionTiles.svelte";
  import PageHeader from "./components/PageHeader.svelte";
  import FileCheckIcon from "@lucide/svelte/icons/file-check";
  import UserPlusIcon from "@lucide/svelte/icons/user-plus";
  import PackagePlusIcon from "@lucide/svelte/icons/package-plus";
  import {
    isOpen,
    newInvoiceTile,
    newQuoteTile,
    openTile,
    openTotals,
    type ActionTile,
  } from "./lib/actionTiles";
  import { prefetch } from "./lib/prefetch";
  import QuotesPage, { type QuoteEditor } from "./features/quotes/QuotesPage.svelte";
  import AcceptedQuotes from "./features/quotes/AcceptedQuotes.svelte";
  import InvoiceDocument from "./features/invoices/InvoiceDocument.svelte";
  import CompanySetup from "./features/settings/CompanySetup.svelte";
  import CustomerChooser from "./features/customers/CustomerChooser.svelte";
  import ReminderButton from "./features/reminders/ReminderButton.svelte";
  import InvoiceCompletion from "./features/invoices/InvoiceCompletion.svelte";
  import DeleteInvoiceDialog from "./features/invoices/DeleteInvoiceDialog.svelte";
  import MoveAppDialog from "./features/settings/MoveAppDialog.svelte";
  import { offerMoveAtStart } from "./lib/installLocation";
  import DeletedInvoicesDialog from "./features/invoices/DeletedInvoicesDialog.svelte";
  import RecurringDialog from "./features/recurring/RecurringDialog.svelte";
  import RecurringInvoices from "./features/recurring/RecurringInvoices.svelte";
  import { recurringRunMessage } from "./lib/recurring";
  import SettingsPage from "./features/settings/SettingsPage.svelte";
  import { auditView } from "./lib/audit";
  import { CloseView } from "../bindings/papierleicht.de/core/service/auditservice";
  import CustomerDialog from "./features/customers/CustomerDialog.svelte";
  import ProductDialog from "./features/products/ProductDialog.svelte";
  import XMLInspectionDialog from "./features/received/XMLInspectionDialog.svelte";
  import Dashboard from "./features/dashboard/Dashboard.svelte";
  import type {
    PaymentBalance,
    PaymentOverview,
  } from "../bindings/papierleicht.de/core/store/models";
  import PaymentStatus from "./features/payments/PaymentStatus.svelte";
  import BankingPage, { type BankView } from "./features/banking/BankingPage.svelte";
  import TaxesPage from "./features/finance/TaxesPage.svelte";
  import ShopsPage from "./features/shops/ShopsPage.svelte";
  import CommunityPage from "./features/community/CommunityPage.svelte";
  import MessagesSquareIcon from "@lucide/svelte/icons/messages-square";
  import FolderInputIcon from "@lucide/svelte/icons/folder-input";
  import MigrationPage from "./features/migration/MigrationPage.svelte";
  import { migration } from "./lib/migration-api";
  import { chatUnread, watchChatUnread } from "./lib/chatUnread";
  import { sectionVisible, setupSections } from "./lib/menuSections";
  import { shops } from "./lib/shops-api";
  import LandmarkIcon from "@lucide/svelte/icons/landmark";
  import WalletIcon from "@lucide/svelte/icons/wallet";
  import StoreIcon from "@lucide/svelte/icons/store";
  import ReceivedInvoices from "./features/received/ReceivedInvoices.svelte";
  import { encodeInvoiceFile } from "./lib/received";
  import { amountLabel, statusLabel, dateLabel } from "./lib/format";
  import { documentCount, usableAsTemplate } from "./lib/invoiceKind";
  import { invoiceBadge } from "./lib/paymentWorkflow";
  import {
    chooseTaxTreatment,
    companyTaxTreatment,
    documentLabel,
    invoiceTaxDefaults,
    initializePositionTaxes,
    supplyDateOptional,
  } from "./lib/tax";
  import {
    documentName,
    draftPurpose,
    groundLabel,
    notCancelled,
    type CorrectionPurpose,
  } from "./lib/correction";
  import CorrectionDialog from "./features/invoices/CorrectionDialog.svelte";
  import {
    clone,
    DEFAULT_PAYMENT_DAYS,
    newCustomer,
    newProduct,
    newLine,
    dueAfter,
    isBlankLine,
    invoiceFromTemplate,
    defaultProfile,
    fillElectronicAddress,
    earlierInvoices,
  } from "./lib/invoiceDraft";
  import { invoiceFormats } from "./lib/formats";
  import { errorDetail, serviceErrorMessage } from "./lib/errors";
  import { normalizeAppearance, resolveAppearance } from "./lib/appearance";
  import { waitForFileDialog } from "./lib/fileDialog";
  import { restoreLoss } from "./lib/backup";
  import * as EditionAPI from "../bindings/papierleicht.de/e-rechnung-studio/internal/app/editionservice";
  import Slot from "./editions/Slot.svelte";
  import { host } from "./editions/host.svelte";
  import {
    checkEditions,
    editionColors,
    editionPage,
    editionSection,
    isEditionSection,
    menuPage,
    pageParams,
    placeMenu,
    reopenInvoice,
    runningEditions,
    samePage,
    sectionEdition,
    type EditionDefinition,
    type EditionPageRef,
    type EditionSection,
    type Navigation,
    type RecordKind,
  } from "./lib/editions";

  // The editions the build includes (main.ts); the app itself has none.
  let { editions = [] }: { editions?: readonly EditionDefinition[] } = $props();

  type CoreSection =
    | "dashboard"
    | "invoices"
    | "received"
    | "shops"
    | "finance"
    | "taxes"
    | "customers"
    | "products"
    | "community"
    | "migration"
    | "settings";
  type Section = CoreSection | EditionSection;
  const navigation: { id: CoreSection; label: string }[] = [
    { id: "dashboard", label: "Übersicht" },
    { id: "invoices", label: "Kundenrechnungen" },
    { id: "shops", label: "Shop-Bestellungen" },
    { id: "received", label: "Ausgaben & Belege" },
    { id: "finance", label: "Konto & Finanzen" },
    { id: "taxes", label: "Steuern" },
    { id: "customers", label: "Kunden" },
    { id: "products", label: "Artikel" },
    { id: "community", label: "Chat & Markt" },
    { id: "migration", label: "Umzug & Altbestand" },
    { id: "settings", label: "Einstellungen" },
  ];
  const registered = untrack(() =>
    checkEditions(
      editions,
      navigation.map((item) => item.id),
    ),
  );
  // The program reports once at start which editions run. Without one, or
  // when the question fails, the app shows none.
  const editionsReady: Promise<void> = registered.length
    ? EditionAPI.Editions().then(
        (infos) => {
          host.editions = runningEditions(registered, infos);
        },
        () => {},
      )
    : Promise.resolve();
  // A running edition may bring its own palette; every color of the window
  // derives from it.
  $effect(() => {
    const colors = editionColors(host.editions);
    const root = document.documentElement.style;
    for (const [name, value] of Object.entries(colors)) root.setProperty(name, value);
    return () => {
      for (const name of Object.keys(colors)) root.removeProperty(name);
    };
  });
  // Without a connected shop or an explicit choice the shop area stays hidden.
  let shopConnected = $state(false);
  // A filled legacy archive keeps the move area in the menu.
  let hasLegacy = $state(false);
  let migrationSource = $state("");
  // The current section stays, so hiding it in the settings does not jump away.
  const menu = $derived(
    placeMenu(navigation, host.editions).filter(
      (item) =>
        item.id === section ||
        sectionVisible(item.id, data?.settings?.sections, { shopConnected, hasLegacy }),
    ),
  );
  type Page = {
    section: Section;
    invoiceStep: "overview" | "customer" | "document";
    customerId: string;
    /** The page of an edition the section shows. */
    extension?: EditionPageRef;
    /** The tab of "Konto & Finanzen" a record was opened from. */
    financeTab?: BankView;
    /** The open document the settings were opened from; they lead back to it. */
    document?: "invoice" | "quote";
  };
  let pageStack: Page[] = $state([]);
  let section: Section = $state("dashboard");
  let bankingSelected = $state("");
  let bankingConfiguring = $state(false);
  let extensionPage = $state<EditionPageRef | null>(null);
  // The page of a running edition the section shows.
  const editionView = $derived(
    isEditionSection(section) && extensionPage
      ? editionPage(host.editions, extensionPage.edition, extensionPage.page)
      : null,
  );
  /** A page that a record opened from it returns to. */
  const leadsBack = (page?: Page | null) =>
    !!page && !!(page.extension || page.financeTab || page.document);
  // An edition's page returns to where it was opened from, and a core page
  // opened from an edition's page returns there.
  const localBackPage = $derived.by(() => {
    const last = pageStack.at(-1);
    return last && (last.section === section || isEditionSection(section) || leadsBack(last))
      ? last
      : null;
  });
  let data: Bootstrap | null = $state(null);
  let draft: InvoiceDraft | null = $state(null);
  let unfinishedInvoice = $state(false);
  const isXRechnung = $derived.by(() => draft?.profile.startsWith("xrechnung-") ?? false);
  let view: InvoiceView | null = $state(null);
  let busy = $state(false),
    message = $state(""),
    error = $state("");
  let receivedBusy = $state(false);
  let paymentsBusy = $state(false);
  // Reminders sent from the top row and from the section below the invoice.
  let reminderSent = $state(0);
  let reminderSeen = $state(0);
  let shopsBusy = $state(false);
  let migrationBusy = $state(false);
  let shopToConnect = $state("");
  let paymentOverview = $state<PaymentOverview | null>(null);
  const navigationLocked = $derived(
    busy || receivedBusy || paymentsBusy || shopsBusy || migrationBusy,
  );
  // The first load has its own loading text; short operations must not flash a status box.
  let starting = $state(true);
  let showBusy = $state(false);
  $effect(() => {
    if (!navigationLocked || starting) {
      showBusy = false;
      return;
    }
    const timer = window.setTimeout(() => (showBusy = true), 400);
    return () => window.clearTimeout(timer);
  });
  let cancelFileDialog = $state<(() => void) | null>(null);
  async function pickFile<T>(open: () => Promise<T>): Promise<T | undefined> {
    const controller = new AbortController();
    const cancel = () => controller.abort();
    cancelFileDialog = cancel;
    try {
      return await waitForFileDialog(open, controller.signal);
    } finally {
      if (cancelFileDialog === cancel) cancelFileDialog = null;
    }
  }

  let editingCustomer: Customer | null = $state(null),
    editingProduct: Product | null = $state(null);
  let dialogDirty = $state(false);
  let repeating = $state<RecurringInvoice | null>(null);
  let inspection: ImportInspection | null = $state(null);
  let invoiceDocument: { editField: (field: string) => void } | undefined = $state();
  let pageSettingsOpen = $state(false),
    settingsFocusField = $state("");
  let invoiceQuery = $state(""),
    customerQuery = $state(""),
    productQuery = $state("");
  let invoiceTab = $state<"invoices" | "quotes" | "recurring">("invoices"),
    quoteDirty = $state(false),
    quoteStartNew = $state(false),
    invoiceFilterOpen = $state(false),
    customerFilterOpen = $state(false);
  // The open quote's step: its document view uses the same desk as an invoice.
  let quoteEditor = $state<QuoteEditor | null>(null);
  let receivedPage: ReceivedInvoices | undefined = $state();
  // Coming back to the open quote instead of the list.
  let quoteContinue = $state(false);
  // A quote opened from the accepted quotes above the invoices.
  let quoteOpenId = $state("");
  let quotesPage: { showList: () => void } | undefined = $state();
  let needsSetup = $state(false);
  // "Bei der Verbesserung helfen": count the opened area. The backend drops
  // it unless the user turned the setting on.
  $effect(() => {
    const area = section;
    untrack(() => {
      // The areas of editions are not counted.
      if (data && !needsSetup && !isEditionSection(area)) RecordArea(area).catch(() => {});
    });
  });
  let invoiceStep = $state<"overview" | "customer" | "document">("overview");
  const openQuote = $derived.by(() =>
    section === "invoices" && invoiceStep === "overview" && invoiceTab === "quotes"
      ? quoteEditor
      : null,
  );
  // Links into Konto & Finanzen open a view of it, e.g. the bookings to assign;
  // links to a tax form open that task under Steuern.
  let financeTab = $state<BankView>("overview");
  let financePeriod = $state("");
  let settingsTab = $state<
    "general" | "company" | "design" | "invoice" | "mail" | "audit" | "account"
  >("general");
  let sidebarOpen = $state(true),
    selectedCustomerId = $state("");
  let systemDark = $state(false);
  // macOS hides the traffic lights in full screen; the sidebar toggle then moves to the edge.
  let fullscreen = $state(false);
  let updateStatus = $state<UpdateStatus>({
    currentVersion: "1.0.0",
    updateAvailable: false,
  });
  let updaterOpening = $state(false);
  // Where the app runs; updates fail when it cannot replace itself there.
  let installLocation = $state<InstallLocation>({
    canUpdate: true,
    targetExists: false,
    suggestMove: false,
    shortcuts: false,
  });
  let moveAppOpen = $state(false);
  let updateDialogOpen = $state(false);
  // An automatic check found a new version; its window opens once nothing else is open.
  let updateDue = $state(false);
  // The version whose window opened by itself in this start. "Später" waits for the next start.
  let announcedVersion = "";
  // Release notes of the versions installed since the customer last saw them.
  let whatsNew = $state<VersionNotes[]>([]);
  // Whether the window after an update also offers the free month of Plus.
  let whatsNewTrial = $state(false);

  /** False without an answer in a few seconds: the news must not wait for the server. */
  async function trialStillOpen() {
    const ask = async () => {
      const [offer, status] = await Promise.all([AccountAPI.TrialOffer(), AccountAPI.Status()]);
      const plan = setPlanStatus(status);
      return offer.available && !plan.plusActive && !plan.supportActive && !status.codePending;
    };
    const timeout = new Promise<boolean>((resolve) => setTimeout(() => resolve(false), 4000));
    return Promise.race([ask().catch(() => false), timeout]);
  }
  let settingsSaving = $state(false),
    navigationPending = $state(false);
  let confirmation = $state<{
    title: string;
    message: string;
    actions: string[];
    resolve: (answer: string) => void;
  } | null>(null);
  function ask(title: string, message: string, actions: string[]): Promise<string> {
    if (confirmation) return Promise.resolve("Abbrechen");
    return new Promise((resolve) => {
      confirmation = { title, message, actions, resolve };
    });
  }
  function answerConfirmation(answer: string) {
    const pending = confirmation;
    confirmation = null;
    pending?.resolve(answer);
  }
  async function leaveSettings(proceed: () => void) {
    if (busy || navigationPending) return;
    navigationPending = true;
    try {
      if (!settingsChanged()) {
        proceed();
        return;
      }
      const answer = await ask(
        "Ungespeicherte Änderungen",
        "Möchtest du die geänderten Einstellungen speichern, bevor du die Seite verlässt?",
        ["Verwerfen", "Speichern"],
      );
      const decision: SettingsDecision =
        answer === "Speichern" ? "save" : answer === "Verwerfen" ? "discard" : "cancel";
      await resolveSettingsNavigation(decision, {
        save: saveCompany,
        discard: restoreSettings,
        navigate: proceed,
      });
    } finally {
      navigationPending = false;
    }
  }
  const nativeMac = /Mac/.test(navigator.platform);
  const nativeWindows = /Win/.test(navigator.platform);
  const selectedCustomer = $derived.by(() =>
    data?.customers?.find((c) => c.id === selectedCustomerId),
  );
  const customerInvoices = $derived.by(() =>
    (data?.invoices ?? []).filter((i) => i.customerId === selectedCustomerId),
  );
  function toggleSidebar() {
    sidebarOpen = !sidebarOpen;
    try {
      localStorage.setItem("e-rechnung-studio-sidebar-open", String(sidebarOpen));
    } catch {}
  }
  async function openPapierleichtWebsite() {
    try {
      await Browser.OpenURL(fromApp("https://papierleicht.de", "menue"));
    } catch {
      error = "Die Website ließ sich nicht öffnen: https://papierleicht.de";
    }
  }
  let monitor: ReturnType<typeof createUpdateMonitor> | undefined;
  /** The check the user starts in the settings; the sidebar follows the result. */
  async function checkForUpdates(): Promise<UpdateStatus> {
    if (monitor) return monitor.checkNow();
    const status = await UpdateAPI.Check();
    updateStatus = status;
    return status;
  }
  async function openUpdater() {
    if (updaterOpening) return;
    // The update would fail here; offer to move the app first.
    if (!installLocation.canUpdate) {
      moveAppOpen = true;
      return;
    }
    updaterOpening = true;
    try {
      // The dialog shows the notes of the available version; ask again so
      // they are current.
      updateStatus = await UpdateAPI.Check();
      if (updateStatus.updateAvailable) updateDialogOpen = true;
      else error = "Es gibt gerade kein Update. Du hast die neueste Version.";
    } catch {
      error = "Die Suche nach dem Update ist gescheitert. Prüfe die Internetverbindung.";
    } finally {
      updaterOpening = false;
    }
  }
  /** Opens the update window by itself, but never over another window, the setup or running work. */
  function showDueUpdate() {
    if (!updateDue || !data || needsSetup || starting || busy) return;
    if (updateDialogOpen || whatsNew.length || moveAppOpen || confirmation) return;
    // Windows of the pages themselves (a customer, a payment …) stay in front.
    if (document.querySelector("dialog[open]")) return;
    updateDue = false;
    if (!announceUpdate(updateStatus, announcedVersion, installLocation.canUpdate)) return;
    announcedVersion = updateStatus.availableVersion ?? "";
    updateDialogOpen = true;
  }
  // Retry as soon as one of the app's own windows closes.
  $effect(() => {
    if (
      updateDue &&
      !updateDialogOpen &&
      !whatsNew.length &&
      !moveAppOpen &&
      !confirmation &&
      !busy
    )
      showDueUpdate();
  });
  function currentPage(): Page {
    const page: Page = { section, invoiceStep, customerId: selectedCustomerId };
    if (isEditionSection(section) && extensionPage) page.extension = extensionPage;
    return page;
  }
  function pushPage() {
    const page = currentPage();
    // Pages of editions stay, so the way back leads to them.
    const localStack = pageStack.filter((item) => item.section === section || leadsBack(item));
    const last = localStack.at(-1);
    if (
      last?.section === page.section &&
      last.invoiceStep === page.invoiceStep &&
      last.customerId === page.customerId &&
      samePage(last.extension, page.extension)
    )
      return;
    pageStack = [...localStack, page];
  }
  function showPage(page: Page) {
    section = page.section;
    invoiceStep = page.invoiceStep;
    selectedCustomerId = page.customerId;
    extensionPage = page.extension ?? null;
    if (page.financeTab) financeTab = page.financeTab;
    if (page.document === "quote") quoteContinue = true;
    message = "";
    tick().then(() => scrollPageToTop());
  }
  async function goBack(): Promise<boolean> {
    if (navigationLocked || navigationPending || confirmation || !localBackPage) return false;
    const previous = localBackPage;
    let done = false;
    const proceed = () => {
      pageStack = pageStack.slice(0, pageStack.lastIndexOf(previous));
      trail.returnTo(previous);
      showPage(previous);
      done = true;
    };
    if (section === "settings") await leaveSettings(proceed);
    else proceed();
    return done;
  }
  const trail = createBackTrail<Page & { draftId?: string }>();
  $effect(() => {
    const page = { ...currentPage(), draftId: draft?.id };
    untrack(() => {
      if (data && !needsSetup) trail.visit(page);
    });
  });
  /** The back button of the mouse on a page without its own way back. */
  async function leaveByMouse() {
    if (!data || needsSetup || navigationLocked || navigationPending || confirmation) return;
    if (isEditionSection(section) && localBackPage) {
      await goBack();
      return;
    }
    const previous = trail.peek();
    if (!previous) return;
    const proceed = () => {
      // The invoice left in the editor may be another one by now.
      const held = previous.invoiceStep === "overview" || draft?.id === previous.draftId;
      const page: Page = held && draft ? previous : { ...previous, invoiceStep: "overview" };
      trail.returnTo(page);
      navigateTo(page.section, page);
    };
    if (section === "settings") await leaveSettings(proceed);
    else proceed();
  }
  /** The way back from every invoice page: the list of invoices, not of quotes. */
  async function showInvoiceList() {
    invoiceTab = "invoices";
    await navigate("invoices");
    void runRecurringInvoices();
  }
  /** Creates the drafts that are due. It runs beside the user's work, so it never blocks it. */
  async function runRecurringInvoices() {
    if (!data || $auditView.open) return;
    try {
      const result = await API.RunRecurringInvoices();
      if (result.created) {
        await refreshApplicationLists();
        message = recurringRunMessage(result.created);
      }
      if (result.failed?.length) error = `Kein neuer Entwurf für ${result.failed.join("; ")}`;
    } catch (e) {
      error = serviceErrorMessage(e, "Die Dauerrechnungen ließen sich nicht prüfen.");
    }
  }
  async function navigate(next: Section, financeView: BankView = "overview") {
    if (navigationLocked || navigationPending || confirmation) return;
    financeTab = financeView;
    if (
      next === section &&
      !isEditionSection(next) &&
      (next !== "invoices" || invoiceStep === "overview")
    ) {
      // An open quote returns to the list just like an open invoice.
      if (next === "invoices") quotesPage?.showList();
      if (next === "customers") selectedCustomerId = "";
      if (next === "received") receivedPage?.showList();
      return;
    }
    if (section === "settings") {
      await leaveSettings(() => navigateTo(next));
      return;
    }
    if (next === "settings") showSettings();
    else navigateTo(next);
  }
  /** The settings lead back to the invoice or quote they were opened from. */
  function showSettings() {
    const document = openQuote
      ? "quote"
      : section === "invoices" && invoiceStep !== "overview" && draft
        ? "invoice"
        : undefined;
    if (!document) return navigateTo("settings");
    const page = currentPage();
    pushPage();
    pageStack = [...pageStack.slice(0, -1), { ...page, document }];
    showPage({ ...page, section: "settings" });
  }
  /** The account page in the settings, where the next tier is unlocked. */
  async function openAccount(tab: "account" | "audit" = "account") {
    settingsTab = tab;
    await navigate("settings");
  }
  function navigateTo(next: Section, page?: Page) {
    pageStack = [];
    if (section === "finance" && next !== "finance") {
      bankingSelected = "";
      bankingConfiguring = false;
    }
    if (page) return showPage(page);
    showPage({
      section: next,
      invoiceStep: next === "invoices" ? "overview" : invoiceStep,
      customerId: next === "customers" ? "" : selectedCustomerId,
      extension: menuPage(next) ?? undefined,
    });
  }
  // The navigation of editions (lib/editions.ts). A jump behaves like a click
  // in the menu, and an open dialog blocks it as it blocks the menu.
  async function leaveForEdition(): Promise<boolean> {
    if (
      !data ||
      navigationLocked ||
      navigationPending ||
      confirmation ||
      document.querySelector("dialog[open]")
    )
      return false;
    if (section !== "settings") return true;
    let left = false;
    await leaveSettings(() => (left = true));
    return left;
  }
  async function openRecord(kind: RecordKind, id: string): Promise<boolean> {
    if (!(await leaveForEdition())) return false;
    // A record opened from an edition's page leads back there.
    const origin = currentPage();
    const back = origin.extension ? [origin] : [];
    const missing = (text: string) => {
      error = text;
      return false;
    };
    try {
      if (kind === "invoice" || kind === "customer") {
        // The record may come from an action of a module: the lists follow first.
        await refreshApplicationLists();
        if (kind === "invoice") {
          const item = data?.invoices?.find((invoice) => invoice.id === id);
          if (!item) return missing("Diese Rechnung gibt es nicht oder nicht mehr.");
          // An action of the edition's module may have changed it since the editor read it.
          await openInvoice(item, true);
          return section === "invoices" && draft?.id === id;
        }
        if (!data?.customers?.some((customer) => customer.id === id))
          return missing("Diesen Kunden gibt es nicht oder nicht mehr.");
        navigateTo("customers");
        pageStack = back;
        selectedCustomerId = id;
        return true;
      }
      if (kind === "received") {
        const item = ((await API.ListReceivedInvoices()) ?? []).find((x) => x.id === id);
        if (!item) return missing("Diesen Beleg gibt es nicht oder nicht mehr.");
        navigateTo("received");
        pageStack = back;
        await tick();
        receivedPage?.showReceived(item);
        return true;
      }
      const expense = ((await API.Expenses()) ?? []).find((x) => x.id === id);
      if (!expense) return missing("Diese Ausgabe gibt es nicht oder nicht mehr.");
      navigateTo("received");
      pageStack = back;
      await tick();
      await receivedPage?.showExpense(expense);
      return true;
    } catch (cause) {
      return missing(
        serviceErrorMessage(cause, "Das hat leider nicht geklappt. Versuche es noch einmal."),
      );
    }
  }
  async function openEditionPage(
    edition: string,
    page: string,
    params?: Record<string, string | number | boolean>,
  ): Promise<boolean> {
    if (!editionPage(host.editions, edition, page) || !(await leaveForEdition())) return false;
    pushPage();
    showPage({
      // Pages of the same edition keep its entry in the menu marked.
      section: sectionEdition(section) === edition ? section : editionSection(edition, page),
      invoiceStep,
      customerId: selectedCustomerId,
      extension: { edition, page, params: pageParams(params) },
    });
    return true;
  }
  host.navigation = {
    open: openRecord,
    openPage: openEditionPage,
    back: goBack,
    refresh: async () => {
      await run(refreshApplicationLists);
    },
  } satisfies Navigation;
  async function confirmAction(title: string, message: string, action: string) {
    const result = await ask(title, message, [action]);
    return result === action;
  }
  function confirmDiscard(message: string) {
    return confirmAction("Ungespeicherte Änderungen", message, "Verwerfen");
  }
  async function startCustomerInvoice(customer: Customer) {
    if (await createInvoice()) {
      chooseInvoiceCustomer(customer);
    }
  }
  let draftBaseline = $state("");
  let companyBaseline = $state("");
  let settingsBaseline = $state("");
  // Sections of the settings page that save themselves but share its button.
  let pendingSaves = $state<Record<string, () => Promise<void>>>({});
  let previewPending = $state(false),
    errorDetails = $state("");
  let activeOperations = 0;
  let unsaved = $derived(hasUnsavedChanges());

  $effect(() => {
    WindowAPI.SetUnsavedChanges(unsaved || quoteDirty).catch(() => {});
  });

  $effect(() => {
    const appearance = normalizeAppearance(data?.settings.appearance);
    const resolved = resolveAppearance(appearance, systemDark);
    document.documentElement.dataset.theme = resolved;
    document.documentElement.style.colorScheme = resolved;
  });

  // Status messages stay long enough to be read and then clear themselves.
  $effect(() => {
    const visibleMessage = message;
    if (!visibleMessage) return;
    const timer = window.setTimeout(() => {
      if (message === visibleMessage) message = "";
    }, 5000);
    return () => window.clearTimeout(timer);
  });

  async function resolveField(field: string) {
    if (field === "lines") {
      editLines(0);
      return;
    }
    const lineMatch = /^lines\.(\d+)/.exec(field);
    if (lineMatch) {
      editLines(Number(lineMatch[1]));
      return;
    }
    if (field.startsWith("company.")) {
      settingsTab = [
        "company.invoiceTaxPreset",
        "company.defaultTaxTreatment",
        "company.exemptionReason",
      ].includes(field)
        ? "invoice"
        : /^company\.(logo|design)/.test(field)
          ? "design"
          : "company";
      showSettings();
    } else {
      section = "invoices";
    }
    if (!field.startsWith("company.")) invoiceStep = "document";
    await tick();
    if (
      [
        "taxTreatment",
        "taxExemptionReason",
        "paymentMeansCode",
        "profile",
        "businessProcess",
        "deliveryCity",
        "deliveryPostcode",
        "customer.endpoint",
        "customer.endpointScheme",
      ].includes(field) ||
      field.startsWith("adjustments")
    ) {
      settingsFocusField = field;
      pageSettingsOpen = true;
    }
    await tick();
    const element = Array.from(document.querySelectorAll<HTMLElement>("[data-field]")).find(
      (el) => el.dataset.field === field,
    );
    if (!pageSettingsOpen && !field.startsWith("company.")) {
      invoiceDocument?.editField(field);
      return;
    }
    if (element && !pageSettingsOpen) {
      element.closest("details")?.setAttribute("open", "");
      element.scrollIntoView({ behavior: "smooth", block: "center" });
      element.focus({ preventScroll: true });
    }
  }
  $effect(() => {
    const fields = new Set((view?.validation.issues ?? []).map((i) => i.field));
    const currentSection = section;
    tick().then(() => {
      if (section !== currentSection) return;
      document.querySelectorAll<HTMLElement>("[data-field]").forEach((el) => {
        if (fields.has(el.dataset.field)) el.setAttribute("aria-invalid", "true");
        else el.removeAttribute("aria-invalid");
      });
    });
  });

  let prospectiveCustomer: Customer = $state(newCustomer());
  function showCustomerStep() {
    pushPage();
    invoiceStep = "customer";
    tick().then(() => scrollPageToTop());
  }
  async function completeSetup(choices: {
    shop: string;
    migration: string;
    taxProfile: SetupTaxProfile;
    statistics: { improvement: boolean };
    invoice: TakenInvoice | null;
  }) {
    if (!data) return;
    const saved = await run(() => API.CompleteSetup(clone(data!.company)));
    if (saved) {
      data.company = saved;
      // The tax answers of the setup become the tax profile under "Steuern".
      await run(async () =>
        API.SaveFinanceSettings({ ...(await API.FinanceSettings()), ...choices.taxProfile }),
      );
      const invoice = await takeSetupInvoice(choices.invoice);
      // Later steps clear it, but it has to be read.
      const invoiceProblem = choices.invoice && !invoice ? error : "";
      // The shop answer of the setup decides whether the shop area shows.
      const sections = setupSections(
        data.settings.sections,
        choices.shop,
        choices.migration || (hasLegacy ? "andere" : ""),
      );
      const settings = await run(() =>
        API.SaveAppSettings({
          ...clone(data!.settings),
          sections,
          improvementStatistics: choices.statistics.improvement,
          statisticsAsked: true,
        }),
      );
      if (settings) data.settings = settings;
      rememberSettings();
      needsSetup = false;
      if (invoiceProblem) error = `Deine Rechnung wurde nicht übernommen. ${invoiceProblem}`;
      if (choices.migration) {
        // Moving comes first: the old data decide what the first invoice looks like.
        migrationSource = choices.migration;
        navigateTo("migration");
        message = choices.shop
          ? "Dein Unternehmen ist eingerichtet. Übernimm jetzt deine Daten; den Shop verbindest du danach unter Shop-Bestellungen."
          : "Dein Unternehmen ist eingerichtet. Übernimm jetzt deine Daten.";
        return;
      }
      if (choices.shop) {
        // The shop chosen in the setup opens its connection right away.
        shopToConnect = choices.shop;
        navigateTo("shops");
        message = "Dein Unternehmen ist eingerichtet. Verbinde jetzt deinen Shop.";
        return;
      }
      createInvoice(true);
      message = invoice?.next
        ? `Dein Unternehmen ist eingerichtet. Deine nächste Rechnung bekommt die Nummer ${invoice.next}.`
        : "Dein Unternehmen ist eingerichtet. Wähle jetzt deinen ersten Kunden.";
    }
  }
  /** Archives the invoice the setup started from and continues from it. */
  async function takeSetupInvoice(taken: TakenInvoice | null) {
    if (!taken) return undefined;
    const { path, customer, number } = taken;
    const invoice = await run(() => migration.takeSetupInvoice(path, { customer, number }));
    // Even a part of it shows in the lists.
    await refreshApplicationLists().catch(() => undefined);
    hasLegacy = (await migration.overview().catch(() => ({ total: 0 }))).total > 0;
    return invoice;
  }
  function chooseInvoiceCustomer(customer: Customer) {
    if (!draft) return;
    unfinishedInvoice = false;
    let leitwegNotice = false;
    const first = !draft.customer.name;
    draft.customer = clone(customer);
    draft.customerId = customer.id;
    draft.buyerReference = customer.buyerReference;
    draft.dueDate = dueAfter(draft.issueDate, customer.paymentTermDays ?? undefined);
    const defaults = customer.invoiceSettings;
    draft.profile = defaults?.profile || defaultProfile(customer);
    if (!defaults?.profile && draft.profile !== "facturx-en16931") {
      fillElectronicAddress(draft.customer);
      leitwegNotice = true;
    }
    draft.syntax = invoiceFormats.find((f) => f.id === draft!.profile)?.syntax || "cii";
    // A change of customer keeps the kind. Earlier versions stored a credit note as
    // the customer's default; that one is ignored.
    if (data) {
      Object.assign(draft, invoiceTaxDefaults(data.company, defaults));
      if (draft.taxTreatment === "mixed")
        initializePositionTaxes(draft, data.company.smallBusiness ? "small-business" : "standard");
    }
    // The first customer decides the format and may decide the tax.
    if (first) draft.deliveryDate = supplyDateOptional(draft) ? "" : draft.issueDate;
    draft.businessProcess = defaults?.businessProcess || "";
    draft.paymentMeansCode = defaults?.paymentMeansCode || "";
    draft.disablePaymentQR = defaults?.disablePaymentQR ?? false;
    draft.hidePaymentQRDetails = defaults?.hidePaymentQRDetails ?? false;
    pushPage();
    invoiceStep = "document";
    prospectiveCustomer = newCustomer();
    schedulePreview();
    if (leitwegNotice)
      message =
        "Leitweg-ID erkannt: XRechnung ist vorgewählt. Du kannst das in den Rechnungseinstellungen ändern.";
    tick().then(() =>
      document.getElementById("invoice-editor-start")?.scrollIntoView({ block: "start" }),
    );
  }
  async function createInvoiceCustomer(save: boolean) {
    if (!draft || busy) return;
    const customer = clone(prospectiveCustomer);
    customer.name = customer.name.trim();
    customer.address.country = customer.address.country.trim().toUpperCase();
    if (save) {
      const saved = await run(() => API.SaveCustomer(customer));
      if (!saved) return;
      if (data) (data.customers ??= []).push(saved);
      chooseInvoiceCustomer(saved);
    } else {
      chooseInvoiceCustomer(customer);
    }
  }

  onMount(() => {
    watchChatUnread();
    const stopMouseBack = watchMouseBack(() => void leaveByMouse());
    void migration.overview().then(
      (overview) => (hasLegacy = overview.total > 0),
      () => undefined,
    );
    void shops.overview().then(
      (overview) => (shopConnected = (overview.connections?.length ?? 0) > 0),
      () => undefined,
    );
    document.documentElement.dataset.platform = nativeWindows
      ? "windows"
      : nativeMac
        ? "macos"
        : "other";
    const colorScheme = window.matchMedia("(prefers-color-scheme: dark)");
    const syncSystemAppearance = () => (systemDark = colorScheme.matches);
    syncSystemAppearance();
    colorScheme.addEventListener("change", syncSystemAppearance);
    // The window reports it: on a Mac with a notch a full-screen window is lower than the screen.
    const stopFullscreen = Events.On("window:fullscreen", (event) => {
      fullscreen = (Array.isArray(event.data) ? event.data[0] : event.data) === true;
    });
    try {
      sidebarOpen = localStorage.getItem("e-rechnung-studio-sidebar-open") !== "false";
    } catch {}
    void load().finally(() => (starting = false));
    let disposed = false;
    const poll = () => {
      void monitor?.tick();
      showDueUpdate();
    };
    // Give startup and settings loading time before the first network request.
    const startup = window.setTimeout(poll, 30_000);
    const timer = window.setInterval(poll, 60_000);
    // A window left open over several days still gets its due recurring drafts.
    const recurringTimer = window.setInterval(() => void runRecurringInvoices(), 3_600_000);
    window.addEventListener("online", poll);
    void UpdateAPI.Location()
      .then((location) => {
        if (disposed) return;
        installLocation = location;
        if (offerMoveAtStart(location)) moveAppOpen = true;
      })
      .catch(() => {});
    void UpdateAPI.Status()
      .then((status) => {
        if (disposed) return;
        updateStatus = status;
        void UpdateAPI.WhatsNew()
          .then(async (notes) => {
            if (!notes?.length) return;
            const trial = await trialStillOpen();
            if (disposed) return;
            whatsNewTrial = trial;
            whatsNew = notes;
          })
          .catch(() => {});
        monitor = createUpdateMonitor({
          currentVersion: status.currentVersion,
          enabled: () => Boolean(settingsBaseline && JSON.parse(settingsBaseline).automaticUpdates),
          online: () => navigator.onLine,
          now: () => Date.now(),
          storage: {
            getItem: (key) => localStorage.getItem(key),
            setItem: (key, value) => localStorage.setItem(key, value),
          },
          check: () => UpdateAPI.Check(),
          publish: (status) => {
            updateStatus = status;
          },
          announce: (status) => {
            if (announceUpdate(status, announcedVersion, installLocation.canUpdate)) {
              updateDue = true;
              showDueUpdate();
            }
          },
        });
      })
      .catch(() => {});
    return () => {
      disposed = true;
      preview.cancel();
      monitor?.stop();
      window.clearTimeout(startup);
      window.clearInterval(timer);
      window.clearInterval(recurringTimer);
      window.removeEventListener("online", poll);
      colorScheme.removeEventListener("change", syncSystemAppearance);
      stopFullscreen();
      stopMouseBack();
    };
  });
  // Foreground service calls share one busy/error state; confirmation dialogs do not.
  async function run<T>(op: () => Promise<T>): Promise<T | undefined> {
    activeOperations++;
    busy = true;
    error = "";
    errorDetails = "";
    try {
      return await op();
    } catch (e) {
      const detail = errorDetail(e);
      error = serviceErrorMessage(e, "Das hat leider nicht geklappt. Versuche es noch einmal.");
      errorDetails = detail === error ? "" : detail;
    } finally {
      activeOperations--;
      busy = activeOperations > 0;
    }
  }
  function rememberDraft() {
    preview.cancel();
    draftBaseline = draft ? JSON.stringify(draft) : "";
  }
  let statisticsAnswering = $state(false);
  /** The one-time question on the dashboard after the update that brought
      the statistics; the setup asks new installations itself. */
  async function answerStatistics(helping: boolean) {
    if (!data || statisticsAnswering) return;
    statisticsAnswering = true;
    try {
      const settings = await run(() =>
        API.SaveAppSettings({
          ...clone(data!.settings),
          improvementStatistics: helping,
          statisticsAsked: true,
        }),
      );
      if (settings) {
        data.settings = settings;
        rememberSettings();
        message = helping
          ? "Danke! Du kannst das jederzeit unter Einstellungen → Statistik ändern."
          : "In Ordnung. Du kannst es jederzeit unter Einstellungen → Statistik ändern.";
      }
    } finally {
      statisticsAnswering = false;
    }
  }
  function rememberSettings() {
    companyBaseline = data ? JSON.stringify(data.company) : "";
    settingsBaseline = data ? JSON.stringify(data.settings) : "";
  }
  // Called from effects of the sections, so it must not subscribe them to the list.
  function setPendingSave(id: string, save: (() => Promise<void>) | null) {
    untrack(() => {
      const { [id]: previous, ...others } = pendingSaves;
      if (previous !== (save ?? undefined))
        pendingSaves = save ? { ...others, [id]: save } : others;
    });
  }
  function settingsChanged() {
    return Boolean(
      data &&
      (JSON.stringify(data.company) !== companyBaseline ||
        JSON.stringify(data.settings) !== settingsBaseline ||
        Object.keys(pendingSaves).length),
    );
  }
  function restoreSettings() {
    if (!data) return;
    if (companyBaseline) data.company = JSON.parse(companyBaseline);
    if (settingsBaseline) data.settings = JSON.parse(settingsBaseline);
  }
  function hasUnsavedChanges() {
    return (
      (draft?.status === "draft" && JSON.stringify(draft) !== draftBaseline) ||
      JSON.stringify(prospectiveCustomer) !== JSON.stringify(newCustomer()) ||
      settingsChanged() ||
      dialogDirty
    );
  }
  async function load() {
    const r = await run(() => API.Bootstrap());
    // The pages show with the editions' entries and inserts from the start.
    if (registered.length) await editionsReady;
    if (r) {
      data = r;
      paymentOverview = (await run(() => API.Payments())) ?? null;
      void refreshDeletedCount();
      draft = r.draft;
      needsSetup = !r.company.setupCompleted && !r.company.name.trim();
      invoiceStep = "overview";
      unfinishedInvoice = false;
      pageStack = [];
      trail.clear();
      prospectiveCustomer = newCustomer();
      rememberDraft();
      rememberSettings();
      tick().then(() => scrollPageToTop());
      view = null;
      void runRecurringInvoices();
      // Links on the overview open sections without a hover over the sidebar; their
      // tiles show counts and amounts, so they load once up front instead of flickering.
      if (!needsSetup) for (const name of ["finance", "received", "invoices"]) prefetch(name);
    }
  }
  function acceptInvoiceView(result: InvoiceView) {
    preview.cancel();
    draft = result.draft;
    view = result;
    return result.draft;
  }
  const preview = createInvoicePreview({
    draft: () => draft,
    clone,
    request: (snapshot) => API.PreviewInvoice(snapshot),
    pending: (pending) => {
      previewPending = pending;
    },
    publish: (result) => {
      view = result;
      if (draft) {
        draft.number = result.draft.number;
        draft.automaticNumber = result.draft.automaticNumber;
        draft.paymentReference = result.draft.paymentReference;
      }
    },
    error: (cause) => {
      view = null;
      error = "Die Rechnung ließ sich nicht prüfen. Starte die Prüfung noch einmal.";
      errorDetails = String(cause);
    },
  });
  function schedulePreview() {
    preview.schedule();
  }
  async function refreshApplicationLists() {
    if (data) {
      const fresh = await API.ApplicationLists();
      data.customers = fresh.customers;
      data.products = fresh.products;
      data.invoices = fresh.invoices;
      paymentOverview = await API.Payments();
    }
  }
  $effect(() => {
    const currentSection = section;
    if (!data || !["dashboard", "invoices"].includes(currentSection)) return;
    // Shop imports can create drafts while another part of the app is open.
    void refreshApplicationLists().catch((cause) => {
      if (section === currentSection)
        error = serviceErrorMessage(
          cause,
          "Die Rechnungsliste ließ sich nicht aktualisieren. Öffne die Übersicht erneut.",
        );
    });
  });
  let issuing = $state(false),
    exportedPDF = $state("");
  let editingLines: InvoiceLine[] | null = $state(null),
    editingLineIndex = $state(0);
  function editLines(index = 0) {
    if (!draft || draft.status !== "draft" || busy) return;
    const lines = clone(draft.lines ?? []);
    if (index < 0) {
      const blank = lines.findIndex(isBlankLine);
      if (blank >= 0) index = blank;
      else {
        lines.push(newLine());
        index = lines.length - 1;
      }
    }
    if (!lines.length) {
      lines.push(newLine());
      index = 0;
    }
    editingLineIndex = Math.max(0, Math.min(index, lines.length - 1));
    editingLines = lines;
  }
  function saveLines(lines: InvoiceLine[], taxTreatment?: string) {
    if (!draft) return;
    draft.lines = clone(lines);
    if (taxTreatment) chooseTaxTreatment(draft, taxTreatment);
    editingLines = null;
    schedulePreview();
  }
  async function exportPDF() {
    if (!draft?.id || busy) return;
    const id = draft.id,
      number = draft.number;
    const result = await run(async () => {
      const path = await pickFile(() =>
        Dialogs.SaveFile({
          Title: isXRechnung ? "PDF mit XRechnung speichern" : "E-Rechnung als PDF speichern",
          Filename: (number || "rechnung") + ".pdf",
          CanCreateDirectories: true,
          Filters: [{ DisplayName: "E-Rechnung (PDF)", Pattern: "*.pdf" }],
        }),
      );
      if (!path) return;
      return API.ExportInvoicePDF(id, path);
    });
    if (result) {
      exportedPDF = result;
      message = isXRechnung
        ? "PDF mit eingebetteter XRechnung gespeichert"
        : "E-Rechnung als PDF gespeichert";
    }
  }
  async function savePageSettings(working: InvoiceDraft) {
    const r = await run(() => API.SaveInvoice(clone(working)));
    if (!r) return;
    draft = acceptInvoiceView(r);
    rememberDraft();
    pageSettingsOpen = false;
    await run(refreshApplicationLists);
    message = draft.customerId
      ? "Rechnungseinstellungen für diesen Kunden gespeichert"
      : "Rechnungseinstellungen gespeichert";
  }
  async function chooseExportDirectory() {
    const path = await run(() =>
      pickFile(() =>
        Dialogs.OpenFile({
          Title: "Exportordner wählen",
          CanChooseFiles: false,
          CanChooseDirectories: true,
          CanCreateDirectories: true,
          AllowsMultipleSelection: false,
          Directory: data?.settings.exportDirectory,
        }),
      ),
    );
    if (typeof path === "string" && path && data) data.settings.exportDirectory = path;
  }
  async function retryExport() {
    if (!draft?.id || busy) return;
    const result = await run(() => API.ExportIssuedInvoice(draft!.id));
    if (result && view) {
      view.export = result;
      exportedPDF = result.pdfPath;
      message = "Rechnung im Exportordner gespeichert";
    }
  }
  async function openPDF() {
    if (!draft?.id || busy) return;
    const path = await run(() => API.OpenInvoicePDF(draft!.id));
    if (path) {
      exportedPDF = path;
      if (view) view.export.pdfPath = path;
    }
  }
  const invoiceActions = createInvoiceActions({
    state: () => ({ draft, view, busy, issuing, previewPending }),
    api: API,
    run,
    accept: (result) => {
      acceptInvoiceView(result);
      rememberDraft();
    },
    message: (value) => {
      message = value;
    },
    error: (value) => {
      error = value;
    },
    exported: (path) => {
      exportedPDF = path;
    },
    issuing: (value) => {
      issuing = value;
    },
    refresh: refreshApplicationLists,
    showCompletion: async () => {
      await tick();
      document
        .getElementById("invoice-completion")
        ?.scrollIntoView({ block: "center", behavior: "smooth" });
    },
    exportXML,
  });
  const { saveDraft, issue } = invoiceActions;
  async function validate() {
    if (!draft) return;
    // Never leave an earlier successful result actionable after a failed check.
    view = null;
    await preview.check(
      (snapshot) => run(() => API.ValidateInvoice(snapshot)),
      (result) => {
        view = result;
        message =
          result.validation.state === "valid"
            ? "Technische Prüfung bestanden"
            : "Ergänze oder korrigiere die markierten Angaben";
      },
    );
  }

  /** Back into the open invoice as it is, with every unsaved edit kept. */
  function resumeDraft() {
    if (!draft) return;
    pushPage();
    invoiceStep = draft.customer.name ? "document" : "customer";
    section = "invoices";
    // The number settings may have changed while the draft waited.
    if (draft.status === "draft") schedulePreview();
    tick().then(() => scrollPageToTop());
  }
  /** Whether the open invoice is one of the rows shown; then that row resumes it. */
  function draftListed() {
    return Boolean(draft?.id) && visibleInvoices().some((item) => item.id === draft!.id);
  }
  /** Puts an invoice the store just answered into the editor and shows it. */
  function showInvoice(r: InvoiceView) {
    message = "";
    draft = acceptInvoiceView(r);
    rememberDraft();
    if (draft.status === "draft" && !draft.dueDate && !draft.paymentTerms.trim()) {
      const customer = data?.customers?.find((c) => c.id === draft!.customerId);
      draft.dueDate = dueAfter(draft.issueDate, customer?.paymentTermDays ?? undefined);
      schedulePreview();
    }
    prospectiveCustomer = newCustomer();
    unfinishedInvoice = false;
    restoreSettings();
    exportedPDF = r.export.pdfPath;
    pushPage();
    invoiceStep = "document";
    section = "invoices";
    tick().then(() => scrollPageToTop());
  }
  /**
   * Opens an invoice in the editor. The one it already holds goes on as it
   * is, with every unsaved edit. reread is for a caller whose record may
   * have changed outside the editor (an action of a module): then the held
   * invoice is read again, and a changed one replaces it, after a question
   * if that discards edits.
   */
  async function openInvoice(item: InvoiceSummary, reread = false) {
    if (busy) return;
    if (draft && item.id === draft.id) {
      if (reread) {
        const stored = await run(() => API.OpenInvoice(item.id));
        if (!stored) return;
        const next = reopenInvoice(
          JSON.stringify(stored.draft),
          draftBaseline,
          hasUnsavedChanges(),
        );
        if (
          next === "reload" ||
          (next === "ask" &&
            (await confirmDiscard(
              "Die Rechnung wurde inzwischen geändert. Deine ungespeicherten Änderungen verwerfen und den neuen Stand laden?",
            )))
        )
          return showInvoice(stored);
      }
      resumeDraft();
      return;
    }
    if (
      hasUnsavedChanges() &&
      !(await confirmDiscard(
        "Ungespeicherte Änderungen verwerfen und eine andere Rechnung öffnen?",
      ))
    )
      return;
    const r = await run(() => API.OpenInvoice(item.id));
    if (r) showInvoice(r);
  }
  async function openShopInvoice(id: string) {
    await refreshApplicationLists();
    const invoice = data?.invoices?.find((item) => item.id === id);
    if (!invoice) throw new Error("Die verknüpfte Rechnung konnte nicht gefunden werden.");
    await openInvoice(invoice);
  }
  async function createInvoice(force = false) {
    if (!data || busy) return false;
    if (
      !force &&
      hasUnsavedChanges() &&
      !(await confirmDiscard(
        "Ungespeicherte Änderungen verwerfen und eine neue Rechnung beginnen?",
      ))
    )
      return false;
    if (!force) restoreSettings();
    message = "";
    draft = clone(data.draft);
    draft.issueDate = new Date().toLocaleDateString("sv-SE");
    draft.deliveryDate = draft.issueDate;
    draft.dueDate = dueAfter(draft.issueDate);
    exportedPDF = "";
    draft.taxTreatment = companyTaxTreatment(data.company);
    draft.taxSource = "company";
    draft.taxExemptionReason = data.company.exemptionReason;
    draft.lines = [newLine()];
    if (draft.taxTreatment === "mixed")
      initializePositionTaxes(draft, data.company.smallBusiness ? "small-business" : "standard");
    if (supplyDateOptional(draft)) draft.deliveryDate = "";
    view = null;
    unfinishedInvoice = true;
    pushPage();
    invoiceStep = "customer";
    section = "invoices";
    prospectiveCustomer = newCustomer();
    rememberDraft();
    return true;
  }

  async function saveCustomer() {
    if (!editingCustomer || !data) return;
    const r = await run(() => API.SaveCustomer(editingCustomer!));
    if (r) {
      const i = data.customers?.findIndex((x) => x.id === r.id) ?? -1;
      if (i >= 0) data.customers![i] = r;
      else (data.customers ??= []).push(r);
      selectedCustomerId = r.id;
      editingCustomer = null;
      message = "Kunde gespeichert";
    }
  }
  async function saveProduct() {
    if (!editingProduct || !data) return;
    const r = await run(() => API.SaveProduct(editingProduct!));
    if (r) {
      const i = data.products?.findIndex((x) => x.id === r.id) ?? -1;
      if (i >= 0) data.products![i] = r;
      else (data.products ??= []).push(r);
      editingProduct = null;
      message = "Artikel gespeichert";
    }
  }
  async function deleteCustomer() {
    const customer = editingCustomer;
    if (!customer?.id || !data) return;
    // Modules may still refer to the customer; that only warns.
    const usedBy = await API.UsedBy("customer", customer.id).catch(() => []);
    const warning = usedBy?.length ? ` Wird noch verwendet: ${usedBy.join(" ")}` : "";
    if (
      !(await confirmAction(
        "Kunde löschen",
        `Kunde „${customer.name}“ löschen? Bereits ausgestellte Rechnungen bleiben erhalten.${warning}`,
        "Kunde löschen",
      ))
    )
      return;
    const id = customer.id;
    const ok = await run(async () => {
      await API.DeleteCustomer(id);
      return true;
    });
    if (ok) {
      data.customers = (data.customers ?? []).filter((x) => x.id !== id);
      editingCustomer = null;
      message = "Kunde gelöscht";
    }
  }
  async function deleteProduct() {
    if (
      !editingProduct?.id ||
      !data ||
      !(await confirmAction(
        "Artikel löschen",
        `Artikel „${editingProduct.name}“ löschen? Bestehende Rechnungen bleiben unverändert.`,
        "Artikel löschen",
      ))
    )
      return;
    const id = editingProduct.id;
    const ok = await run(async () => {
      await API.DeleteProduct(id);
      return true;
    });
    if (ok) {
      data.products = (data.products ?? []).filter((x) => x.id !== id);
      editingProduct = null;
      message = "Artikel gelöscht";
    }
  }
  async function saveCompany() {
    if (!data || busy) return false;
    const current = data;
    const settings = clone(current.settings),
      company = clone(current.company);
    settingsSaving = true;
    try {
      return (
        (await run(async () => {
          const companyChanged = JSON.stringify(company) !== companyBaseline;
          const wasSmall = companyBaseline && JSON.parse(companyBaseline).smallBusiness;
          const saved = await API.SaveSettings(settings, companyChanged ? company : null);
          current.settings = saved.settings;
          current.company = saved.company;
          rememberSettings();
          for (const save of Object.values(pendingSaves)) await save();
          if (companyChanged) schedulePreview();
          message =
            wasSmall &&
            !saved.company.smallBusiness &&
            !saved.company.taxStatusUnclear &&
            current.products?.length
              ? "Gespeichert. Neue Rechnungen weisen jetzt Umsatzsteuer aus. Prüfe die Steuersätze deiner Artikel."
              : "Einstellungen gespeichert";
          return true;
        })) === true
      );
    } finally {
      settingsSaving = false;
    }
  }
  async function deleteDraft() {
    if (
      !draft?.id ||
      draft.status !== "draft" ||
      !(await confirmAction(
        "Entwurf löschen",
        "Diesen Entwurf dauerhaft löschen?",
        "Entwurf löschen",
      ))
    )
      return;
    const ok = await run(async () => {
      await API.DeleteDraft(draft!.id);
      return true;
    });
    if (ok) {
      if (data) data.invoices = (data.invoices ?? []).filter((item) => item.id !== draft!.id);
      draft = null;
      view = null;
      exportedPDF = "";
      prospectiveCustomer = newCustomer();
      rememberDraft();
      navigateTo("invoices");
      message = "Entwurf gelöscht";
      await run(refreshApplicationLists);
    }
  }
  // Issued invoices are deleted only through the checked dialog; the log keeps them.
  let deletingInvoice = $state(false),
    deletedLogOpen = $state(false),
    deletedCount = $state(0);
  async function refreshDeletedCount() {
    try {
      deletedCount = (await API.DeletedInvoices())?.length ?? 0;
    } catch {
      deletedCount = 0;
    }
  }
  async function closeAuditView() {
    await CloseView();
    auditView.set({ open: false, from: "", to: "" });
  }
  // Lists show the audited period in the read-only view, so they reload with it.
  let auditViewOpen = false;
  onMount(() =>
    auditView.subscribe((view) => {
      if (view.open === auditViewOpen) return;
      auditViewOpen = view.open;
      void load();
    }),
  );

  function openMailSettings() {
    settingsTab = "mail";
    void navigate("settings");
  }
  async function markInvoiceSent(sent: boolean) {
    const id = draft?.id;
    if (!id || busy) return;
    const result = await run(async () => {
      await API.MarkInvoiceSent(id, sent);
      return API.OpenInvoice(id);
    });
    if (!result) return;
    acceptInvoiceView(result);
    rememberDraft();
    message = sent ? "Als verschickt markiert" : "Markierung zurückgenommen";
    await run(refreshApplicationLists);
  }
  async function saveAdvanceSupply(on: string): Promise<boolean> {
    const id = draft?.id;
    if (!id || busy) return false;
    const result = await run(async () => {
      await API.SetInvoiceSupplied(id, on);
      return API.OpenInvoice(id);
    });
    if (!result) return false;
    acceptInvoiceView(result);
    rememberDraft();
    message = on ? "Tag der Leistung gespeichert" : "Tag der Leistung zurückgenommen";
    return true;
  }
  async function createRemainder(ids: string[], totals: RemainderTotal[]): Promise<boolean> {
    if (busy) return false;
    const result = await run(() => API.RemainderDraft(ids, totals));
    if (!result) return false;
    draft = result.draft;
    view = result;
    exportedPDF = "";
    rememberDraft();
    await run(refreshApplicationLists);
    message =
      "Entwurf der Restrechnung erstellt. Prüfe Positionen und Leistungsdatum, bevor du ihn ausstellst.";
    scrollPageToTop();
    return true;
  }
  async function saveIssuedPurchasePrices(prices: Record<string, PurchaseAssignment>) {
    const id = draft?.id;
    if (!id || busy) return;
    const result = await run(async () => {
      await API.SetPurchasePrices(id, prices);
      return API.OpenInvoice(id);
    });
    if (!result) return;
    acceptInvoiceView(result);
    rememberDraft();
    message = "Einkaufspreise gespeichert";
  }
  function openDraftView(result: InvoiceView) {
    acceptInvoiceView(result);
    exportedPDF = "";
    rememberDraft();
    prospectiveCustomer = newCustomer();
    restoreSettings();
    invoiceStep = "document";
    section = "invoices";
    scrollPageToTop();
  }
  async function invoiceDeleted(result: DeletedInvoiceResult, editAgain: boolean) {
    deletingInvoice = false;
    const { id, number, kind } = result.invoice;
    if (data) data.invoices = (data.invoices ?? []).filter((item) => item.id !== id);
    deletedCount++;
    const kept = result.keptFiles?.length
      ? ` Die Datei ${result.keptFiles.join(", ")} wurde nach dem Export verändert und bleibt im Ordner.`
      : "";
    const reopened = editAgain ? await run(() => API.DraftFromDeletedInvoice(id)) : undefined;
    if (reopened) {
      openDraftView(reopened);
      message = `${documentLabel(kind)} ${number} gelöscht. Der neue Entwurf hat denselben Inhalt und bekommt beim Ausstellen eine neue Nummer.${kept}`;
    } else {
      draft = null;
      view = null;
      exportedPDF = "";
      prospectiveCustomer = newCustomer();
      rememberDraft();
      navigateTo("invoices");
      message = `${documentLabel(kind)} ${number} gelöscht. Sie steht im Protokoll gelöschter Rechnungen.${kept}`;
    }
    await run(refreshApplicationLists);
  }
  async function draftFromDeleted(id: string) {
    if (
      hasUnsavedChanges() &&
      !(await confirmDiscard(
        "Ungespeicherte Änderungen verwerfen und einen neuen Entwurf anlegen?",
      ))
    )
      return;
    const result = await run(() => API.DraftFromDeletedInvoice(id));
    if (!result) return;
    deletedLogOpen = false;
    pushPage();
    openDraftView(result);
    message =
      "Neuer Entwurf aus der gelöschten Rechnung. Er bekommt beim Ausstellen eine neue Nummer.";
    await run(refreshApplicationLists);
  }
  async function useInvoiceAsTemplate() {
    if (!draft?.id || draft.status === "draft" || busy) return;
    await createTemplateDraft(draft.id);
  }
  async function chooseInvoiceTemplate(item: InvoiceSummary) {
    if (busy || !["issued", "paid"].includes(item.status)) return;
    if (
      hasUnsavedChanges() &&
      !(await confirmDiscard(
        "Ungespeicherte Änderungen verwerfen und eine neue Rechnung wie diese schreiben?",
      ))
    )
      return;
    await createTemplateDraft(item.id);
  }
  async function createTemplateDraft(id: string) {
    let sourceNumber = "";
    const result = await run(async () => {
      const source = await API.OpenInvoice(id);
      sourceNumber = source.draft.number;
      return API.SaveInvoice(invoiceFromTemplate(source.draft));
    });
    if (!result) return;
    acceptInvoiceView(result);
    exportedPDF = "";
    rememberDraft();
    invoiceStep = "document";
    prospectiveCustomer = newCustomer();
    restoreSettings();
    message = `Neue Rechnung wie ${sourceNumber || "die frühere"}, mit heutigem Datum. Prüfe ${
      supplyDateOptional(result.draft) ? "Positionen" : "Leistungsdatum, Leistungszeitraum"
    } und Zahlungsbedingungen.`;
    await run(refreshApplicationLists);
    scrollPageToTop();
  }
  async function repeatInvoice() {
    if (!draft?.id || draft.status === "draft") return;
    await repeatFrom(draft.id);
  }
  /** Opens the plan that repeats an issued invoice. True once it is open. */
  async function repeatFrom(id: string): Promise<boolean> {
    if (busy) return false;
    repeating = (await run(() => API.RecurringFromInvoice(id))) ?? null;
    return repeating !== null;
  }
  // The list of plans reloads after one was saved from here.
  let recurringRevision = $state(0);
  async function saveRepeat() {
    if (!repeating) return;
    const input = repeating;
    if (!(await run(() => API.SaveRecurringInvoice(input)))) return;
    repeating = null;
    recurringRevision++;
    message = "Dauerrechnung gespeichert. Du findest sie unter „Dauerrechnungen“.";
    await runRecurringInvoices();
  }
  // "Stornieren oder korrigieren": the window over an issued invoice. It starts
  // a correction, or changes the purpose of the draft of one (draftId).
  let correcting = $state<{
    invoice: InvoiceDraft;
    balance?: PaymentBalance;
    current: CorrectionPurpose | "";
    ground: string;
    draftId: string;
  } | null>(null);
  async function openCorrection(
    sourceId: string,
    current: CorrectionPurpose | "" = "",
    ground = "",
    draftId = "",
  ) {
    if (busy) return;
    const source = await run(() => API.OpenInvoice(sourceId));
    if (!source) return;
    const payments = (await run(() => API.Payments())) ?? paymentOverview;
    if (payments) paymentOverview = payments;
    correcting = {
      invoice: source.draft,
      balance: payments?.invoices?.find((b) => b.direction === "outgoing" && b.id === sourceId),
      current,
      ground,
      draftId,
    };
  }
  async function createCorrection() {
    if (!draft?.id || draft.status === "draft" || busy) return;
    await openCorrection(draft.id);
  }
  // From "Rechnungsart" in a new draft: an empty draft gives way to the correction.
  async function startCorrection(sourceId: string) {
    const empty =
      draft?.status === "draft" && !(draft.lines ?? []).some((line) => line.name?.trim());
    await openCorrection(sourceId, "", "", empty && draft?.id ? draft.id : "");
  }
  // "Ändern" on the line "Art" of a correction: the same window, its purpose marked.
  async function changeCorrection() {
    if (!draft) return;
    const sourceId =
      draft.correctsInvoiceId ||
      draft.replacesInvoiceId ||
      (data?.invoices ?? []).find(
        (item) => item.kind === "invoice" && item.number === draft!.precedingInvoiceNumber,
      )?.id;
    // A correction of an invoice from outside the app has no window: "Rechnungsart".
    if (!sourceId) return invoiceDocument?.editField("kind");
    await openCorrection(sourceId, draftPurpose(draft), draft.correctionGround ?? "", draft.id);
  }
  async function chooseCorrection(purpose: CorrectionPurpose, ground: string) {
    if (!correcting) return;
    const { invoice, current, draftId } = correcting;
    // The same purpose keeps the positions; only the ground changes.
    if (current && purpose === current && draft) {
      if (purpose === "reduce" && ground !== draft.correctionGround) {
        const before = groundLabel(draft.correctionGround);
        draft.correctionGround = ground;
        if (before && draft.notes)
          draft.notes = draft.notes.replace(`: ${before}.`, `: ${groundLabel(ground)}.`);
        schedulePreview();
      }
      correcting = null;
      return;
    }
    const result = await run(() => API.CorrectInvoice(invoice.id, purpose, ground));
    if (!result) return;
    if (draftId) await run(() => API.DeleteDraft(draftId));
    correcting = null;
    draft = result.draft;
    view = result;
    exportedPDF = "";
    rememberDraft();
    await run(refreshApplicationLists);
    message = {
      cancel:
        invoice.finalBilling?.mode === "remainder"
          ? "Stornorechnung angelegt. Ausgestellt storniert sie die Restrechnung ganz: Ihre Anzahlungsrechnungen sind dann wieder frei."
          : "Stornorechnung angelegt. Prüfe sie und stelle sie aus.",
      reduce: "Rechnungskorrektur angelegt. Lass nur stehen, was dein Kunde weniger zahlt.",
      charge: "Nachberechnung angelegt. Trage ein, was du zusätzlich berechnest.",
      replace: `Neue Rechnung mit den Angaben von ${invoice.number} angelegt. Behebe den Fehler. Beim Ausstellen wird ${invoice.number} storniert.`,
    }[purpose];
    scrollPageToTop();
  }
  // The file is written and read by the app itself: with all originals it can
  // be far larger than what passes through the web view.
  async function exportBackup() {
    const result = await run(async () => {
      const path = await pickFile(() =>
        Dialogs.SaveFile({
          Title: "Sicherung speichern",
          Filename: `e-rechnung-studio-sicherung-${new Date().toISOString().slice(0, 10)}.zip`,
          CanCreateDirectories: true,
          Filters: [{ DisplayName: "Sicherung (ZIP)", Pattern: "*.zip" }],
        }),
      );
      if (!path) return;
      return BackupAPI.ExportArchive(path);
    });
    if (result) message = `Sicherung mit ${result.documents} Dokumenten gespeichert`;
  }
  async function importBackup() {
    const path = await run(() =>
      pickFile(() =>
        Dialogs.OpenFile({
          Title: "Sicherung auswählen",
          CanChooseFiles: true,
          CanChooseDirectories: false,
          AllowsMultipleSelection: false,
          Filters: [{ DisplayName: "Sicherung", Pattern: "*.zip;*.json" }],
        }),
      ),
    );
    if (typeof path !== "string" || !path) return;
    const preview = await run(() => BackupAPI.InspectArchive(path));
    if (!preview) return;
    const loss = restoreLoss(preview.impact);
    if (
      !(await confirmAction(
        "Sicherung wiederherstellen",
        `Deine aktuellen lokalen Daten werden durch diese Sicherung ersetzt. Die App prüft vorher jede Datei und sichert den jetzigen Stand im Datenverzeichnis.${loss ? ` ${loss}` : ""}`,
        "Wiederherstellen",
      ))
    )
      return;
    const ok = await run(async () => {
      await BackupAPI.ImportArchive(path);
      return true;
    });
    if (ok) {
      await load();
      section = "invoices";
      message = "Sicherung wiederhergestellt";
    }
  }
  async function inspectXML(event: Event) {
    const input = event.currentTarget as HTMLInputElement,
      file = input.files?.[0];
    input.value = "";
    if (!file) return;
    const r = await run(async () =>
      API.InspectInvoiceFile(file.name, await encodeInvoiceFile(file)),
    );
    if (r) inspection = r;
  }
  async function exportXML(id = draft?.id, number = draft?.number) {
    if (!id || busy) return;
    const result = await run(async () => {
      const path = await pickFile(() =>
        Dialogs.SaveFile({
          Title: "E-Rechnung als XML speichern",
          Filename: (number || "rechnung") + ".xml",
          CanCreateDirectories: true,
          Filters: [{ DisplayName: "E-Rechnung (XML)", Pattern: "*.xml" }],
        }),
      );
      if (!path) return;
      return API.ExportInvoiceXML(id, path);
    });
    if (result) message = "XML-E-Rechnung gespeichert";
  }
  // Links from the overview reach the invoices without a hover over the sidebar.
  $effect(() => {
    if (section === "invoices") prefetch("invoices");
  });
  const openBalances = $derived(
    (paymentOverview?.invoices ?? []).filter(
      (b) => b.direction === "outgoing" && !b.credit && isOpen(b),
    ),
  );
  // Read only where an invoice is open.
  const draftBadge = $derived.by(() =>
    invoiceBadge(
      draft?.status ?? "",
      paymentOverview?.invoices?.find((b) => b.direction === "outgoing" && b.id === draft?.id),
    ),
  );
  // The same totals as the overview's tile; null until the payments are loaded.
  const receivables = $derived(
    paymentOverview
      ? openTotals(
          (paymentOverview.invoices ?? []).filter((b) => b.direction === "outgoing" && !b.credit),
        )
      : null,
  );
  function startQuote() {
    quoteStartNew = true;
    invoiceTab = "quotes";
  }
  const invoiceTileItems = $derived<ActionTile[]>([
    { ...newInvoiceTile(() => void createInvoice()), primary: true },
    newQuoteTile(startQuote),
    {
      id: "check",
      icon: FileCheckIcon,
      label: "E-Rechnung prüfen",
      hint: "XML oder PDF testen",
      title: "XML oder PDF auf Gültigkeit testen",
      onclick: () => document.getElementById("invoice-xml")?.click(),
    },
    {
      ...openTile("in", receivables, () => {
        // From the quotes tab the tile always leads to the filtered invoice list.
        invoiceFilterOpen = invoiceTab === "quotes" || !invoiceFilterOpen;
        invoiceTab = "invoices";
      }),
      pressed: invoiceFilterOpen && invoiceTab === "invoices",
      disabled: !receivables?.count && !invoiceFilterOpen,
    },
  ]);
  // Open totals per customer, by the same rule as the tiles.
  const customerOpen = $derived.by(() => {
    const byCustomer = new Map<string, PaymentBalance[]>();
    for (const balance of openBalances) {
      const id = data?.invoices?.find((i) => i.id === balance.id)?.customerId;
      if (id) byCustomer.set(id, [...(byCustomer.get(id) ?? []), balance]);
    }
    return new Map([...byCustomer].map(([id, balances]) => [id, openTotals(balances)]));
  });
  const visibleCustomers = $derived.by(() => {
    const q = customerQuery.trim().toLocaleLowerCase("de");
    return (data?.customers ?? []).filter(
      (c) =>
        (!customerFilterOpen || customerOpen.has(c.id)) &&
        (!q ||
          `${c.name} ${c.contactName} ${c.address.city} ${c.email}`
            .toLocaleLowerCase("de")
            .includes(q)),
    );
  });
  const visibleProducts = $derived.by(() => {
    const q = productQuery.trim().toLocaleLowerCase("de");
    return (data?.products ?? []).filter(
      (p) => !q || `${p.name} ${p.description}`.toLocaleLowerCase("de").includes(q),
    );
  });
  const customerTileItems = $derived<ActionTile[]>([
    {
      id: "customer",
      primary: true,
      icon: UserPlusIcon,
      label: "Neuer Kunde",
      hint: "Kontaktdaten speichern",
      title: "Adresse, E-Mail und Zahlungsziel einmal speichern und immer wieder verwenden",
      onclick: () => {
        error = "";
        editingCustomer = newCustomer();
      },
    },
    newInvoiceTile(() => void createInvoice()),
    {
      ...openTile("in", receivables, () => (customerFilterOpen = !customerFilterOpen)),
      pressed: customerFilterOpen,
      disabled: !receivables?.count && !customerFilterOpen,
    },
  ]);
  const productTileItems = $derived<ActionTile[]>([
    {
      id: "product",
      primary: true,
      icon: PackagePlusIcon,
      label: "Neuer Artikel",
      hint: "Mit Preis und Steuersatz",
      title: "Bezeichnung, Preis und Umsatzsteuer für Leistungen speichern, die du oft brauchst",
      onclick: () => {
        error = "";
        editingProduct = newProduct();
      },
    },
    newInvoiceTile(() => void createInvoice()),
    newQuoteTile(async () => {
      await navigate("invoices");
      if (section === "invoices") startQuote();
    }),
  ]);
  function visibleInvoices() {
    const q = invoiceQuery.trim().toLocaleLowerCase("de");
    const open = new Set(openBalances.map((b) => b.id));
    return (data?.invoices ?? []).filter(
      (i) =>
        (!invoiceFilterOpen || open.has(i.id)) &&
        (!q ||
          `${i.number} ${i.customerName} ${i.issueDate} ${statusLabel(i.status)}`
            .toLocaleLowerCase("de")
            .includes(q)),
    );
  }
</script>

<svelte:head><title>papierleicht</title></svelte:head>
{#snippet invoiceTiles()}
  <input
    id="invoice-xml"
    class="hidden-file"
    type="file"
    accept="application/xml,text/xml,application/pdf,.xml,.pdf"
    onchange={inspectXML}
  />
  <ActionTiles tiles={invoiceTileItems} disabled={busy} />
{/snippet}
{#if data && needsSetup}
  <div class="window-toolbar setup-window-toolbar no-print" class:native-mac={nativeMac}>
    <span>papierleicht · Einrichtung</span>
  </div>
  <CompanySetup
    company={data.company}
    {busy}
    {error}
    oncomplete={completeSetup}
    onrestore={importBackup}
    onnote={(text) => (message = text)}
  />
{:else}
  <div
    class="shell app-shell"
    class:sidebar-collapsed={!sidebarOpen}
    class:traffic-lights={nativeMac && !fullscreen}
    style:--sidebar-width={sidebarOpen ? "208px" : "0px"}
  >
    <!-- Stays in the window corner, so it is in the same place with the sidebar open or closed. -->
    <button
      class="sidebar-toggle no-print"
      class:native-mac={nativeMac && !fullscreen}
      aria-label={sidebarOpen ? "Seitenleiste ausblenden" : "Seitenleiste einblenden"}
      aria-expanded={sidebarOpen}
      aria-controls="app-sidebar"
      title="Seitenleiste ein-/ausblenden"
      onclick={toggleSidebar}
    >
      <Icon name="sidebar" size={21} />
    </button>
    <aside
      id="app-sidebar"
      class="sidebar no-print"
      inert={!sidebarOpen}
      aria-hidden={!sidebarOpen}
    >
      <div class="sidebar-titlebar"></div>
      <nav aria-label="Hauptnavigation">
        {#each menu as item}<button
            class:active={section === item.id}
            aria-current={section === item.id ? "page" : undefined}
            disabled={navigationLocked || navigationPending}
            onpointerenter={() => prefetch(item.id)}
            onfocus={() => prefetch(item.id)}
            onclick={() => (item.id === "invoices" ? showInvoiceList() : navigate(item.id))}
          >
            {#if item.id === "taxes"}<LandmarkIcon
                size={18}
                stroke-width="1.65"
                aria-hidden="true"
              />{:else if item.id === "finance"}<WalletIcon
                size={18}
                stroke-width="1.65"
                aria-hidden="true"
              />{:else if item.id === "shops"}<StoreIcon
                size={18}
                stroke-width="1.65"
                aria-hidden="true"
              />{:else if item.id === "migration"}<FolderInputIcon
                size={18}
                stroke-width="1.65"
                aria-hidden="true"
              />{:else if item.id === "community"}<MessagesSquareIcon
                size={18}
                stroke-width="1.65"
                aria-hidden="true"
              />{:else if "icon" in item}<item.icon
                size={18}
                stroke-width="1.65"
                aria-hidden="true"
              />{:else}<Icon name={item.id} />{/if}<span>
              {item.label}
            </span>{#if item.id === "community" && $chatUnread > 0 && section !== "community"}<span
                class="nav-badge"
                aria-label={`${$chatUnread} neue Nachrichten`}
              >
                {$chatUnread > 98 ? "99+" : $chatUnread}
              </span>{/if}
          </button>{/each}
      </nav>
      <div class="app-version">
        <AuditAlert onselect={() => openAccount("audit")} />
        <BackupAlert onselect={() => openAccount()} />
        <PlanLevel onselect={() => openAccount()} />
        <div class="version-brand">
          <button
            type="button"
            class="version-logo-badge"
            aria-label="papierleicht-Website im Browser öffnen"
            title="papierleicht.de öffnen"
            onclick={openPapierleichtWebsite}
          >
            <PapierleichtLogo />
          </button>
          <span class="version-number">Version {updateStatus.currentVersion}</span>
        </div>
        {#if updateStatus.updateAvailable && !updateStatus.skipped}
          <button
            class="update-available"
            disabled={updaterOpening}
            onclick={openUpdater}
            title={`Update auf Version ${updateStatus.availableVersion} öffnen`}
          >
            <Icon name="download" size={16} />
            <span>Update {updateStatus.availableVersion}</span>
          </button>
        {/if}
      </div>
    </aside>
    <main
      class="workspace"
      class:invoice-workspace={section === "invoices" &&
        (invoiceStep === "document" || openQuote?.step === "document")}
    >
      {#if $auditView.open}<div class="audit-view-banner no-print" role="status">
          <span>
            <strong>Nur-Lese-Ansicht</strong> für die <Term id="betriebspruefung">
              Betriebsprüfung
            </Term>: {dateLabel($auditView.from)} bis
            {dateLabel($auditView.to)}. Änderungen sind gesperrt.
          </span>
          <button type="button" class="secondary" onclick={closeAuditView}>Beenden</button>
        </div>{/if}
      {#if !data}<div class="loading">papierleicht wird geladen …</div>
      {:else if section === "dashboard"}<Dashboard
          invoices={data.invoices ?? []}
          loadSummary={API.DashboardSummary}
          oncreate={() => createInvoice()}
          onopen={openInvoice}
          onnavigate={(target) =>
            target === "banking" ? navigate("finance", "pending") : navigate(target)}
          onaccount={() => openAccount()}
          onopeninvoices={async () => {
            await navigate("invoices");
            if (section !== "invoices") return;
            invoiceTab = "invoices";
            invoiceFilterOpen = true;
          }}
          ontaxes={(task) => {
            financePeriod = task;
            void navigate("taxes");
          }}
          balances={paymentOverview?.invoices ?? []}
          disabled={navigationLocked}
        >
          {#snippet notice()}
            {#if !data?.settings.statisticsAsked}<StatisticsInvite
                busy={statisticsAnswering}
                onanswer={answerStatistics}
              />{/if}
          {/snippet}
        </Dashboard>
      {:else if isEditionSection(section)}
        {#if editionView && extensionPage}
          {#key extensionPage}<editionView.component
              params={extensionPage.params}
              edition={editionView.edition}
              nav={host.navigation}
            />{/key}
        {/if}
      {:else if section === "taxes"}<TaxesPage initialTask={financePeriod} />
      {:else if section === "finance"}<BankingPage
          company={data.company}
          initialTab={financeTab}
          bind:selected={bankingSelected}
          bind:configuring={bankingConfiguring}
          onopen={async (kind, id) => {
            const origin = currentPage();
            if (await openRecord(kind, id)) pageStack = [{ ...origin, financeTab: "journal" }];
          }}
          onchanged={refreshApplicationLists}
          onbusychange={(value) => (paymentsBusy = value)}
        />
      {:else if section === "shops"}<ShopsPage
          connectProvider={shopToConnect}
          onconnectopened={() => (shopToConnect = "")}
          onopeninvoice={openShopInvoice}
          onchanged={refreshApplicationLists}
          onbusychange={(value) => (shopsBusy = value)}
          confirmDisconnect={(label) =>
            confirmAction(
              "Shop trennen",
              `„${label}“ trennen? Zugangsdaten werden entfernt. Importierte Bestellungen und Rechnungen bleiben erhalten.`,
              "Shop trennen",
            )}
        />
      {:else if section === "migration"}<MigrationPage
          initialSource={migrationSource}
          onarchive={(total) => (hasLegacy = total > 0)}
          onchanged={refreshApplicationLists}
          onbusychange={(value) => (migrationBusy = value)}
        />
      {:else if section === "community"}<CommunityPage
          postalCode={data.company.address?.postcode ?? ""}
          city={data.company.address?.city ?? ""}
          version={updateStatus.currentVersion}
          onaccount={() => openAccount()}
          confirm={confirmAction}
        />
      {:else if section === "received"}<ReceivedInvoices
          bind:this={receivedPage}
          back={leadsBack(localBackPage) ? goBack : undefined}
          onbusychange={(value) => (receivedBusy = value)}
          {pickFile}
        />
      {:else if section === "invoices" && invoiceStep === "overview" && invoiceTab === "quotes"}<QuotesPage
          bind:this={quotesPage}
          bind:editor={quoteEditor}
          company={data.company}
          customers={data.customers ?? []}
          products={data.products ?? []}
          template={data.draft}
          startNew={quoteStartNew}
          onstartnew={() => (quoteStartNew = false)}
          continueOpen={quoteContinue}
          oncontinued={() => (quoteContinue = false)}
          openId={quoteOpenId}
          onopened={() => (quoteOpenId = "")}
          tiles={invoiceTiles}
          {busy}
          {error}
          {run}
          confirm={confirmAction}
          notify={(text) => (message = text)}
          {pickFile}
          onshowtab={(tab) => (invoiceTab = tab)}
          onopeninvoice={async (id) => {
            await run(refreshApplicationLists);
            await openInvoice({ id } as InvoiceSummary);
          }}
          oneditcompany={() => resolveField("company.name")}
          oneditdesign={() => resolveField("company.design")}
          oncustomersaved={(customer) => (data!.customers ??= []).push(customer)}
          ondirtychange={(dirty) => (quoteDirty = dirty)}
          onmailsettings={openMailSettings}
        />
      {:else if section === "invoices"}
        {#if invoiceStep === "overview"}
          <header class="topbar">
            <div><h1>Kundenrechnungen</h1></div>
          </header>
          <section class="invoice-dashboard">
            {@render invoiceTiles()}
            <DocumentTabs
              active={invoiceTab}
              disabled={busy}
              onchange={(tab) => (invoiceTab = tab)}
            />
            {#if invoiceTab === "recurring"}<RecurringInvoices
                {busy}
                {error}
                {run}
                confirm={confirmAction}
                notify={(text) => (message = text)}
                onchanged={runRecurringInvoices}
                invoices={data.invoices ?? []}
                revision={recurringRevision}
                onrepeat={repeatFrom}
              />{:else}
              <AcceptedQuotes
                {busy}
                {run}
                notify={(text) => (message = text)}
                onopeninvoice={async (id) => {
                  await run(refreshApplicationLists);
                  await openInvoice({ id } as InvoiceSummary);
                }}
                onopenquote={(id) => {
                  quoteOpenId = id;
                  invoiceTab = "quotes";
                }}
              />
              <ListHeader
                count={documentCount(data.invoices ?? [])}
                placeholder="Rechnungen suchen"
                bind:query={invoiceQuery}
                filter={invoiceFilterOpen ? "Nur offene Rechnungen" : ""}
                onclearfilter={() => (invoiceFilterOpen = false)}
              />
              {#if draft && invoiceStep === "overview" && (draft.customer.name || unfinishedInvoice) && !draftListed()}<button
                  class="resume-invoice"
                  onclick={resumeDraft}
                >
                  <Icon name="invoices" />
                  {draft.customer.name
                    ? `${draft.status === "draft" ? "Entwurf fortsetzen" : "Geöffnete Rechnung anzeigen"} · ${draft.customer.name}`
                    : "Neue Rechnung fortsetzen · Kunde auswählen"}
                </button>{/if}
              {#if visibleInvoices().length}<InvoiceList
                  invoices={visibleInvoices()}
                  balances={paymentOverview?.invoices ?? []}
                  currentId={draft?.id}
                  onopen={openInvoice}
                  {busy}
                />{:else}<div class="empty-state">
                  <h2>
                    {invoiceQuery ? "Keine Treffer" : "Deine erste Rechnung"}
                  </h2>
                  <p>
                    {invoiceQuery
                      ? "Versuche es mit einer anderen Nummer oder einem anderen Kundennamen."
                      : "Erstelle eine Rechnung. Hier erscheinen dann deine Rechnungen."}
                  </p>
                </div>{/if}
              {#if deletedCount}<button
                  class="text deleted-log-link"
                  disabled={busy}
                  onclick={() => (deletedLogOpen = true)}
                >
                  Gelöschte Rechnungen ({deletedCount})
                </button>{/if}
              {#if deletedLogOpen}<DeletedInvoicesDialog
                  company={data.company}
                  {busy}
                  ondraft={draftFromDeleted}
                  onclose={() => (deletedLogOpen = false)}
                />{/if}
            {/if}
          </section>
        {:else if invoiceStep === "customer"}
          <PageHeader
            back={draft?.customer.name ? "Zurück zur Rechnung" : "Alle Rechnungen"}
            onback={() => {
              if (draft?.customer.name) invoiceStep = "document";
              else void showInvoiceList();
            }}
            title={draft?.customer.name ? "Anderen Kunden wählen" : "Neue Rechnung"}
            description="An wen geht die Rechnung? Wähle einen gespeicherten Kunden oder lege einen neuen an."
            disabled={navigationLocked || navigationPending}
          />
          <CustomerChooser
            customers={data.customers ?? []}
            bind:customer={prospectiveCustomer}
            {busy}
            onchoose={chooseInvoiceCustomer}
            oncreate={createInvoiceCustomer}
            invoices={data.invoices ?? []}
            ontemplate={chooseInvoiceTemplate}
          />
        {:else if draft}
          <div id="invoice-editor-start"></div>
          <PageHeader
            back={leadsBack(localBackPage) ? "Zurück" : "Alle Rechnungen"}
            onback={leadsBack(localBackPage) ? goBack : showInvoiceList}
            title={draft.number ? `${documentName(draft)} ${draft.number}` : documentName(draft)}
            badge={draftBadge.label}
            badgeClass={draftBadge.class}
            disabled={navigationLocked || navigationPending}
          >
            {#snippet actions()}
              {#if draft?.status === "draft"}<span class="save-state" role="status">
                  {unsaved ? "Ungespeichert" : "Gespeichert"}
                </span><button class="primary" disabled={busy || !unsaved} onclick={saveDraft}>
                  <Icon name="save" size={16} />
                  {busy ? "Wird gespeichert …" : "Speichern"}
                </button>{:else if draft?.id}{#if usableAsTemplate(draft)}<button
                    class="secondary"
                    disabled={busy}
                    title="Neue Rechnung mit heutigem Datum, gleichem Kunden, Positionen und Konditionen"
                    onclick={useInvoiceAsTemplate}
                  >
                    <CopyIcon size={16} aria-hidden="true" /> Erneut schreiben
                  </button>{/if}{#if draft.kind !== "credit-note"}<ReminderButton
                    invoiceID={draft.id}
                    revision={[view, reminderSeen, reminderSent]}
                    busy={busy || paymentsBusy}
                    ondone={(text) => {
                      message = text;
                      reminderSent++;
                      void run(refreshApplicationLists);
                    }}
                    onerror={(text) => (error = text)}
                    onsettings={openMailSettings}
                  />{/if}{/if}
            {/snippet}
          </PageHeader>
          <InvoiceDocument
            bind:this={invoiceDocument}
            {previewPending}
            bind:draft
            company={view?.company ?? data.company}
            disabled={busy || draft.status !== "draft"}
            onchange={schedulePreview}
            onsettings={() => {
              error = "";
              settingsFocusField = "";
              pageSettingsOpen = true;
            }}
            onedittax={() => resolveField("taxTreatment")}
            oneditdesign={() => resolveField("company.design")}
            oneditcompany={() => resolveField("company.name")}
            onchangecustomer={showCustomerStep}
            oneditline={editLines}
            oneditorstatechange={(dirty) => (dialogDirty = dirty)}
            invoices={notCancelled(
              earlierInvoices(
                data.invoices ?? [],
                { id: draft.customerId, name: draft.customer.name },
                draft.id,
                30,
              ),
              data.invoices ?? [],
            )}
            oncorrect={(id) => void startCorrection(id)}
            onchangecorrection={() => void changeCorrection()}
          />
          <InvoiceCompletion
            invoices={data.invoices ?? []}
            onpaymentschange={async () => {
              await refreshApplicationLists();
              if (draft?.id) acceptInvoiceView(await API.OpenInvoice(draft.id));
            }}
            onpaymentbusy={(value) => (paymentsBusy = value)}
            onmailsent={(text) => {
              message = text;
              void run(refreshApplicationLists);
            }}
            onmailsettings={openMailSettings}
            onreminder={() => reminderSeen++}
            reminderRevision={reminderSent}
            {draft}
            {view}
            {busy}
            {previewPending}
            {issuing}
            {exportedPDF}
            {resolveField}
            {deleteDraft}
            {validate}
            {issue}
            {retryExport}
            {openPDF}
            {exportPDF}
            {exportXML}
            {createCorrection}
            onchangecorrection={() => void changeCorrection()}
            {repeatInvoice}
            applyTaxReview={(updated) => {
              draft = updated;
              schedulePreview();
            }}
            markSent={markInvoiceSent}
            savePurchasePrices={saveIssuedPurchasePrices}
            saveSupply={saveAdvanceSupply}
            {createRemainder}
            openAdvance={(id) => void openInvoice({ id } as InvoiceSummary)}
            smallBusiness={Boolean(data?.company.smallBusiness)}
            onstatus={() => resolveField("company.taxStatusUnclear")}
            deleteIssued={() => (deletingInvoice = true)}
          />
          {#if correcting}<CorrectionDialog
              invoice={correcting.invoice}
              balance={correcting.balance}
              current={correcting.current}
              currentGround={correcting.ground}
              {busy}
              onchoose={(purpose, ground) => void chooseCorrection(purpose, ground)}
              onclose={() => (correcting = null)}
            />{/if}
          {#if deletingInvoice && draft.id}<DeleteInvoiceDialog
              invoiceId={draft.id}
              kind={draft.kind}
              ondeleted={invoiceDeleted}
              oncorrection={() => {
                deletingInvoice = false;
                void createCorrection();
              }}
              oncancel={() => (deletingInvoice = false)}
            />{/if}
        {/if}
      {:else if section === "customers"}
        {#if selectedCustomer}
          <PageHeader
            back={localBackPage?.extension ? "Zurück" : "Alle Kunden"}
            onback={() => {
              if (localBackPage) void goBack();
              else selectedCustomerId = "";
            }}
            title={selectedCustomer.name}
            disabled={navigationLocked || navigationPending}
          >
            {#snippet actions()}
              <button
                class="secondary"
                onclick={() => {
                  error = "";
                  editingCustomer = clone(selectedCustomer!);
                }}
                disabled={busy}
              >
                Kundendaten bearbeiten
              </button><button
                class="primary"
                onclick={() => startCustomerInvoice(selectedCustomer!)}
                disabled={busy}
              >
                <Icon name="plus" size={16} /> Neue Rechnung
              </button>
            {/snippet}
          </PageHeader>
          <section class="customer-summary">
            <div>
              <span>Adresse</span>
              <p>
                {selectedCustomer.address.street}<br />
                {#if selectedCustomer.address.additional}{selectedCustomer.address.additional}<br
                  />{/if}
                {selectedCustomer.address.postcode}
                {selectedCustomer.address.city} · {selectedCustomer.address.country}
              </p>
            </div>
            <div>
              <span>Kontakt</span>
              <p>
                {selectedCustomer.contactName || "—"}<br />{selectedCustomer.email ||
                  "Keine E-Mail hinterlegt"}
              </p>
            </div>
            <div>
              <span>Zahlungsziel</span>
              <p>{selectedCustomer.paymentTermDays ?? DEFAULT_PAYMENT_DAYS} Tage</p>
            </div>
          </section>
          <Slot name="customer.related" props={{ customerId: selectedCustomer.id }} />
          <section class="customer-history">
            <ListHeader count={documentCount(customerInvoices)} />
            {#if customerInvoices.length}<InvoiceList
                invoices={customerInvoices}
                balances={paymentOverview?.invoices ?? []}
                onopen={openInvoice}
                {busy}
              />{:else}<div class="empty-state">
                <h2>Noch keine Rechnungen</h2>
                <p>
                  Die Rechnungen dieses Kunden erscheinen hier, sobald du einen Entwurf speicherst.
                </p>
              </div>{/if}
          </section>
        {:else}
          <header class="topbar">
            <div>
              <h1>Kunden</h1>
            </div>
          </header>
          <section class="invoice-dashboard">
            <ActionTiles tiles={customerTileItems} disabled={busy} />
            <ListHeader
              count="{visibleCustomers.length} {visibleCustomers.length === 1 ? 'Kunde' : 'Kunden'}"
              placeholder="Kunden suchen"
              bind:query={customerQuery}
              filter={customerFilterOpen ? "Nur Kunden mit offenen Rechnungen" : ""}
              onclearfilter={() => (customerFilterOpen = false)}
            />
            {#if visibleCustomers.length}<div class="invoice-rows">
                {#each visibleCustomers as c (c.id)}
                  {@const invoices = documentCount(
                    (data.invoices ?? []).filter((i) => i.customerId === c.id),
                  )}
                  {@const open = customerOpen.get(c.id)}
                  <EntryRow
                    title={c.name}
                    subtitle={[c.address.city, c.address.country].filter(Boolean).join(", ")}
                    meta={invoices}
                    tooltip="Kunde öffnen"
                    disabled={busy}
                    onclick={() => {
                      pushPage();
                      selectedCustomerId = c.id;
                    }}
                  >
                    {#snippet status()}
                      {#if open}<PaymentStatus
                          summary={{
                            title: open.overdueCount ? "Überfällig" : "Offen",
                            description: `${amountLabel(open.amount)} offen`,
                            overdue: open.overdueCount > 0,
                          }}
                        />{:else}<span></span>{/if}
                    {/snippet}
                  </EntryRow>
                {/each}
              </div>{:else}<div class="empty-state">
                <h2>{customerQuery ? "Keine Treffer" : "Alle deine Kunden an einem Ort"}</h2>
                <p>
                  {customerQuery
                    ? "Versuche es mit einem anderen Namen oder Ort."
                    : "Lege einen Kunden an, um Rechnungen und Kontaktdaten gemeinsam zu verwalten."}
                </p>
              </div>{/if}
          </section>
        {/if}
      {:else if section === "products"}<header class="topbar">
          <div>
            <h1>Artikel & Leistungen</h1>
          </div>
        </header>
        <section class="invoice-dashboard">
          <ActionTiles tiles={productTileItems} disabled={busy} />
          <ListHeader
            count="{visibleProducts.length} Artikel"
            placeholder="Artikel suchen"
            bind:query={productQuery}
          />
          {#if visibleProducts.length}<div class="invoice-rows">
              {#each visibleProducts as p (p.id)}
                <EntryRow
                  title={p.name}
                  subtitle={p.description}
                  meta={data.company.smallBusiness
                    ? "0 % USt. (Kleinunternehmer)"
                    : `${p.taxRate} % USt.`}
                  amount={amountLabel(p.unitPrice)}
                  tooltip="Artikel bearbeiten"
                  disabled={busy}
                  onclick={() => {
                    error = "";
                    editingProduct = clone(p);
                  }}
                />
              {/each}
            </div>{:else}<div class="empty-state">
              <h2>{productQuery ? "Keine Treffer" : "Leistungen einfach wiederverwenden"}</h2>
              <p>
                {productQuery
                  ? "Versuche es mit einer anderen Bezeichnung."
                  : "Speichere Bezeichnung, Preis und Umsatzsteuer für Positionen, die du oft brauchst. Einzelne Leistungen kannst du auch direkt auf der Rechnung eingeben."}
              </p>
            </div>{/if}
        </section>
      {:else}<SettingsPage
          bind:activeTab={settingsTab}
          back={localBackPage?.document === "invoice"
            ? "Zurück zur Rechnung"
            : localBackPage?.document === "quote"
              ? "Zurück zum Angebot"
              : ""}
          onback={goBack}
          backDisabled={navigationLocked || navigationPending}
          bind:company={data.company}
          bind:settings={data.settings}
          {shopConnected}
          {hasLegacy}
          {busy}
          dirty={settingsChanged()}
          saving={settingsSaving}
          onsave={saveCompany}
          onsectionpending={setPendingSave}
          {chooseExportDirectory}
          {exportBackup}
          {importBackup}
          {checkForUpdates}
          onopenupdate={openUpdater}
          {installLocation}
          onmoveapp={() => (moveAppOpen = true)}
          version={updateStatus.currentVersion}
          onopenbanking={() => navigate("finance", "accounts")}
        />{/if}
    </main>
  </div>
{/if}
{#if pageSettingsOpen && draft && data}<InvoiceSettingsDialog
    {draft}
    company={data.company}
    {busy}
    {error}
    focusField={settingsFocusField}
    onsave={savePageSettings}
    ondirtychange={(dirty) => (dialogDirty = dirty)}
    oncancel={() => (pageSettingsOpen = false)}
    oncompany={() => {
      pageSettingsOpen = false;
      resolveField("company.endpoint");
    }}
  />{/if}
{#if editingLines}<PositionEditor
    lines={editingLines}
    {draft}
    products={data?.products ?? []}
    standardTax={draft?.taxTreatment === "standard"}
    taxTreatment={draft?.taxTreatment}
    mixedTax={draft?.taxTreatment === "mixed"}
    defaultLineTax={data?.company.smallBusiness ? "small-business" : "standard"}
    signedQuantities={draft?.kind === "corrected-invoice"}
    initialIndex={editingLineIndex}
    earlier={draft
      ? earlierInvoices(
          data?.invoices ?? [],
          { id: draft.customerId, name: draft.customer.name },
          draft.id,
        )
      : []}
    loadEarlier={async (id) => (await API.OpenInvoice(id)).draft.lines ?? []}
    onsave={saveLines}
    ondirtychange={(dirty) => (dialogDirty = dirty)}
    oncancel={() => (editingLines = null)}
  />{/if}
{#if editingCustomer}<CustomerDialog
    bind:customer={editingCustomer}
    {busy}
    {error}
    onsave={saveCustomer}
    ondirtychange={(dirty) => (dialogDirty = dirty)}
    ondelete={deleteCustomer}
    onclose={() => (editingCustomer = null)}
  />{/if}
{#if editingProduct}<ProductDialog
    bind:product={editingProduct}
    smallBusiness={Boolean(data?.company.smallBusiness)}
    {busy}
    {error}
    onsave={saveProduct}
    ondirtychange={(dirty) => (dialogDirty = dirty)}
    ondelete={deleteProduct}
    onclose={() => (editingProduct = null)}
  />{/if}
{#if updateDialogOpen}<UpdateDialog
    status={updateStatus}
    systemPackage={installLocation.package}
    onclose={() => (updateDialogOpen = false)}
    onskipped={() => {
      updateDialogOpen = false;
      updateStatus = { ...updateStatus, skipped: true };
    }}
  />{/if}
{#if whatsNew.length && !updateDialogOpen}<ReleaseNotesDialog
    versions={whatsNew}
    trial={whatsNewTrial ? { email: data?.company.email ?? "" } : null}
    onclose={(declined) => {
      whatsNew = [];
      void UpdateAPI.MarkSeen().catch(() => {});
      if (declined) message = trialLaterNote;
    }}
  />{/if}
{#if moveAppOpen}<MoveAppDialog
    location={installLocation}
    {unsaved}
    onclose={() => (moveAppOpen = false)}
  />{/if}
{#if inspection}<XMLInspectionDialog {inspection} onclose={() => (inspection = null)} />{/if}
{#if repeating}<RecurringDialog
    bind:plan={repeating}
    {busy}
    {error}
    takesOverInvoice={Boolean(repeating.id)}
    smallBusiness={Boolean(data?.company.smallBusiness)}
    onsave={saveRepeat}
    onclose={() => (repeating = null)}
  />{/if}
{#if confirmation}
  <FormDialog title={confirmation.title} onclose={() => answerConfirmation("Abbrechen")}>
    <p>{confirmation.message}</p>
    {#snippet footer()}
      <button type="button" class="secondary" onclick={() => answerConfirmation("Abbrechen")}>
        Abbrechen
      </button>
      {#each confirmation?.actions ?? [] as action}
        <button
          type="button"
          class={/verwerfen|löschen|wiederherstellen/i.test(action)
            ? "secondary danger-text"
            : "primary"}
          onclick={() => answerConfirmation(action)}
        >
          {action}
        </button>
      {/each}
    {/snippet}
  </FormDialog>
{/if}
{#if showBusy || cancelFileDialog}<div class="busy" role="status">
    {cancelFileDialog ? "Dateiauswahl geöffnet …" : "Wird verarbeitet …"}
    {#if cancelFileDialog}<button type="button" class="secondary" onclick={cancelFileDialog}>
        Dateiauswahl abbrechen
      </button>{/if}
  </div>{/if}{#if message}<div
    class="toast"
    role="status"
    transition:fly={{ y: 8, duration: nativeWindows ? 120 : 180 }}
  >
    <Icon name="check" size={17} /><span>{message}</span>
    <button aria-label="Hinweis schließen" onclick={() => (message = "")}>
      <Icon name="close" size={17} />
    </button>
  </div>{/if}{#if error && !editingCustomer && !editingProduct && !pageSettingsOpen}<aside
    class="error-notice no-print"
    role="alert"
  >
    <div>
      <strong>{error}</strong>{#if errorDetails}<details class="chevron-toggle">
          <summary>Technische Details</summary>
          <pre>{errorDetails}</pre>
        </details>{/if}
    </div>
    <button aria-label="Fehlermeldung schließen" onclick={() => (error = "")}>
      <Icon name="close" size={18} />
    </button>
  </aside>{/if}
