<script lang="ts">
  import Term from "../../components/Term.svelte";
  import DateField from "../../components/DateField.svelte";
  import { onMount, tick, untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { Expense } from "../../../bindings/papierleicht.de/core/store/models";
  import type {
    CashNotice,
    LegacyMatch,
    PaymentBooking,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import type { Category } from "../../../bindings/papierleicht.de/core/taxforms/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import UsefulLifeField from "./UsefulLifeField.svelte";
  import Notice from "../../components/Notice.svelte";
  import ProofChoice from "../../components/ProofChoice.svelte";
  import ProofRows from "../../components/ProofRows.svelte";
  import Icon from "../../components/Icon.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import Slot from "../../editions/Slot.svelte";
  import { amountLabel, dateLabel, localToday } from "../../lib/format";
  import { encodeInvoiceFile } from "../../lib/received";
  import {
    assetTerm,
    assetTreatment,
    attachmentAccept,
    attachmentType,
    intraCommunityHint,
    isIntraCommunity,
    isReverseCharge,
    normalizeAmount,
    paidOptions,
    reverseChargeHint,
    specialTaxRates,
    splitGross,
    suggestsIntraCommunity,
    taxRates,
  } from "../../lib/expenses";
  import { overAssignedHint } from "../../lib/incomes";
  import { isMail, mailAttachmentHint, mailPartner } from "../../lib/mailFile";
  import { needsInvoice, selfProofHints } from "../../lib/selfProof";
  import {
    isEInvoice,
    legacyOffers,
    suggestFromLegacy,
    suggestFromPDF,
    suggestFromReceived,
  } from "../../lib/readDocument";
  import type { TextSuggestion } from "../../../bindings/papierleicht.de/core/service/models";

  let {
    initial,
    categories,
    smallBusiness = false,
    onclose,
    onsaved,
    ondelete,
    onopenfile,
    file: given = null,
    onlater,
  }: {
    /** Prefilled values, e.g. from a bank booking; an ID edits a receipt. */
    initial: Partial<Expense>;
    categories: Category[];
    smallBusiness?: boolean;
    onclose: () => void;
    onsaved: (expense: Expense) => void;
    /** Offered for a saved receipt. */
    ondelete?: () => void;
    /** Offered when the receipt has a file attached. */
    onopenfile?: () => void;
    /** The document this receipt is recorded for. */
    file?: File | null;
    /** Only keeps the file, to record the amounts later. */
    onlater?: () => void;
  } = $props();

  const start = untrack(() => initial);
  const today = localToday();
  const cancelled = !!start.cancelledAt;
  const locked = !!start.locked;
  // A closed receipt only takes its missing file; a cancelled one nothing.
  const frozen = cancelled || locked;
  const canSave = !cancelled && (!locked || !start.fileSum);
  // No preset dates: receipts are rarely recorded on their own day.
  let date = $state(start.date || "");
  let supplier = $state(start.supplier ?? "");
  let category = $state(start.category ?? "");
  let gross = $state(start.gross ? start.gross.replace(".", ",") : "");
  let taxRate = $state(start.taxRate || (untrack(() => smallBusiness) ? "none" : "19"));
  let reducedGross = $state(start.reducedGross ? start.reducedGross.replace(".", ",") : "");
  let paid = $state(start.id && !start.paidDate ? "open" : start.paidWith || "bank");
  let paidDate = $state(start.paidDate || "");
  let advance = $state(!!start.advance);
  // No preset useful life: a wrong one would write off the whole price at once.
  let years = $state(start.years || 0);
  let note = $state(start.note ?? "");
  let documentNumber = $state(start.documentNumber ?? "");
  let currency = $state(start.currency ?? "");
  let foreign = $state(!!start.currency);
  let originalGross = $state(start.originalGross ? start.originalGross.replace(".", ",") : "");
  let file = $state<File | null>(null);
  let pdf = $state("");
  let selfProof = $state(!!start.selfProof);
  let proofReason = $state(start.proofReason ?? "");
  // What the app read from the chosen document, for the user to check.
  let readNote = $state("");
  let mailHint = $state("");
  let reading = 0;
  // A new expense starts with its document; the form shows once it was read.
  let step = $state<"source" | "reading" | "form">(
    start.id || start.receivedId ? "form" : untrack(() => given) ? "reading" : "source",
  );
  let form = $state<HTMLFieldSetElement>();
  async function showForm() {
    step = "form";
    await tick();
    const empty = [...(form?.querySelectorAll<HTMLInputElement>("input, select") ?? [])].find(
      (field) => field.required && !field.value && !field.readOnly,
    );
    empty?.focus();
  }
  async function useFile(chosen: File) {
    step = "reading";
    await takeFile(chosen);
    await showForm();
  }
  async function useArchive(match: LegacyMatch) {
    step = "reading";
    await useLegacy(match);
    await showForm();
  }
  function changeSource() {
    reading++;
    file = null;
    pdf = "";
    readNote = "";
    mailHint = "";
    takeBack();
    legacy = null;
    selfProof = false;
    step = "source";
  }
  // Text of a PDF without invoice data only fills what is still empty.
  let taxChosen = $state(!!start.id);
  // Another document takes back what the first one filled in, unless changed since.
  let filledIn: (() => void)[] = [];
  function takeBack() {
    for (const undo of filledIn) undo();
    filledIn = [];
  }
  function fill(value: string, get: () => string, set: (value: string) => void) {
    set(value);
    filledIn.push(() => {
      if (get() === value) set("");
    });
  }
  const fillNumber = (v: string) =>
    fill(
      v,
      () => documentNumber,
      (x) => (documentNumber = x),
    );
  const fillDate = (v: string) =>
    fill(
      v,
      () => date,
      (x) => (date = x),
    );
  const fillSupplier = (v: string) =>
    fill(
      v,
      () => supplier,
      (x) => (supplier = x),
    );
  const fillGross = (v: string) =>
    fill(
      v.replace(".", ","),
      () => gross,
      (x) => (gross = x),
    );
  function fillTax(rate: string) {
    const before = taxRate;
    taxRate = rate;
    taxChosen = true;
    filledIn.push(() => {
      if (taxRate !== rate) return;
      taxRate = before;
      taxChosen = false;
    });
  }
  function applyText(found: TextSuggestion | null) {
    if (!found) return;
    const filled: string[] = [];
    if (found.number && !documentNumber) {
      fillNumber(found.number);
      filled.push("Nummer");
    }
    if (found.date && !date) {
      fillDate(found.date);
      filled.push("Datum");
    }
    if (found.partner && !supplier) {
      fillSupplier(found.partner);
      filled.push("Einkauf bei");
    }
    if (found.gross && !gross) {
      fillGross(found.gross);
      filled.push("Betrag");
    }
    // A small business deducts no input tax, but owes the tax on an acquisition.
    if (found.taxRate && !taxChosen && (!smallBusiness || isIntraCommunity(found.taxRate))) {
      fillTax(found.taxRate);
      filled.push("Umsatzsteuer");
    }
    if (filled.length) readNote = `Aus dem PDF gelesen, bitte prüfen: ${filled.join(", ")}.`;
    if (found.side === "outgoing")
      readNote =
        `${readNote} Das PDF sieht nach einer eigenen Rechnung aus, also nach einer Einnahme.`.trim();
  }
  async function takeFile(chosen: File) {
    file = chosen;
    takeBack();
    if (!locked) selfProof = false;
    readNote = "";
    mailHint = "";
    pdf = "";
    const current = ++reading;
    try {
      if (isMail(chosen.name)) {
        const mail = await API.ReadMail(await encodeInvoiceFile(chosen));
        if (current !== reading) return;
        mailHint = mailAttachmentHint(mail, "out");
        if (frozen) return;
        if (!supplier) fillSupplier(mailPartner(mail));
        if (!date) fillDate(mail.date);
        if (!note)
          fill(
            mail.subject,
            () => note,
            (x) => (note = x),
          );
      } else if (/\.pdf$/i.test(chosen.name)) {
        const encoded = await encodeInvoiceFile(chosen);
        if (current !== reading) return;
        pdf = encoded;
        if (frozen) return;
        const found = await suggestFromPDF(encoded);
        if (current !== reading) return;
        applyText(found);
        // The list has looked at its file already.
        if (chosen !== given && (await isEInvoice(chosen.name, encoded)) && current === reading)
          mailHint =
            "Das ist eine E-Rechnung. Füge sie besser unter „Belege“ über „Prüfen & hinzufügen“ ein. Dann prüft die App sie.";
      }
    } catch (cause) {
      if (current === reading && isMail(chosen.name))
        mailHint = serviceErrorMessage(cause, "Die E-Mail ließ sich nicht lesen.");
    }
  }
  // A document of the legacy archive can prove a new receipt.
  let legacy = $state<LegacyMatch | null>(null);
  let takesLegacy = $state(false);
  onMount(() => {
    if (given) void useFile(given);
    if (start.id) return;
    if (!start.receivedId) void legacyOffers("incoming").then((offers) => (takesLegacy = offers));
    else {
      const current = ++reading;
      void suggestFromReceived(start.receivedId).then((found) => {
        if (current === reading) applyText(found);
      });
    }
  });
  async function useLegacy(match: LegacyMatch) {
    const doc = match.document;
    selfProof = false;
    readNote = "";
    const current = ++reading;
    if (doc.partner) fillSupplier(doc.partner);
    if (doc.number) fillNumber(doc.number);
    if (doc.date) fillDate(doc.date);
    if (doc.gross && !linked) fillGross(doc.gross);
    if (match.taxRate && !smallBusiness) fillTax(match.taxRate);
    if (doc.gross) return;
    const found = await suggestFromLegacy(doc.id);
    if (current === reading && legacy?.document.id === doc.id) applyText(found);
  }
  let busy = $state(false);
  let error = $state("");

  const chosen = $derived(categories.find((c) => c.id === category));
  const split = $derived(splitGross(gross, taxRate, reducedGross));
  const linked = $derived(!!start.bookingId);
  const hasDocument = $derived(
    !!file || !!legacy || !!start.fileSum || !!start.legacyId || !!start.receivedId,
  );
  const proofHints = $derived(
    selfProofHints({
      side: "out",
      category,
      gross: Number(normalizeAmount(gross)),
      taxRate,
      linked,
      smallBusiness,
    }),
  );
  const noInvoice = $derived(
    !frozen &&
      !hasDocument &&
      (!!split || selfProof) &&
      needsInvoice({ side: "out", taxRate, smallBusiness }),
  );
  const tooMuch = $derived(
    legacy ? overAssignedHint(legacy.document.gross, legacy.paid, normalizeAmount(gross)) : "",
  );
  // Only tax that goes into the Voranmeldung can wait for the payment.
  const taxed = $derived(
    !!split && (isReverseCharge(taxRate) || (!smallBusiness && split.tax > 0)),
  );

  // A saved receipt paid by bank, or still open, can take its bank booking here.
  const awaitsBooking =
    !!start.id && !frozen && !start.bookingId && (!start.paidDate || start.paidWith === "bank");
  let bookings = $state<PaymentBooking[]>([]),
    bookingsLoaded = $state(false);
  onMount(() => {
    if (!awaitsBooking) return;
    void API.BookingsForExpense(start.id!)
      .then((list) => (bookings = list ?? []))
      .catch(() => (bookings = []))
      .finally(() => (bookingsLoaded = true));
  });
  async function assignBooking(id: string) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      onsaved(await API.AssignBookingToExpense(id, start.id!));
    } catch (cause) {
      error = serviceErrorMessage(cause, "Der Bankumsatz konnte nicht zugeordnet werden.");
    } finally {
      busy = false;
    }
  }

  // Paid in cash, the receipt may reach a cash limit. The hint follows the
  // form and never blocks saving.
  let cashLimit = $state<CashNotice | null>(null),
    cashVersion = 0;
  $effect(() => {
    const request =
      paid === "cash" && !cancelled
        ? { ...(start as Expense), gross: normalizeAmount(gross), paidWith: "cash", paidDate }
        : null;
    const v = ++cashVersion;
    if (!request?.gross || !request.paidDate) {
      cashLimit = null;
      return;
    }
    const timer = setTimeout(() => {
      API.ExpenseCashLimit(request as Expense)
        .then((n) => {
          if (v === cashVersion) cashLimit = n;
        })
        .catch(() => {
          if (v === cashVersion) cashLimit = null;
        });
    }, 250);
    return () => clearTimeout(timer);
  });

  // A receipt that looks like one already recorded (a till receipt typed in
  // twice) is saved only on a second click; changing it asks again.
  let similar = $state<Expense[]>([]),
    similarKey = $state(""),
    similarNote = $state<HTMLDivElement>();
  const duplicateKey = () =>
    [supplier.trim(), date, normalizeAmount(gross), documentNumber.trim()].join("|");
  const warned = $derived(similar.length > 0 && similarKey === duplicateKey());
  const startKey = untrack(() =>
    [
      start.supplier?.trim() ?? "",
      start.date ?? "",
      start.gross ?? "",
      start.documentNumber ?? "",
    ].join("|"),
  );
  async function looksRecorded(amount: string): Promise<boolean> {
    const key = duplicateKey();
    if (key === startKey || (similarKey === key && similar.length)) return false;
    const found = await API.SimilarExpenses({
      ...(start as Expense),
      supplier,
      date,
      gross: amount,
      documentNumber,
    });
    similar = found ?? [];
    similarKey = key;
    if (!similar.length) return false;
    // The note sits below the form; at the bottom of a short window it
    // would stay out of sight.
    await tick();
    similarNote?.scrollIntoView({ block: "center" });
    return true;
  }

  async function save() {
    if (busy || step !== "form") return;
    error = "";
    const amount = normalizeAmount(gross);
    if (!amount) {
      error = "Gib den Betrag ein, der auf dem Beleg steht.";
      return;
    }
    if (category === "asset" && !years) {
      error = "Gib an, wie lange du die Anschaffung nutzt.";
      return;
    }
    if (taxRate === "mixed" && !split) {
      error =
        "Gib an, welcher Teil des Betrags mit 7 % besteuert ist. Er muss kleiner sein als der Gesamtbetrag.";
      return;
    }
    if (selfProof && !note.trim()) {
      error = "Schreib in die Notiz, wofür das war. Ohne Beleg ist diese Angabe nötig.";
      return;
    }
    busy = true;
    try {
      if (await looksRecorded(amount)) return;
      let encoded = "";
      let attachmentName = start.attachmentName ?? "";
      let type = start.attachmentType ?? "";
      if (file) {
        type = attachmentType(file.name);
        if (!type)
          throw new Error("Hänge ein PDF, ein Foto (JPG, PNG, HEIC) oder eine E-Mail (.eml) an.");
        if (file.size > 10 * 1024 * 1024)
          throw new Error("Die Datei ist größer als 10 MB. Wähle eine kleinere Datei.");
        encoded = await encodeInvoiceFile(file);
        attachmentName = file.name;
      }
      const saved = await API.SaveExpense({
        expense: {
          ...(start as Expense),
          date,
          supplier,
          category,
          gross: amount,
          taxRate,
          reducedGross: taxRate === "mixed" ? normalizeAmount(reducedGross) : "",
          paidWith: paid === "open" ? "bank" : paid,
          paidDate: paid === "open" ? "" : paidDate,
          advance: taxed && advance,
          years: category === "asset" ? years : 0,
          note,
          documentNumber,
          currency,
          originalGross: currency ? normalizeAmount(originalGross) : "",
          attachmentName,
          attachmentType: type,
          legacyId: legacy?.document.id ?? start.legacyId ?? "",
          selfProof,
          proofReason: selfProof ? proofReason : "",
        },
        file: encoded,
      });
      onsaved(saved);
    } catch (cause) {
      error = serviceErrorMessage(
        cause,
        "Der Beleg konnte nicht gespeichert werden. Versuche es noch einmal.",
      );
    } finally {
      busy = false;
    }
  }
