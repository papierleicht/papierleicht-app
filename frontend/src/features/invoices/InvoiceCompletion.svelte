<script lang="ts">
  import Term from "../../components/Term.svelte";
  import type {
    InvoiceDraft,
    InvoiceSummary,
    InvoiceView,
    PurchaseAssignment,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import InvoicePayments from "../payments/InvoicePayments.svelte";
  import InvoiceReminders from "../reminders/InvoiceReminders.svelte";
  import Icon from "../../components/Icon.svelte";
  import ExportMenu from "./ExportMenu.svelte";
  import InvoiceMail from "./InvoiceMail.svelte";
  import PurchasePrices from "./PurchasePrices.svelte";
  import RemainderInvoice from "./RemainderInvoice.svelte";
  import type {
    RemainderAdvance,
    RemainderTotal,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import * as InvoiceAPI from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import { openAdvancesHint, unsettledAdvances } from "../../lib/remainder";
  import TaxReview from "./TaxReview.svelte";
  import ValidationReport from "../../components/ValidationReport.svelte";
  import MoreMenu, { type MoreMenuItem } from "../../components/MoreMenu.svelte";
  import FileDownIcon from "@lucide/svelte/icons/file-down";
  import FileCodeIcon from "@lucide/svelte/icons/file-code";
  import CopyIcon from "@lucide/svelte/icons/copy";
  import RepeatIcon from "@lucide/svelte/icons/repeat";
  import ReceiptTextIcon from "@lucide/svelte/icons/receipt-text";
  import TrashIcon from "@lucide/svelte/icons/trash";
  import { invoiceFormats } from "../../lib/formats";
  import { amountLabel, dateLabel, statusLabel } from "../../lib/format";
  import { chargesAsSmallBusiness, reverseChargeHint } from "../../lib/taxReview";
  import { sentAtLabel } from "../../lib/mail";
  import { correctionReasons, documentLabel } from "../../lib/tax";
  import Slot from "../../editions/Slot.svelte";
  let {
    onpaymentschange = async () => {},
    onpaymentbusy = (_busy: boolean) => {},
    onmailsent = (_message: string) => {},
    onmailsettings = () => {},
    onreminder = () => {},
    reminderRevision = 0,
    draft,
    badge = { label: statusLabel(draft.status), class: draft.status },
    view,
    busy,
    previewPending,
    issuing,
    exportedPDF,
    resolveField,
    deleteDraft,
    validate,
    issue,
    retryExport,
    openPDF,
    exportPDF,
    exportXML,
    createCorrection,
    useInvoiceAsTemplate,
    repeatInvoice,
    applyTaxReview,
    markSent,
    deleteIssued,
    savePurchasePrices = () => {},
    saveSupply = async () => false,
    createRemainder = async () => false,
    openAdvance = () => {},
    smallBusiness = false,
    onstatus = () => {},
    invoices = [],
  }: {
    /** All invoices, to compare dates and see whether this one went out. */
    invoices?: InvoiceSummary[];
    onpaymentschange?: () => Promise<void>;
    onpaymentbusy?: (busy: boolean) => void;
    onmailsent?: (message: string) => void;
    onmailsettings?: () => void;
    /** A reminder was recorded in the section below the invoice. */
    onreminder?: () => void;
    /** Changes when one was recorded from the top row. */
    reminderRevision?: number;
    draft: InvoiceDraft;
    /** What the badge of the issued invoice says. */
    badge?: { label: string; class: string };
    view: InvoiceView | null;
    busy: boolean;
    previewPending: boolean;
    issuing: boolean;
    exportedPDF: string;
    resolveField: (field: string) => void;
    deleteDraft: () => void;
    validate: () => void;
    issue: (format?: "default" | "xml") => void;
    retryExport: () => void;
    openPDF: () => void;
    exportPDF: () => void;
    exportXML: () => void;
    createCorrection: () => void;
    useInvoiceAsTemplate: () => void;
    repeatInvoice: () => void;
    applyTaxReview: (draft: InvoiceDraft) => void;
    /** Notes or withdraws that the invoice was sent outside the app. */
    markSent: (sent: boolean) => void;
    deleteIssued: () => void;
    /** Records purchase prices of Differenzbesteuerung items, by line ID. */
    /** The company profile names § 19 UStG. */
    smallBusiness?: boolean;
    /** Leads to the tax status of the company. */
    onstatus?: () => void;
    /** Records when the supply of an advance invoice was made. */
    saveSupply?: (on: string) => Promise<boolean>;
    /** Creates the draft of a remainder invoice over the chosen advances. */
    createRemainder?: (ids: string[], totals: RemainderTotal[]) => Promise<boolean>;
    /** Opens an advance invoice, where "Rest abrechnen" is. */
    openAdvance?: (id: string) => void;
    savePurchasePrices?: (prices: Record<string, PurchaseAssignment>) => Promise<void> | void;
  } = $props();
  const selectedFormat = $derived(invoiceFormats.find((format) => format.id === draft.profile));
  const isXRechnung = $derived(draft.profile.startsWith("xrechnung-"));
  // A passed check is one line in the text, not a box of its own.
  const passed = $derived(view?.validation.state === "valid" && !previewPending);
  // Reminders follow the open balance, so they reload after payment changes.
  let paymentRevision = $state(0);
  // A write-off revoked under "Rest abrechnen" changes the payments from outside.
  let revokeRevision = $state(0);
  // A mail from the app already counts as sent, so the note would only add noise.
  let mailed = $state(false);
  const sent = $derived(
    Boolean(draft.markedSentAt || invoices.find((item) => item.id === draft.id)?.sentAt),
  );
  // The latest issued invoice dated after this draft; an earlier date deserves a look.
  const laterInvoice = $derived(
    invoices
      .filter(
        (item) =>
          item.status !== "draft" && item.id !== draft.id && item.issueDate > draft.issueDate,
      )
      .sort((a, b) => b.issueDate.localeCompare(a.issueDate))[0],
  );
  // A new invoice for a customer with open advances may be meant as the rest: it
  // points to "Rest abrechnen", so the advances are not billed a second time.
  let openAdvances = $state<RemainderAdvance[]>([]);
  // Only who the invoice goes to matters, so typing in a line does not ask again.
  const openAdvancesKey = $derived(
    [
      draft.status,
      draft.kind,
      draft.advancePayment,
      draft.finalBilling ? "final" : "",
      draft.correctsInvoiceId,
      draft.customer.id,
      draft.customer.name,
      draft.currency,
    ].join("\u0000"),
  );
  $effect(() => {
    void openAdvancesKey;
    if (draft.status !== "draft") {
      openAdvances = [];
      return;
    }
    const current = $state.snapshot(draft) as InvoiceDraft;
    let alive = true;
    const timer = setTimeout(() => {
      InvoiceAPI.OpenAdvances(current).then(
        (list) => {
          if (alive) openAdvances = unsettledAdvances(list ?? []);
        },
        () => {
          if (alive) openAdvances = [];
        },
      );
    }, 300);
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  });
  const openAdvancesText = $derived(openAdvancesHint(draft.customer.name, openAdvances));
  const prepaid = $derived(Number(draft.prepaidAmount || "0") > 0);
  const fullyPrepaid = $derived(prepaid && view !== null && Number(view.totals.due) === 0);
  // Follow-up tasks of an issued invoice: one "Mehr" button next to "PDF öffnen".
  const moreItems = $derived.by((): MoreMenuItem[] => [
    {
      id: "save-pdf",
      icon: FileDownIcon,
      label: "PDF speichern unter …",
      hint: "Eine zusätzliche Kopie an einem Ort deiner Wahl.",
      disabled: !view?.xml,
      onclick: exportPDF,
    },
    {
      id: "save-xml",
      icon: FileCodeIcon,
      label: "XML speichern unter …",
      hint: "Nur die Rechnungsdaten, etwa für ein Rechnungsportal.",
      disabled: !view?.xml,
      onclick: () => exportXML(),
    },
    {
      id: "template",
      icon: CopyIcon,
      label: "Als Vorlage verwenden",
      hint: "Neue Rechnung mit heutigem Datum, Kunde, Positionen und Konditionen.",
      onclick: useInvoiceAsTemplate,
    },
    ...(draft.kind === "invoice"
      ? [
          {
            id: "repeat",
            icon: RepeatIcon,
            label: draft.recurringId ? "Dauerrechnung anpassen" : "Regelmäßig wiederholen",
            hint: draft.recurringId
              ? "Übernimmt Positionen und Preise für die nächsten Entwürfe."
              : "Legt zu jedem Termin einen Entwurf zur Prüfung an, etwa für Hosting.",
            onclick: repeatInvoice,
          },
          {
            id: "correction",
            icon: ReceiptTextIcon,
            label: "Stornieren oder korrigieren",
            hint:
              draft.finalBilling?.mode === "remainder"
                ? "Legt eine Korrekturgutschrift als Entwurf an. Stornierst du die Restrechnung ganz, sind ihre Anzahlungsrechnungen wieder frei. Sinkt nur der Preis, bleiben sie abgerechnet."
                : "Legt eine Korrekturgutschrift als Entwurf an, mit Bezug auf diese Rechnung, ganz oder teilweise.",
            onclick: createCorrection,
          },
        ]
      : []),
    {
      id: "delete",
      icon: TrashIcon,
      danger: true,
      label: `${documentLabel(draft.kind)} löschen …`,
      hint: "Nur solange du sie niemandem geschickt hast. Die Nummer bleibt gesperrt.",
      onclick: deleteIssued,
    },
  ]);
</script>

<section
  id="invoice-completion"
  class="no-print {draft.status === 'draft'
    ? 'invoice-completion'
    : 'issued-completion card-stack'}"
>
  {#if draft.status === "draft" && draft.sourceTaxes?.length}<p class="shop-notice">
      Die Umsatzsteuer übernimmt die App aus dem Shop, solange du die Positionen nicht änderst. Der
      Shop rundet jede Position einzeln, deshalb weicht sie um wenige Cent von der Berechnung je
      Steuersatz ab, und die Rechnung passt zum bezahlten Betrag.
    </p>{/if}
  {#if prepaid}<p class="shop-notice">
      Bereits im Shop bezahlt: {amountLabel(draft.prepaidAmount || "0")}.
      {#if fullyPrepaid}Es ist nichts mehr offen.{/if}
      {#if fullyPrepaid && draft.status === "draft"}Beim Ausstellen trägt die App die Zahlung ins
        Zahlungsbuch ein.{/if}
    </p>{/if}
  {#if draft.finalBilling?.mode === "remainder"}<p class="correction-reference">
      Restrechnung zu {(draft.finalBilling.advances ?? [])
        .map((a) => a.number || "einer Anzahlungsrechnung")
        .join(", ")}. Sie nennt nur den Rest nach den Anzahlungen. {draft.status === "draft"
        ? "Die Anzahlungen gelten erst als abgerechnet, wenn du sie ausstellst."
        : "Die Anzahlungsrechnungen bleiben unverändert erhalten."}
    </p>{/if}
  {#if draft.precedingInvoiceNumber}<p class="correction-reference">
      Korrektur zu Rechnung {draft.precedingInvoiceNumber} vom {dateLabel(
        draft.precedingInvoiceDate ?? "",
      )}. {draft.status === "draft"
        ? "Die Korrektur gilt erst, wenn du sie ausstellst."
        : "Die ursprüngliche Rechnung bleibt unverändert erhalten."}
    </p>{/if}
  {#if draft.status === "draft" && draft.kind === "credit-note" && draft.precedingInvoiceNumber}
    <div class="correction-reason" role="radiogroup" aria-labelledby="correction-reason-title">
      <strong id="correction-reason-title">Warum korrigierst du die Rechnung?</strong>
      {#each correctionReasons as reason (reason.id)}
        <label>
          <input
            type="radio"
            name="correction-reason"
            value={reason.id}
            checked={draft.correctionReason === reason.id}
            onchange={() => applyTaxReview({ ...draft, correctionReason: reason.id })}
          /><span>{reason.label}<small>{reason.effect}</small></span>
        </label>
      {/each}
      {#if !draft.correctionReason}<small>
          Ohne Auswahl zählt eine <Term id="gutschrift">Gutschrift</Term> über den vollen Betrag im ursprünglichen
          Zeitraum, eine teilweise im Zeitraum der Gutschrift.
        </small>{/if}
    </div>
  {/if}
  {#if draft.status === "draft"}
    <header class="completion-heading">
      <div>
        <h2>{documentLabel(draft.kind)} prüfen und ausstellen</h2>
        <p>Beim Ausstellen wird die {documentLabel(draft.kind)} festgeschrieben:</p>
        <ul class="fixed-on-issue">
          <li>
            <strong>Nummer {draft.number || ""} und Rechnungsdatum.</strong>
            {draft.automaticNumber
              ? "Bis dahin ist die Nummer vorläufig, ein Klick auf sie wählt einen anderen Nummernkreis."
              : "Die App prüft dann noch einmal, dass deine eigene Nummer frei ist."}
          </li>
          <li>
            <strong>Kunde, Positionen und Beträge.</strong>
            Danach lässt sich die {documentLabel(draft.kind)} nicht mehr bearbeiten, nur per Stornorechnung
            oder Rechnungskorrektur ändern.
          </li>
          <li>
            <strong>Die E-Rechnung.</strong>
            {isXRechnung
              ? "Die App speichert die XRechnung-XML und die passende PDF im Exportordner."
              : "Die App speichert die PDF mit den eingebetteten Daten im Exportordner."}
          </li>
        </ul>
        <p>Einen unvollständigen Entwurf kannst du speichern und später weitermachen.</p>
        {#if passed}<p class="check-passed">
            <strong>✓ Prüfung bestanden.</strong> Kontrolliere noch Empfänger, Leistungen und Beträge.
          </p>{/if}
      </div>
    </header>
    {#if !passed}<ValidationReport
        result={view?.validation}
        pending={previewPending}
        onresolve={resolveField}
      />{/if}
    <TaxReview
      {draft}
      {busy}
      onapply={applyTaxReview}
      onsettings={() => resolveField("taxTreatment")}
    />
    {#if chargesAsSmallBusiness(draft, smallBusiness)}<aside class="completion-hint">
        <p>
          Diese Rechnung weist Umsatzsteuer aus, im Profil bist du aber Kleinunternehmer. Die <Term
            id="umsatzsteuer-ausweisen"
          >
            ausgewiesene Steuer
          </Term> schuldest du in der Regel dem Finanzamt. Prüfe, ob dein Status noch stimmt und ob du
          dafür eine Voranmeldung abgeben musst. Die App rechnet diese Steuer erst ein, wenn du den Status
          änderst.
        </p>
        <button class="secondary" disabled={busy} onclick={onstatus}>Status prüfen</button>
      </aside>{/if}
    {#if reverseChargeHint(draft)}<aside class="completion-hint">
        <p>
          Dein Kunde sitzt in einem anderen EU-Land und hat eine USt-IdNr. Bei sonstigen Leistungen
          an Unternehmen schuldet dann in der Regel der Kunde die Steuer, bei Warenlieferungen kann
          die Lieferung steuerfrei sein. Ob das hier zutrifft, entscheidest du.
        </p>
        <button class="secondary" disabled={busy} onclick={() => resolveField("taxTreatment")}>
          Steuerfall ansehen
        </button>
      </aside>{/if}
    {#if openAdvancesText}<aside class="completion-hint">
        <p>{openAdvancesText}</p>
        <div class="hint-actions">
          {#each openAdvances as advance (advance.id)}<button
              class="secondary"
              disabled={busy}
              onclick={() => openAdvance(advance.id)}
            >
              {advance.number} öffnen
            </button>{/each}
        </div>
      </aside>{/if}
    {#if laterInvoice}<aside class="completion-hint">
        <p>
          Das Rechnungsdatum {dateLabel(draft.issueDate)} liegt vor deiner Rechnung {laterInvoice.number}
          vom {dateLabel(laterInvoice.issueDate)}. Prüfe das Datum, bevor du ausstellst.
        </p>
      </aside>{/if}
    <footer class="completion-actions">
      <div class="draft-actions">
        {#if draft.id}<button class="danger-text" onclick={deleteDraft} disabled={busy}>
            Entwurf löschen
          </button>{/if}
        <button class="secondary" onclick={validate} disabled={busy}>
          <Icon name="checkFile" size={16} /> Erneut prüfen
        </button>
      </div>
      <div class="issue-action">
        {#if !passed}<span>
            {previewPending
              ? "Änderungen werden geprüft …"
              : "Ergänze die oben genannten Angaben. Einen Entwurf kannst du jederzeit speichern."}
          </span>{/if}
        <div class="issue-split">
          <button
            class="primary issue-button"
            onclick={() => issue()}
            disabled={busy || previewPending || view?.validation.state !== "valid"}
          >
            {issuing ? "Wird ausgestellt …" : documentLabel(draft.kind) + " verbindlich ausstellen"}
          </button>
          <ExportMenu
            disabled={busy || previewPending || view?.validation.state !== "valid"}
            onxml={() => issue("xml")}
          />
        </div>
      </div>
    </footer>
  {:else}
    <div class="sheet-card issued-card">
      <header class="issued-heading">
        <div>
          <h2>
            {documentLabel(draft.kind)} ausgestellt
          </h2>
          <p role="status">{draft.number} · Endgültig gespeichert</p>
        </div>
        <span class="badge {badge.class}">{badge.label}</span>
      </header>
      <div class="issued-downloads">
        <div>
          <h3>{selectedFormat?.label ?? "E-Rechnung exportieren"}</h3>
          <p>
            {isXRechnung
              ? "Die XRechnung-XML ist bereit für den Versand oder das Rechnungsportal. Die zusätzlich erzeugte PDF enthält dieselbe XML als Anhang."
              : "Die PDF, die beim Ausstellen erzeugt wurde, enthält die eingebetteten Rechnungsdaten und ist bereit für den Versand."}
          </p>
        </div>
        <div class="document-actions">
          {#if view?.export.error}<button class="primary" onclick={retryExport} disabled={busy}>
              <Icon name="refresh" size={16} /> Export wiederholen
            </button>{:else}<button class="primary" onclick={openPDF} disabled={busy || !view?.xml}>
              <Icon name="open" size={16} /> PDF öffnen
            </button>{/if}
          <MoreMenu items={moreItems} disabled={busy} title="Weitere Rechnungsaktionen" />
        </div>
        {#if draft.id}<InvoiceMail
            invoiceId={draft.id}
            {busy}
            onsent={onmailsent}
            onsettings={onmailsettings}
            onmailed={(sent) => (mailed = sent)}
          />{/if}
        {#if draft.markedSentAt}
          <div class="sent-mark">
            <p role="status">
              <Icon name="check" size={15} /> Als verschickt markiert am {sentAtLabel(
                draft.markedSentAt,
              )}.
            </p>
            <button class="text" disabled={busy} onclick={() => markSent(false)}>
              Markierung zurücknehmen
            </button>
          </div>
        {:else if !mailed}
          <div class="sent-mark">
            <p>Selbst verschickt, etwa mit deinem E-Mail-Programm?</p>
            <button class="text" disabled={busy} onclick={() => markSent(true)}>
              Als verschickt markieren
            </button>
          </div>
        {/if}
        {#if view?.export.error}<p class="export-error" role="alert">
            {view.export.error}
          </p>{/if}
        {#if exportedPDF}<p class="export-result" role="status">
            Gespeichert: {exportedPDF}
          </p>{/if}
        {#if view?.export.xmlPath}<p class="export-result">
            XML: {view.export.xmlPath}
          </p>{/if}
      </div>
    </div>
    {#if view?.validation.state === "valid"}<div class="detail-list">
        <details>
          <summary>
            <span class="detail-title">Technische Prüfung</span><span class="detail-state good">
              Bestanden
            </span>
          </summary>
          <p>Die gespeicherte E-Rechnung entspricht den unterstützten Format- und Rechenregeln.</p>
        </details>
      </div>{:else}<ValidationReport result={view?.validation} />{/if}
    <PurchasePrices {draft} {busy} onsave={savePurchasePrices} />
    <Slot name="invoice.view.aside" props={{ invoice: draft, totals: view?.totals ?? null }} />
    {#key revokeRevision}<InvoicePayments
        invoiceID={draft.id}
        onchanged={async () => {
          await onpaymentschange();
          paymentRevision++;
        }}
        onbusychange={onpaymentbusy}
        oncorrection={draft.kind === "credit-note" ? undefined : createCorrection}
      />{/key}
    <!-- An advance is paid first and billed later, so the payments come first. -->
    <RemainderInvoice
      {draft}
      {busy}
      oncreate={createRemainder}
      onrevoked={async () => {
        await onpaymentschange();
        paymentRevision++;
        revokeRevision++;
      }}
      onsavesupply={saveSupply}
    />
    {#if draft.kind !== "credit-note"}<InvoiceReminders
        invoiceID={draft.id}
        unsent={!sent}
        revision={paymentRevision + reminderRevision}
        onbusychange={onpaymentbusy}
        {onmailsettings}
        onrecorded={onreminder}
      />{/if}
  {/if}
</section>

<style>
  .fixed-on-issue {
    display: grid;
    gap: 2px;
    margin: 6px 0 0;
    padding-left: 20px;
    color: var(--theme-muted);
    font-size: 12px;
    line-height: 1.5;
  }
  .fixed-on-issue strong {
    color: var(--theme-text);
  }
  .check-passed strong,
  strong.check-passed {
    color: var(--theme-success-text);
  }
  .completion-hint {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 16px;
    align-items: center;
    justify-content: space-between;
    margin: 0 24px 16px;
    padding: 12px 14px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface-muted);
    font-size: 13px;
    line-height: 1.5;
  }
  .completion-hint p {
    flex: 1 1 320px;
    margin: 0;
  }
  .hint-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .shop-notice {
    margin: 0;
    padding: 16px 24px;
    background: var(--theme-success-bg);
    color: var(--theme-success-text);
    font-size: 13px;
    line-height: 1.5;
  }
</style>
