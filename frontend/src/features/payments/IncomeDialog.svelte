<script lang="ts">
  import Term from "../../components/Term.svelte";
  import DateField from "../../components/DateField.svelte";
  import { onMount, tick, untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    BookingReview,
    CashNotice,
    LegacyMatch,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import type { Income } from "../../../bindings/papierleicht.de/core/store/models";
  import type { Category } from "../../../bindings/papierleicht.de/core/taxforms/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import Notice from "../../components/Notice.svelte";
  import ProofRows from "../../components/ProofRows.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import { amountLabel, dateLabel, localToday } from "../../lib/format";
  import { isIntraCommunity, normalizeAmount } from "../../lib/expenses";
  import { encodeInvoiceFile } from "../../lib/received";
  import { paymentMoney as money } from "../../lib/paymentWorkflow";
  import {
    fromSupplier,
    incomeAccept,
    incomeFileError,
    incomeFileType,
    incomeKinds,
    incomeKindLabel,
    incomeRates,
    incomeWays,
    openOfLegacy,
    overAssignedHint,
    similarIncomes,
    type IncomeKind,
  } from "../../lib/incomes";
  import { isMail, mailAttachmentHint, mailPartner } from "../../lib/mailFile";
  import { selfProofHints } from "../../lib/selfProof";
  import { legacyOffers, suggestFromLegacy, suggestFromPDF } from "../../lib/readDocument";
  import type { TextSuggestion } from "../../../bindings/papierleicht.de/core/service/models";

  let {
    review = null,
    legacy = null,
    categories,
    smallBusiness,
    taxBasis,
    onclose,
    onsaved,
  }: {
    /** The bank receipt with the part that is still open; none by hand. */
    review?: BookingReview | null;
    /** An invoice of the legacy archive the user already picked. */
    legacy?: LegacyMatch | null;
    categories: Category[];
    smallBusiness: boolean;
    /** "soll" or "ist", as in the finance settings. */
    taxBasis: string;
    onclose: () => void;
    onsaved: (income: Income) => void;
  } = $props();

  const booking = untrack(() => review?.booking ?? null);
  const manual = !booking;
  let kind = $state<IncomeKind | "">(untrack(() => (legacy ? "legacy" : "")));
  let partner = $state(booking?.data.counterparty_name ?? "");
  let documentNumber = $state("");
  let note = $state(booking?.data.description ?? "");
  let gross = $state(untrack(() => review?.remaining ?? "").replace(".", ","));
  // By hand the user says when and how the money came.
  let received = $state("");
  let way = $state("bank");
  const day = $derived(booking?.data.booking_date ?? received);
  let taxRate = $state("");
  let reducedGross = $state("");
  let category = $state("");
  // With Soll-Versteuerung an invoice of another program was declared there.
  let declared = $state(untrack(() => taxBasis !== "ist"));
  let taxDate = $state("");
  let file = $state<File | null>(null);
  let pdf = $state("");
  let country = $state("");
  let vatId = $state("");
  let selfProof = $state(false);
  let proofReason = $state("");
  // What the app read from the chosen document, for the user to check.
  let readNote = $state("");
  let mailHint = $state("");
  let partnerInput = $state<HTMLInputElement>();
  let amountInput = $state<HTMLInputElement>();
  let busy = $state(false);
  let error = $state("");

  let picked = $state<LegacyMatch | null>(untrack(() => legacy));
  const rates = $derived(incomeRates(kind, smallBusiness));
  const supplier = $derived(fromSupplier(kind));
  const hint = $derived(incomeKinds.find((k) => k.id === kind)?.hint ?? "");
  const foreign = $derived(taxRate === "eu" || taxRate === "abroad");
  const taxed = $derived(!!taxRate && taxRate !== "none" && taxRate !== "exempt" && !foreign);
  const counts = $derived(
    !!taxRate && taxRate !== "none" && kind !== "return" && !(kind === "legacy" && declared),
  );
  // Under Ist-Versteuerung the day of the payment decides.
  const asksDate = $derived(
    !smallBusiness && counts && (kind === "refund" || taxBasis !== "ist" || taxRate === "eu"),
  );
  const legacyTax = $derived(
    smallBusiness && kind === "legacy" && Number(picked?.document.tax ?? 0) > 0,
  );

  $effect(() => {
    if (taxRate && !rates.some((r) => r.id === taxRate)) taxRate = "";
  });

  // A document of the other side cannot prove this booking.
  function changeKind() {
    const side = fromSupplier(kind) ? "incoming" : "outgoing";
    if (kind === "return") way = "bank";
    if (
      kind === "other" ||
      kind === "asset" ||
      (picked?.document.direction && picked.document.direction !== side)
    )
      picked = null;
  }
  // Text of a PDF without invoice data only fills what is still empty.
  let reading = 0;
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
  const fillPartner = (v: string) =>
    fill(
      v,
      () => partner,
      (x) => (partner = x),
    );
  function applyText(found: TextSuggestion | null) {
    if (!found) return;
    const filled: string[] = [];
    if (found.number && !documentNumber) {
      fill(
        found.number,
        () => documentNumber,
        (x) => (documentNumber = x),
      );
      filled.push("Nummer");
    }
    if (found.partner && !partner) {
      fillPartner(found.partner);
      filled.push("Von wem");
    }
    if (found.date && !taxDate && asksLater()) {
      fill(
        found.date,
        () => taxDate,
        (x) => (taxDate = x),
      );
      filled.push("Datum");
    }
    // An acquisition from another EU country is a purchase, never an income.
    if (
      found.taxRate &&
      found.taxRate !== "none" &&
      !isIntraCommunity(found.taxRate) &&
      !taxRate &&
      !smallBusiness
    ) {
      fill(
        found.taxRate,
        () => taxRate,
        (x) => (taxRate = x),
      );
      filled.push("Umsatzsteuer");
    }
    if (filled.length) readNote = `Aus dem PDF gelesen, bitte prüfen: ${filled.join(", ")}.`;
    if (found.side && (found.side === "incoming") !== supplier && !supplier)
      readNote =
        `${readNote} Das PDF sieht nach einer Ausgabe aus, nicht nach einer Einnahme.`.trim();
  }
  const asksLater = () => !smallBusiness && taxBasis !== "ist" && kind !== "return";
  async function takeFile(chosen: File) {
    file = chosen;
    takeBack();
    selfProof = false;
    readNote = "";
    mailHint = "";
    pdf = "";
    const current = ++reading;
    try {
      if (isMail(chosen.name)) {
        const mail = await API.ReadMail(await encodeInvoiceFile(chosen));
        if (current !== reading) return;
        if (!partner) fillPartner(mailPartner(mail));
        if (!note)
          fill(
            mail.subject,
            () => note,
            (x) => (note = x),
          );
        mailHint = mailAttachmentHint(mail, "in");
      } else if (/\.pdf$/i.test(chosen.name)) {
        const encoded = await encodeInvoiceFile(chosen);
        if (current !== reading) return;
        pdf = encoded;
        const found = await suggestFromPDF(encoded);
        if (current === reading) applyText(found);
      }
    } catch (cause) {
      if (current === reading && isMail(chosen.name))
        mailHint = serviceErrorMessage(cause, "Die E-Mail ließ sich nicht lesen.");
    }
  }
  function dropFile() {
    reading++;
    takeBack();
    file = null;
    pdf = "";
    readNote = "";
    mailHint = "";
  }
  function pick(match: LegacyMatch) {
    const doc = match.document;
    selfProof = false;
    readNote = "";
    const current = ++reading;
    if (!doc.gross)
      void suggestFromLegacy(doc.id).then((found) => {
        if (current === reading && picked?.document.id === doc.id) applyText(found);
      });
    if (doc.partner) partner = doc.partner;
    documentNumber = doc.number;
    if (doc.date && kind !== "return") taxDate = doc.date;
    if (match.taxRate && !smallBusiness) taxRate = match.taxRate;
    const open = openOfLegacy(doc.gross, match.paid);
    const left = review ? Number(review.remaining) : Infinity;
    if (open !== null && open > 0 && (open < left || !gross))
      gross = open.toFixed(2).replace(".", ",");
  }
  untrack(() => {
    if (legacy) pick(legacy);
  });

  // The archive is offered where its documents can prove the money.
  let archive = $state({ outgoing: false, incoming: false });
  onMount(() => {
    for (const side of ["outgoing", "incoming"] as const)
      void legacyOffers(side).then((offers) => (archive[side] = offers));
  });
  const takesLegacy = $derived(
    !!kind && kind !== "other" && kind !== "asset" && archive[supplier ? "incoming" : "outgoing"],
  );
  const proofHints = $derived(
    selfProofHints({
      side: "in",
      kind,
      gross: Number(normalizeAmount(gross)),
      taxRate,
      linked: !manual,
      smallBusiness,
    }),
  );
  const tooMuch = $derived(
    picked && kind !== "return"
      ? overAssignedHint(picked.document.gross, picked.paid, normalizeAmount(gross))
      : "",
  );

  // Money in cash may reach a cash limit. The hint never blocks saving.
  let cashLimit = $state<CashNotice | null>(null);
  let cashVersion = 0;
  $effect(() => {
    const request =
      manual && way === "cash"
        ? ({
            bookingId: "",
            paidWith: way,
            date: received,
            gross: normalizeAmount(gross),
          } as Income)
        : null;
    const version = ++cashVersion;
    if (!request?.gross || !request.date) {
      cashLimit = null;
      return;
    }
    const timer = setTimeout(() => {
      API.IncomeCashLimit(request)
        .then((found) => {
          if (version === cashVersion) cashLimit = found;
        })
        .catch(() => {
          if (version === cashVersion) cashLimit = null;
        });
    }, 250);
    return () => clearTimeout(timer);
  });

  // Money already recorded counts twice; saving it again asks once.
  let similar = $state<Income[]>([]);
  let similarKey = $state("");
  let similarNote = $state<HTMLDivElement>();
  async function looksRecorded(amount: string): Promise<boolean> {
    const key = `${received}|${amount}`;
    if (!manual || similarKey === key) return false;
    similar = similarIncomes((await API.Incomes()) ?? [], received, amount);
    similarKey = key;
    if (!similar.length) return false;
    await tick();
    similarNote?.scrollIntoView({ block: "center" });
    return true;
  }

  async function save() {
    if (busy) return;
    error = "";
    const amount = normalizeAmount(gross);
    if (!kind) error = "Wähle aus, wofür das Geld kam.";
    else if (!amount) error = "Gib den Betrag ein.";
    else if (!taxRate) error = "Wähle aus, wie viel Umsatzsteuer enthalten ist.";
    else if (supplier && !category) error = "Wähle aus, zu welcher Ausgabe das Geld gehört.";
    else if (selfProof && !note.trim())
      error = "Schreib dazu, wofür das war. Ohne Beleg ist diese Angabe nötig.";
    if (error) return;
    busy = true;
    try {
      if (await looksRecorded(amount)) return;
      let encoded = "";
      let type = "";
      if (file) {
        type = incomeFileType(file.name);
        if (!type) throw new Error(incomeFileError);
        if (file.size > 10 * 1024 * 1024)
          throw new Error("Die Datei ist größer als 10 MB. Wähle eine kleinere Datei.");
        encoded = await encodeInvoiceFile(file);
      }
      const saved = await API.SaveIncome({
        income: {
          kind,
          bookingId: booking?.id ?? "",
          date: day,
          paidWith: manual ? way : "bank",
          partner,
          documentNumber,
          note,
          gross: amount,
          taxRate,
          reducedGross: taxRate === "mixed" ? normalizeAmount(reducedGross) : "",
          category: supplier ? category : "",
          declared: kind === "legacy" && !smallBusiness && taxRate !== "none" && declared,
          taxDate: asksDate ? taxDate : "",
          legacyId: kind === "other" || kind === "asset" ? "" : (picked?.document.id ?? ""),
          country: foreign ? country : "",
          vatId: taxRate === "eu" ? vatId : "",
          selfProof,
          proofReason: selfProof ? proofReason : "",
          attachmentName: file?.name ?? "",
          attachmentType: type,
        } as Income,
        file: encoded,
      });
      onsaved(saved);
    } catch (cause) {
      error = serviceErrorMessage(cause, "Die Einnahme konnte nicht gespeichert werden.");
    } finally {
      busy = false;
    }
  }
</script>

{#snippet amountField()}<label>
    Betrag<input
      bind:this={amountInput}
      bind:value={gross}
      inputmode="decimal"
      required
      disabled={busy}
    />
  </label>{/snippet}

<FormDialog
  title={supplier ? "Erstattung erfassen" : "Einnahme erfassen"}
  description={booking && review
    ? `${dateLabel(booking.data.booking_date)} · ${money(review.remaining, "EUR")} · ${booking.data.counterparty_name || "Bankumsatz"}`
    : "Für Geld ohne Rechnung aus dieser App. Zahlungen auf deine Rechnungen erfasst du bei der Rechnung."}
  {busy}
  {error}
  {onclose}
  onsubmit={() => void save()}
>
  <div class="dialog-stack">
    {#if !kind}<section aria-labelledby="income-kinds">
        <h3 id="income-kinds" class="field-title">Wofür kam das Geld?</h3>
        <div class="row-list">
          {#each incomeKinds as k, i (k.id)}<button
              type="button"
              class="row row-choice"
              data-first={i ? undefined : ""}
              disabled={busy}
              onclick={() => {
                kind = k.id;
                changeKind();
                void tick().then(() => (partner ? amountInput : partnerInput)?.focus());
              }}
            >
              <span class="row-text"><strong>{k.label}</strong><small>{k.short}</small></span>
            </button>{/each}
        </div>
      </section>{/if}

    {#if kind}
      <div class="dialog-fields-2">
        <label class="wide">
          Wofür kam das Geld?<select bind:value={kind} onchange={changeKind} disabled={busy}>
            {#each incomeKinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
          </select>
        </label>
        <p class="form-help wide">
          {hint}{#if kind === "asset"}{" "}Mehr dazu: <Term id="anlagevermoegen" />.{/if}
        </p>
      </div>
      {#key supplier}<ProofRows
          accept={incomeAccept}
          formats="PDF, Foto, XML oder E-Mail. Was darin steht, schlägt die App vor."
          filename={file?.name ?? ""}
          {pdf}
          archive={takesLegacy ? (supplier ? "incoming" : "outgoing") : null}
          archiveFirst={kind === "legacy"}
          bookingId={booking?.id ?? ""}
          bind:picked
          bind:selfProof
          bind:reason={proofReason}
          hints={proofHints}
          note={[mailHint, readNote].filter(Boolean).join(" ")}
          disabled={busy}
          onfile={(chosen) => void takeFile(chosen)}
          onclear={dropFile}
          onarchive={pick}
        />{/key}
      <div class="dialog-fields-2">
        <label>
          {supplier ? "Lieferant" : "Von wem?"}<input
            bind:this={partnerInput}
            bind:value={partner}
            maxlength="200"
            required
            disabled={busy}
          />
        </label>
        {#if manual}<label>
            Geld erhalten am<DateField
              bind:value={received}
              required
              disabled={busy}
              shortcuts={[
                { label: "Heute", value: localToday() },
                { label: "wie „Datum der Leistung“", value: asksDate ? taxDate : "" },
              ]}
            />
          </label>{:else}{@render amountField()}{/if}
        {#if supplier}<label class="wide">
            Welche Ausgabe sinkt dadurch?<select bind:value={category} required disabled={busy}>
              <option value="" disabled>Auswählen …</option>
              {#each categories.filter((c) => c.id !== "asset") as c (c.id)}<option value={c.id}>
                  {c.label}
                </option>{/each}
            </select>
          </label>
          <p class="form-help wide">
            Geld zurück für eine Anschaffung, die du abschreibst, mindert deren Anschaffungskosten.
            Das erfasst die App hier nicht.
          </p>{/if}
        {#if manual}{#if kind !== "return"}<fieldset class="wide choice-line" disabled={busy}>
              <legend>Wie kam das Geld?</legend>
              {#each incomeWays as o (o.id)}<label>
                  <input type="radio" bind:group={way} value={o.id} />
                  {o.label}
                </label>{/each}
            </fieldset>{/if}
          {#if way === "bank"}<p class="form-help wide">
              Ist der Bankumsatz schon da, erfasse ihn unter „<Term id="zuordnen">Zuordnen</Term>“.
              Kommt er später, ordnest du ihn dort dieser Einnahme zu.
            </p>{:else if way === "offset"}<p class="form-help wide">
              Mit einer <Term id="verrechnen">Gegenforderung</Term> ausgeglichen, ohne Geldfluss. Die
              Einnahme zählt zu diesem Tag wie eine bezahlte.
            </p>{/if}
          {#if cashLimit}<div class="wide">
              <Notice tone={cashLimit.rule === "ban" ? "error" : "warning"} title={cashLimit.title}>
                <p>{cashLimit.message} Mehr dazu: <Term id="barzahlung" />.</p>
                <p>Du kannst die Einnahme trotzdem speichern.</p>
              </Notice>
            </div>{/if}
          {@render amountField()}{/if}
        <label>
          Enthaltene Umsatzsteuer<select bind:value={taxRate} required disabled={busy}>
            <option value="" disabled>Auswählen …</option>
            {#each rates as r (r.id)}<option value={r.id}>{r.label}</option>{/each}
          </select>
        </label>
        {#if taxRate === "mixed"}<label>
            Davon mit 7 % (brutto)<input
              inputmode="decimal"
              bind:value={reducedGross}
              required
              disabled={busy}
            />
          </label>
          <p class="form-help beside">Der Rest des Betrags wird mit 19 % gerechnet.</p>{/if}
        {#if foreign}<label>
            Land des Kunden<input
              bind:value={country}
              maxlength="2"
              required
              placeholder={taxRate === "eu" ? "z. B. IE" : "z. B. US"}
              autocapitalize="characters"
              disabled={busy}
            />
          </label>
          {#if taxRate === "eu"}<label>
              USt-IdNr. des Kunden<input
                bind:value={vatId}
                maxlength="20"
                required
                placeholder="z. B. IE6388047V"
                disabled={busy}
              />
            </label>{/if}
          <p class="form-help wide">
            {taxRate === "eu"
              ? "Die Steuer schuldet der Kunde in seinem Land. Der Umsatz steht in deiner Voranmeldung und in der Zusammenfassenden Meldung."
              : "Die Steuer fällt im Land des Kunden an. Der Umsatz steht nur in deiner Voranmeldung."}
          </p>{/if}
        {#if tooMuch}<div class="wide"><Notice tone="warning"><p>{tooMuch}</p></Notice></div>{/if}
        {#if legacyTax}<p class="form-help wide">
            Diese Rechnung weist {amountLabel(picked!.document.tax)} Umsatzsteuer aus. Als Kleinunternehmer
            rechnet die App sie nicht ein. Stammt die Rechnung aus der Zeit davor, musst du die Steuer
            selbst anmelden.
          </p>{/if}
        {#if kind === "legacy" && taxRate && taxRate !== "none" && !smallBusiness}
          <label class="wide choice-block">
            <input type="checkbox" bind:checked={declared} disabled={busy} />
            <span>
              Umsatzsteuer ist schon mit dem anderen Programm angemeldet<small>
                {taxBasis === "ist"
                  ? "Versteuerst du nach Zahlung (Ist), entsteht die Umsatzsteuer mit der Zahlung. Setz das Häkchen nur, wenn du sie früher schon angemeldet hast."
                  : "Versteuerst du nach Leistung (Soll), gehört die Umsatzsteuer in den Zeitraum der Leistung, meist also in eine frühere Voranmeldung. Nimm das Häkchen weg, wenn sie noch nicht angemeldet ist."}
              </small>
            </span>
          </label>{/if}
        {#if asksDate}<label>
            {kind === "refund" ? "Datum der Gutschrift" : "Datum der Leistung"}<DateField
              bind:value={taxDate}
              required
              disabled={busy}
              shortcuts={[{ label: "wie Zahlungseingang", value: day }]}
            />
          </label>
          <p class="form-help wide">
            {kind === "refund"
              ? "In diesem Zeitraum sinkt die Vorsteuer."
              : taxed
                ? "In diesem Zeitraum zählt die Umsatzsteuer."
                : "In diesem Zeitraum steht der Umsatz in der Voranmeldung."}
          </p>{/if}
        <label class="wide">
          Wofür war das?<input
            bind:value={note}
            maxlength="2000"
            required={selfProof}
            disabled={busy}
          />
        </label>
        <label class="wide">
          {supplier ? "Nummer des Belegs" : "Rechnungs- oder Belegnummer"} (optional)<input
            bind:value={documentNumber}
            maxlength="100"
            disabled={busy}
          />
        </label>
      </div>
      <p class="form-help">
        Die App prüft nicht, wie das Geld steuerlich zu behandeln ist. Änderungen gehen nur durch
        Stornieren und neu Erfassen.
      </p>
    {/if}
    {#if similar.length && similarKey === `${received}|${normalizeAmount(gross)}`}<Notice
        tone="warning"
        role="alert"
        title="Diese Einnahme gibt es wahrscheinlich schon"
        bind:element={similarNote}
      >
        <ul>
          {#each similar as x (x.id)}<li>
              {x.number} · {incomeKindLabel(x.kind)} · {x.partner} · {money(x.gross, "EUR")}
            </li>{/each}
        </ul>
        <p>Doppelt erfasst zählt sie zweimal. Ist es eine andere, speichere trotzdem.</p>
      </Notice>{/if}
  </div>
  {#snippet footer()}
    <button class="secondary" type="button" disabled={busy} onclick={onclose}>Abbrechen</button>
    {#if kind}<button class="primary" type="submit" disabled={busy}>
        {similar.length && similarKey === `${received}|${normalizeAmount(gross)}`
          ? "Trotzdem speichern"
          : supplier
            ? "Erstattung speichern"
            : "Einnahme speichern"}
      </button>{/if}
  {/snippet}
</FormDialog>