</script>

<FormDialog
  title={start.id ? `Beleg ${start.number ?? ""}`.trim() : "Ausgabe erfassen"}
  {busy}
  {error}
  description={step === "source" ? "Womit belegst du die Ausgabe?" : ""}
  {onclose}
  onsubmit={save}
>
  {#if step === "source"}<ProofChoice
      accept={attachmentAccept}
      archive={takesLegacy ? "incoming" : null}
      bookingId={start.bookingId ?? ""}
      bind:picked={legacy}
      onfile={(chosen) => void useFile(chosen)}
      onarchive={(match) => void useArchive(match)}
      onlater={() => void showForm()}
      onself={() => {
        selfProof = true;
        void showForm();
      }}
    />{:else if step === "reading"}<p class="form-help" role="status">Datei wird gelesen …</p>
  {:else}<div class="dialog-stack">
      {#if cancelled}<Notice tone="info">
          <p>
            Storniert: {start.cancelReason}. Der Beleg zählt nicht mehr und bleibt zur
            Nachvollziehbarkeit erhalten.
          </p>
        </Notice>
      {:else if locked}<Notice tone="info">
          <p>
            Festgeschrieben: {start.locked}
            {start.fileSum
              ? "Du kannst den Beleg nur noch stornieren."
              : "Du kannst den Beleg nur noch stornieren oder den fehlenden Beleg ergänzen."}
          </p>
        </Notice>{/if}
      {#if !start.receivedId && !(cancelled && !start.attachmentName)}<ProofRows
          accept={attachmentAccept}
          formats="PDF, Foto oder E-Mail. Was darin steht, schlägt die App vor."
          filename={file?.name ?? ""}
          {pdf}
          stored={start.attachmentName || (start.legacyId ? "Beleg aus dem Altbestand" : "")}
          storedHelp={start.attachmentName || !start.legacyId
            ? undefined
            : "Du kannst zusätzlich eine Datei ablegen."}
          replaces={!!start.attachmentName}
          allowFile={!cancelled && !(locked && !!start.fileSum)}
          allowSelf={!cancelled}
          archive={takesLegacy ? "incoming" : null}
          bookingId={start.bookingId ?? ""}
          bind:picked={legacy}
          bind:selfProof
          bind:reason={proofReason}
          savedSelf={locked && !!start.selfProof}
          hints={proofHints}
          note={[mailHint, readNote].filter(Boolean).join(" ")}
          disabled={busy}
          onfile={(picked) => void takeFile(picked)}
          onback={start.id ? undefined : changeSource}
          onarchive={(match) => void useLegacy(match)}
        >
          {#snippet archiveHelp()}{#if !smallBusiness}<p>
                Die Vorsteuer zählt zum Datum auf dem Beleg. Hast du sie schon mit dem anderen
                Programm angemeldet, wähle „Keine Umsatzsteuer ausgewiesen“.
              </p>{/if}{/snippet}
          {#snippet selfAction()}{#if locked && !start.note}<label class="proof-purpose">
                Wofür war das?<input bind:value={note} maxlength="2000" required disabled={busy} />
              </label>{/if}{/snippet}
        </ProofRows>{:else if readNote}<Notice><p>{readNote}</p></Notice>{/if}
      <fieldset bind:this={form} class="dialog-fields-2" disabled={frozen}>
        <label>
          Bei wem hast du eingekauft?<input
            bind:value={supplier}
            required
            maxlength="200"
            placeholder="z. B. Bürohandel Müller"
          />
        </label>
        <label>
          Datum auf dem Beleg<DateField
            bind:value={date}
            required
            shortcuts={[
              { label: "Heute", value: today },
              { label: "wie „Bezahlt am“", value: paid === "open" ? "" : paidDate },
            ]}
          />
        </label>
        <label class="wide">
          Wofür war die Ausgabe?<select bind:value={category} required>
            <option value="" disabled>Auswählen …</option>
            {#each categories as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
          </select>
        </label>
        {#if chosen}<p class="form-help wide">
            {chosen.hint}{#if chosen.id === "bewirtung"}{" "}Mehr dazu: <Term
                id="bewirtung"
              />.{/if}
          </p>{/if}
        <div class="field">
          <label>
            {foreign ? "Betrag in Euro (brutto)" : "Betrag laut Beleg (brutto)"}<input
              inputmode="decimal"
              bind:value={gross}
              required
              readonly={linked}
              placeholder="0,00"
            />
          </label>
          {#if !frozen}<button
              type="button"
              class="text"
              onclick={() => {
                foreign = !foreign;
                if (!foreign) currency = originalGross = "";
              }}
            >
              {foreign ? "Beleg ist in Euro" : "Andere Währung"}
            </button>{/if}
        </div>
        <label>
          Umsatzsteuer auf dem Beleg<select
            bind:value={taxRate}
            onchange={() => (taxChosen = true)}
          >
            {#each taxRates as r (r.id)}<option value={r.id}>{r.label}</option>{/each}
            <optgroup label="Sonderfälle">
              {#each specialTaxRates as r (r.id)}<option value={r.id}>{r.label}</option>{/each}
            </optgroup>
          </select>
        </label>
        {#if foreign}<label>
            Währung auf dem Beleg<input
              bind:value={currency}
              maxlength="3"
              required
              placeholder="z. B. USD"
              autocapitalize="characters"
            />
          </label><label>
            Betrag in dieser Währung<input
              inputmode="decimal"
              bind:value={originalGross}
              required
              placeholder="0,00"
            />
          </label>{/if}
        {#if taxRate === "mixed"}<label>
            Davon mit 7 % (brutto)<input
              inputmode="decimal"
              bind:value={reducedGross}
              required
              placeholder="z. B. Speisen"
            />
          </label>
          <p class="form-help beside">Der Rest des Betrags wird mit 19 % gerechnet.</p>{/if}
        {#snippet acquisitionLink()}{#if !frozen && suggestsIntraCommunity(category, taxRate)}
            Ware aus der EU?
            <button
              type="button"
              class="text inline-link"
              disabled={busy}
              onclick={() => {
                taxRate = "intra-community";
                taxChosen = true;
              }}
            >
              Als Erwerb erfassen
            </button>{/if}{/snippet}
        {#if split && isReverseCharge(taxRate)}<p class="form-help wide">
            {reverseChargeHint(split.net, taxRate, smallBusiness)}
            {@render acquisitionLink()}
          </p>
        {:else if suggestsIntraCommunity(category, taxRate)}<p class="form-help wide">
            {@render acquisitionLink()}
          </p>
        {:else if split && isIntraCommunity(taxRate)}<p class="form-help wide">
            {intraCommunityHint(split.net, taxRate, smallBusiness)}
          </p>
        {:else if split}<p class="form-help wide">
            {#if smallBusiness}Kein Vorsteuerabzug als Kleinunternehmer, es zählt der volle Betrag
              von {amountLabel(split.net + split.tax)}.
            {:else}Netto {amountLabel(split.net)} · Vorsteuer {amountLabel(split.tax)}{/if}
          </p>{/if}

        {#if noInvoice}<div class="wide">
            <Notice tone="warning">
              <p>
                {selfProof
                  ? "Mit einem Eigenbeleg gibt es in der Regel keine Vorsteuer."
                  : "Ohne Rechnung gibt es in der Regel keine Vorsteuer. Ergänze sie, sobald du sie hast."}
              </p>
              {#snippet actions()}<button
                  type="button"
                  class="secondary"
                  disabled={busy}
                  onclick={() => {
                    taxRate = "none";
                    taxChosen = true;
                  }}
                >
                  Ohne Vorsteuer rechnen
                </button>{/snippet}
            </Notice>
          </div>{/if}
        {#if category === "asset"}
          <UsefulLifeField bind:years />
          {#if split}<p class="form-help wide">
              {assetTreatment(smallBusiness ? split.net + split.tax : split.net, years)}
              <Term id={assetTerm(smallBusiness ? split.net + split.tax : split.net)}>
                Was heißt das?
              </Term>
            </p>{/if}
        {/if}

        <fieldset class="wide choice-line" disabled={linked}>
          <legend>Wie hast du bezahlt?</legend>
          {#each paidOptions as o (o.id)}<label>
              <input type="radio" bind:group={paid} value={o.id} />
              {o.label}
            </label>{/each}
        </fieldset>
        {#if paid !== "open"}<label>
            {#if paid === "offset"}<Term id="verrechnen">Verrechnet</Term> am{:else}Bezahlt am{/if}<DateField
              bind:value={paidDate}
              required
              shortcuts={linked
                ? []
                : [
                    { label: "Heute", value: today },
                    { label: "wie „Datum auf dem Beleg“", value: date },
                  ]}
            />
          </label>{/if}
        <label>
          Nummer auf dem Beleg (optional)<input bind:value={documentNumber} maxlength="100" />
        </label>
        {#if cashLimit}<div class="wide">
            <Notice tone={cashLimit.rule === "ban" ? "error" : "warning"} title={cashLimit.title}>
              <p>{cashLimit.message} Mehr dazu: <Term id="barzahlung" />.</p>
              {#if canSave}<p>Du kannst die Ausgabe trotzdem speichern.</p>{/if}
            </Notice>
          </div>{/if}
        {#if paid === "offset"}<p class="form-help wide">
            Mit einer Gegenforderung oder Gegenleistung ausgeglichen, ohne Geldfluss. Die Ausgabe
            zählt zu diesem Tag wie eine bezahlte.
          </p>{/if}
        {#if linked}<p class="form-help wide">Betrag und Zahlung kommen aus dem Bankumsatz.</p>{/if}
        {#if awaitsBooking && bookingsLoaded}<section
            class="wide"
            aria-labelledby="expense-booking"
          >
            <h3 id="expense-booking" class="field-title">
              <Term id="bankumsatz">Bankumsatz</Term>
            </h3>
            <div class="row-list">
              {#each bookings as b (b.id)}<div class="row">
                  <div class="row-text">
                    <strong>{b.data.counterparty_name || "Bankumsatz"}</strong>
                    <small>
                      {dateLabel(b.data.booking_date)} · {amountLabel(b.data.amount / 100)}{b.data
                        .description
                        ? ` · ${b.data.description}`
                        : ""}. Das Zahlungsdatum übernimmt die App aus dem Bankumsatz.
                    </small>
                  </div>
                  <button
                    type="button"
                    class="secondary"
                    disabled={busy}
                    onclick={() => void assignBooking(b.id)}
                  >
                    Zuordnen
                  </button>
                </div>{:else}<p class="row row-note">
                  Noch kein offener Bankumsatz über {amountLabel(start.gross ?? "")}. Sobald er da
                  ist, ordnest du ihn hier oder unter „<Term id="zuordnen">Zuordnen</Term>“ zu.
                </p>{/each}
            </div>
          </section>{/if}
        {#if taxed}<label class="wide choice-block">
            <input type="checkbox" bind:checked={advance} /> Anzahlung: Die Leistung folgt noch
          </label>
          {#if advance}<p class="form-help wide">
              Die Steuer zählt in der Regel erst mit der Zahlung. Die App rechnet sie deshalb zum
              Zahlungsdatum ein.
            </p>{/if}{/if}
        {#if !locked || start.note}<label class="wide">
            {selfProof ? "Wofür war das?" : "Notiz (optional)"}<textarea
              rows="2"
              bind:value={note}
              required={selfProof}></textarea>
          </label>{/if}
      </fieldset>
      {#if tooMuch}<Notice tone="warning"><p>{tooMuch}</p></Notice>{/if}
      <Slot
        name="expense.dialog.aside"
        props={{
          kind: "expense",
          id: start.id ?? "",
          supplier,
          amount: gross,
          date,
          paidWith: paid,
        }}
      />
      {#if warned}<Notice
          tone="warning"
          role="alert"
          title="Diesen Beleg gibt es wahrscheinlich schon"
          bind:element={similarNote}
        >
          <ul>
            {#each similar as x (x.id)}<li>
                {x.number} · {x.supplier} · {dateLabel(x.date)} · {amountLabel(
                  x.gross,
                )}{#if x.documentNumber}
                  · Nr. {x.documentNumber}{/if}
              </li>{/each}
          </ul>
          <p>
            Doppelt erfasst zählt die Ausgabe zweimal. War es wirklich ein zweiter Kauf, speichere
            trotzdem.
          </p>
        </Notice>{/if}
    </div>{/if}
  {#snippet footer()}
    {#if onlater && file === given}<button
        type="button"
        class="secondary"
        disabled={busy}
        title="Speichert nur die Datei. Die Beträge erfasst du später."
        onclick={onlater}
      >
        Später ausfüllen
      </button>{/if}
    {#if ondelete}<button type="button" class="danger-text" disabled={busy} onclick={ondelete}>
        <Icon name="trash" size={16} /> Stornieren
      </button>{/if}
    {#if onopenfile}<button type="button" class="secondary" disabled={busy} onclick={onopenfile}>
        {start.selfProof && !start.fileSum && !start.legacyId
          ? "Eigenbeleg öffnen"
          : "Datei öffnen"}
      </button>{/if}
    <span class="footer-spacer"></span>
    <button type="button" class="secondary" disabled={busy} onclick={onclose}>
      {canSave ? "Abbrechen" : "Schließen"}
    </button>
    {#if canSave && step === "form"}<button class="primary" disabled={busy}>
        {busy ? "Wird gespeichert …" : warned ? "Trotzdem speichern" : "Speichern"}
      </button>{/if}
  {/snippet}
</FormDialog>

<style>
  .field {
    display: grid;
    align-content: start;
    justify-items: start;
    gap: var(--ui-label-gap);
    min-width: 0;
  }
  .field label {
    display: grid;
    gap: var(--ui-label-gap);
    width: 100%;
  }
  /* Like the shortcuts below a date. */
  .field .text {
    min-height: 0;
    height: auto;
    padding: 0;
    font-size: 12px;
    font-weight: 500;
  }
  textarea {
    font: inherit;
    resize: vertical;
  }
  /* A link inside a help line, like the shortcuts below a date. */
  .inline-link {
    display: inline;
    min-height: 0;
    height: auto;
    padding: 0;
    font-size: inherit;
    font-weight: 500;
  }
  .proof-purpose {
    display: grid;
    gap: var(--ui-label-gap);
    margin-top: 12px;
  }
</style>
