<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { untrack } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    BookingReview,
    LegacyMatch,
    PaymentBooking,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import type {
    Payment,
    PaymentBalance,
  } from "../../../bindings/papierleicht.de/core/store/models";
  import AmountBar from "../../components/AmountBar.svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import Icon from "../../components/Icon.svelte";
  import Notice from "../../components/Notice.svelte";
  import { allocate, suggestedAmount, typedCents } from "../../lib/allocation";
  import { dateLabel, decimalInput, plainDecimal } from "../../lib/format";
  import { paymentMoney as money } from "../../lib/paymentWorkflow";
  import {
    SPLIT,
    hasTaxYear,
    splitProblem,
    suggestSplit,
    suggestTaxYear,
    suggestTreatment,
    treatmentEffect,
    treatmentKinds,
    shortTreatmentLabels,
    treatmentLabels,
    type SplitPart,
  } from "../../lib/treatments";

  // What a booking is for. First one thing is chosen, then only that is shown
  // with what it does, and confirmed.
  let {
    review,
    invoices,
    legacyMatches,
    amountLabel,
    twinSource,
    freelance = false,
    busy,
    error,
    onclose,
    onexpense,
    onincome,
    onremove,
    onassign,
  }: {
    review: BookingReview;
    /** Open invoices this booking can settle. */
    invoices: PaymentBalance[];
    /** Fitting documents of the legacy archive. */
    legacyMatches: LegacyMatch[];
    amountLabel: string;
    twinSource: (booking: PaymentBooking) => string;
    /** Freelancers pay no trade tax. */
    freelance?: boolean;
    busy: boolean;
    error: string;
    onclose: () => void;
    onexpense: () => void;
    onincome: (legacy: LegacyMatch | null) => void;
    onremove: () => void;
    /** Runs the assignment and says afterwards what happened. */
    onassign: (action: () => Promise<unknown>, done: string) => void;
  } = $props();

  type Choice = {
    key: string;
    title: string;
    detail: string;
    /** Only a guess; it still has to be confirmed. */
    sure?: boolean;
    invoice?: PaymentBalance;
  };

  const booking = $derived(review.booking);
  const currency = $derived(booking.data.currency);
  const outgoing = $derived(review.remaining.startsWith("-"));
  // An expense or another use takes the whole booking, never its rest.
  const untouched = $derived(money(review.remaining, currency) === amountLabel);
  const euro = $derived(currency === "EUR");
  const left = $derived(Math.abs(Math.round(Number(review.remaining) * 100)));
  const cents = (value: number) => money(value / 100, currency);

  const invoiceChoice = (invoice: PaymentBalance, detail: string, sure = false): Choice => ({
    key: `${invoice.direction}:${invoice.id}`,
    title: [invoice.number, invoice.partner].filter(Boolean).join(" · "),
    detail,
    sure,
    invoice,
  });
  const treatmentChoice = (kind: string, sure = false): Choice => ({
    key: `treatment:${kind}`,
    title: treatmentLabels[kind],
    detail: treatmentEffect(kind),
    sure,
  });
  const fits = (reasons?: string[] | null) => `Passt: ${reasons?.join(", ")}`;
  const splitChoice = (detail: string, sure = false): Choice => ({
    key: SPLIT,
    title: "Auf mehrere aufteilen",
    detail,
    sure,
  });
  const partsLabel = (list: SplitPart[]) =>
    list.map((p) => `${treatmentLabels[p.kind]} ${cents(typedCents(p.amount))}`).join(" · ");

  // A debit of several taxes whose purpose names each with its amount.
  const splitSuggestion = $derived(
    euro
      ? suggestSplit(
          booking.data.counterparty_name ?? "",
          booking.data.description ?? "",
          booking.data.amount,
          booking.data.booking_date,
        )
      : null,
  );

  const suggested = $derived.by((): Choice[] => {
    const treatment = splitSuggestion
      ? ""
      : suggestTreatment(booking.data.counterparty_name ?? "", booking.data.description ?? "");
    return [
      // A payment entered by hand comes first: the booking is most likely
      // that very money, and assigning it to the invoice again counts it twice.
      ...(review.recorded ?? [])
        .filter((x) => x.reasons?.length)
        .map((x) => ({
          key: `recorded:${x.paymentId}`,
          title: [x.number, x.partner].filter(Boolean).join(" · "),
          detail: `Schon als bezahlt erfasst am ${dateLabel(x.date)}, ${money(x.amount, x.currency)}`,
          sure: (x.reasons?.length ?? 0) > 1,
        })),
      ...(review.suggestions ?? []).map((x) =>
        invoiceChoice(
          x.invoice,
          fits(x.reasons),
          (x.reasons?.length ?? 0) > 1 || !!x.reasons?.includes("Rechnungsnummer"),
        ),
      ),
      // A receipt has no partial payments: only the same amount can be assigned.
      ...(review.expenses ?? [])
        .filter((x) => x.reasons?.includes("Betrag"))
        .map((x) => ({
          key: `expense:${x.id}`,
          title: `${x.documentNumber || x.number} · ${x.supplier}`,
          detail: "Schon als Ausgabe erfasst, gleicher Betrag",
          sure: (x.reasons?.length ?? 0) > 1,
        })),
      ...(review.incomes ?? [])
        .filter((x) => x.reasons?.length)
        .map((x) => ({
          key: `income:${x.id}`,
          title: `${x.documentNumber || x.number} · ${x.partner}`,
          detail: `Schon als Einnahme erfasst, ${money(x.gross, "EUR")}`,
          sure: (x.reasons?.length ?? 0) > 1,
        })),
      ...(treatment && untouched ? [treatmentChoice(treatment, true)] : []),
      ...(splitSuggestion && untouched
        ? [
            {
              ...splitChoice(partsLabel(splitSuggestion), true),
              title: "Aufteilen, wie im Verwendungszweck",
            },
          ]
        : []),
    ];
  });

  // The only sure suggestion is chosen already; everything else is one click away.
  let chosen = $state<Choice | null>(
    untrack(() => (suggested.length === 1 && suggested[0].sure ? suggested[0] : null)),
  );
  let amount = $state(untrack(() => firstAmount(chosen)));
  let note = $state("");
  let splitParts = $state<SplitPart[]>(untrack(() => firstParts(chosen)));
  // Two treatments name a term the lexicon explains.
  const treatmentTerms: Record<string, string> = {
    "treatment:private": "privatentnahme",
    "treatment:passthrough": "durchlaufender-posten",
  };
  const chosenTerm = $derived(chosen ? treatmentTerms[chosen.key] : undefined);
  // A tax payment is for a tax year: suggested from its purpose, decided here.
  const bookedYear = $derived(Number(booking.data.booking_date.slice(0, 4)));
  let taxYear = $state(
    untrack(() => suggestTaxYear(booking.data.description ?? "", booking.data.booking_date)),
  );
  const taxYears = $derived(
    [
      ...new Set([
        bookedYear + 1,
        bookedYear,
        bookedYear - 1,
        bookedYear - 2,
        bookedYear - 3,
        taxYear,
      ]),
    ].sort((a, b) => b - a),
  );
  const chosenKind = $derived(
    chosen?.key.startsWith("treatment:") ? chosen.key.slice("treatment:".length) : "",
  );
  // Umsatzsteuer booked early in January may belong to the year before (10-Tage-Regel).
  // The app decides that itself; a Lastschrift booked after the 10th only the user knows.
  const january = $derived(booking.data.booking_date.slice(5) <= "01-20");
  const januaryVAT = $derived(chosenKind === "vat" && january);
  let vatYear = $state(0);
  let query = $state("");
  let open = $state<"" | "invoices" | "treatments">("");

  function firstAmount(choice: Choice | null): string {
    return choice?.invoice ? suggestedAmount(review.remaining, choice.invoice.remaining) : "";
  }
  // The parts of the suggestion, else two empty ones for the usual case of a
  // tax office collecting Umsatzsteuer and Einkommensteuer at once.
  function firstParts(choice: Choice | null): SplitPart[] {
    if (choice?.key !== SPLIT) return [];
    if (splitSuggestion) return splitSuggestion.map((p) => ({ ...p }));
    const year = suggestTaxYear(booking.data.description ?? "", booking.data.booking_date);
    return [
      { kind: "vat", amount: "", taxYear: 0 },
      { kind: "tax", amount: "", taxYear: year },
    ];
  }
  function choose(choice: Choice) {
    chosen = choice;
    amount = firstAmount(choice);
    splitParts = firstParts(choice);
    note = "";
  }
  function addPart() {
    const rest = left - splitParts.reduce((sum, p) => sum + typedCents(p.amount), 0);
    splitParts.push({
      kind: "other",
      amount: rest > 0 ? decimalInput((rest / 100).toFixed(2)) : "",
      taxYear: bookedYear,
    });
  }

  // A suggested invoice is listed above already.
  const others = $derived(
    invoices.filter(
      (b) => !suggested.some((x) => x.invoice?.id === b.id && x.invoice.direction === b.direction),
    ),
  );
  const found = $derived(
    others.filter((b) =>
      [b.number, b.partner, b.remaining.replace(".", ",")]
        .join(" ")
        .toLocaleLowerCase("de-DE")
        .includes(query.trim().toLocaleLowerCase("de-DE")),
    ),
  );
  const now = $derived(typedCents(amount));
  const parts = $derived(
    chosen?.invoice ? allocate(chosen.invoice.gross, chosen.invoice.remaining, now) : null,
  );
  const rest = $derived(left - now);
  const problem = $derived(
    chosen?.key === SPLIT
      ? splitProblem(splitParts, left, cents)
      : !chosen?.invoice
        ? ""
        : !now
          ? "Gib den Betrag ein."
          : rest < 0
            ? `Der Bankumsatz hat nur ${cents(left)}.`
            : "",
  );

  function reveal(node: HTMLElement) {
    requestAnimationFrame(() => node.scrollIntoView({ block: "nearest" }));
  }
  function submit() {
    if (!chosen || problem) return;
    const id = chosen.key.slice(chosen.key.indexOf(":") + 1);
    if (chosen.key === SPLIT) {
      const list = splitParts.map((p) => ({
        kind: p.kind,
        amount: plainDecimal(p.amount),
        taxYear: hasTaxYear(p.kind) || (p.kind === "vat" && january) ? p.taxYear : 0,
      }));
      onassign(
        () => API.SetBookingSplit(booking.id, list, note),
        `Aufgeteilt: ${splitParts
          .map(
            (p) =>
              `${treatmentLabels[p.kind]} ${cents(typedCents(p.amount))}` +
              (hasTaxYear(p.kind) || (p.kind === "vat" && january && p.taxYear)
                ? ` für ${p.taxYear}`
                : ""),
          )
          .join(", ")}.`,
      );
    } else if (chosen.invoice) {
      const invoice = chosen.invoice;
      onassign(
        () =>
          API.RecordPayment({
            invoiceId: invoice.id,
            direction: invoice.direction,
            bookingId: booking.id,
            source: booking.source,
            amount: plainDecimal(amount),
            reason: "Bankumsatz nach Prüfung zugeordnet",
          } as Payment),
        `${cents(now)} zugeordnet: ${chosen.title}.`,
      );
    } else if (chosen.key.startsWith("treatment:"))
      onassign(
        async () => {
          await API.SetBookingTreatment(booking.id, id, note);
          if (hasTaxYear(id)) await API.SetBookingTaxYear(booking.id, taxYear);
          else if (januaryVAT && vatYear) await API.SetBookingTaxYear(booking.id, vatYear);
        },
        hasTaxYear(id)
          ? `Eingeordnet: ${treatmentLabels[id]}, für ${taxYear}.`
          : januaryVAT && vatYear
            ? `Eingeordnet: ${treatmentLabels[id]}, zählt für ${vatYear}.`
            : `Eingeordnet: ${treatmentLabels[id]}.`,
      );
    else if (chosen.key.startsWith("recorded:"))
      onassign(
        () => API.LinkBookingToPayment(booking.id, id),
        "Verknüpft. Die erfasste Zahlung hat jetzt ihren Bankumsatz.",
      );
    else if (chosen.key.startsWith("expense:"))
      onassign(
        () => API.AssignBookingToExpense(booking.id, id),
        "Zugeordnet. Die Ausgabe ist als bezahlt vermerkt.",
      );
    else
      onassign(
        () => API.AssignBookingToIncome(booking.id, id),
        "Zugeordnet. Die Einnahme hat jetzt ihren Bankumsatz.",
      );
  }
</script>

<FormDialog
  title={`${booking.data.counterparty_name || "Bankumsatz"} zuordnen`}
  description={[dateLabel(booking.data.booking_date), amountLabel, booking.data.description]
    .filter(Boolean)
    .join(" · ")}
  {busy}
  {error}
  {onclose}
  onsubmit={submit}
>
  <div class="dialog-stack">
    {#if review.twin}<Notice tone="warning" role="note" title="Wahrscheinlich doppelt importiert">
        <p>
          Am selben Tag gibt es diesen Betrag schon, {twinSource(review.twin)}: {review.twin.data
            .counterparty_name || "Bankumsatz"}. Ordne nur einen zu.
        </p>
        {#snippet actions()}{#if booking.source === "csv"}<button
              type="button"
              class="secondary"
              disabled={busy}
              onclick={onremove}
            >
              Doppelten Bankumsatz entfernen
            </button>{/if}{/snippet}
      </Notice>{/if}

    {#if chosen}
      <div class="row-list">
        <div class="row">
          <span class="chosen-mark"><Icon name="check" size={14} /></span>
          <div class="row-text">
            <strong>{chosen.title}</strong>
            <small>
              {chosen.detail}{#if chosenTerm}{" "}Mehr dazu: <Term id={chosenTerm} />.{/if}
            </small>
          </div>
          <button type="button" class="secondary" disabled={busy} onclick={() => (chosen = null)}>
            Ändern
          </button>
        </div>
        {#if parts && chosen.invoice}
          <div class="row">
            <label class="amount">
              <span>
                {chosen.invoice.credit
                  ? "Betrag für diese Erstattung"
                  : "Betrag für diese Rechnung"}
              </span>
              <span class="amount-field">
                <input
                  bind:value={amount}
                  data-first
                  inputmode="decimal"
                  aria-invalid={!!problem}
                  required
                  disabled={busy}
                /><span class="unit">{currency === "EUR" ? "€" : currency}</span>
              </span>
            </label>
            <div class="row-body">
              <AmountBar
                {parts}
                label="Bezahlter Teil der Rechnung nach dieser Zuordnung"
                left={`${cents(parts.done + parts.now + parts.over)} von ${cents(parts.total)}`}
                right={parts.over
                  ? `${cents(parts.over)} zu viel`
                  : parts.open
                    ? `${cents(parts.open)} bleiben offen`
                    : "vollständig bezahlt"}
              />
              {#if problem}<p class="amount-note error" role="alert">{problem}</p>
              {:else if rest > 0}<p class="amount-note">
                  Vom Bankumsatz bleiben {cents(rest)}. Den Rest ordnest du danach zu.
                </p>{/if}
            </div>
          </div>
        {:else if chosen.key.startsWith("recorded:")}
          <div class="row">
            <p class="amount-note">
              Die erfasste Zahlung bleibt mit Betrag und Datum, wie sie ist, und bekommt diesen
              Bankumsatz. Die Rechnung wird nicht ein zweites Mal bezahlt.
            </p>
          </div>
        {:else if hasTaxYear(chosenKind)}
          <div class="row">
            <label class="note">
              Für welches Steuerjahr?
              <select bind:value={taxYear} data-first disabled={busy}>
                {#each taxYears as y (y)}<option value={y}>{y}</option>{/each}
              </select>
              <small>
                <Term id="vorauszahlungen">Vorauszahlungen</Term> sind für das laufende Jahr, eine Zahlung
                nach dem Bescheid meist für ein früheres.
              </small>
            </label>
          </div>
        {:else if januaryVAT}
          <div class="row">
            <label class="note">
              Zählt in der EÜR für
              <select bind:value={vatYear} data-first disabled={busy}>
                <option value={0}>nach der 10-Tage-Regel</option>
                <option value={bookedYear - 1}>{bookedYear - 1}</option>
                <option value={bookedYear}>{bookedYear}</option>
              </select>
              <small>
                Per Lastschrift eingezogen und am 10. Januar fällig? Dann zählt sie für {bookedYear -
                  1}, auch wenn sie später abgebucht wurde.
              </small>
            </label>
          </div>
        {:else if chosen.key === SPLIT}
          {#each splitParts as part, i (i)}<div class="row split-part">
              <select
                class="split-kind"
                aria-label={`Einordnung Teil ${i + 1}`}
                bind:value={part.kind}
                data-first={i ? undefined : ""}
                disabled={busy}
              >
                {#each treatmentKinds(freelance) as [kind] (kind)}<option value={kind}>
                    {shortTreatmentLabels[kind]}
                  </option>{/each}
              </select>
              {#if hasTaxYear(part.kind)}<select
                  class="split-year"
                  aria-label={`Steuerjahr Teil ${i + 1}`}
                  bind:value={part.taxYear}
                  disabled={busy}
                >
                  {#each [...new Set( [...taxYears, part.taxYear] )].sort((a, b) => b - a) as y (y)}<option
                      value={y}
                    >
                      für {y}
                    </option>{/each}
                </select>{:else if part.kind === "vat" && january}<select
                  class="split-year"
                  aria-label={`EÜR-Jahr Teil ${i + 1}`}
                  bind:value={part.taxYear}
                  disabled={busy}
                >
                  <option value={0}>10-Tage-Regel</option>
                  <option value={bookedYear - 1}>für {bookedYear - 1}</option>
                  <option value={bookedYear}>für {bookedYear}</option>
                </select>{/if}
              <span class="amount-field">
                <input
                  aria-label={`Betrag Teil ${i + 1}`}
                  bind:value={part.amount}
                  inputmode="decimal"
                  required
                  disabled={busy}
                /><span class="unit">€</span>
              </span>
              {#if splitParts.length > 2}<button
                  type="button"
                  class="remove-position"
                  aria-label={`Teil ${i + 1} entfernen`}
                  title="Teil entfernen"
                  disabled={busy}
                  onclick={() => splitParts.splice(i, 1)}
                >
                  <Icon name="trash" size={16} />
                </button>{/if}
            </div>{/each}
          <div class="row split-status">
            {#if splitParts.length < 12}<button
                type="button"
                class="text"
                disabled={busy}
                onclick={addPart}
              >
                <Icon name="plus" size={14} /> Teil hinzufügen
              </button>{/if}
            {#if problem && splitParts.some((p) => typedCents(p.amount))}<p
                class="amount-note error"
                role="alert"
              >
                {problem}
              </p>
            {:else if problem}<p class="amount-note">
                Die Teile müssen zusammen {cents(left)} ergeben.
              </p>
            {:else}<p class="amount-note">Die Teile ergeben {cents(left)}.</p>{/if}
          </div>
          <div class="row">
            <label class="note">
              Notiz (optional)<input bind:value={note} maxlength="2000" disabled={busy} />
            </label>
          </div>
        {:else if chosen.key === "treatment:other"}
          <div class="row">
            <label class="note">
              Wofür war das? (optional)<input bind:value={note} maxlength="2000" disabled={busy} />
            </label>
          </div>
        {/if}
      </div>
    {:else}
      {#if suggested.length || legacyMatches.length}<section aria-labelledby="assign-suggested">
          <h3 id="assign-suggested" class="field-title">Passt wahrscheinlich</h3>
          <div class="row-list">
            {#each suggested as x, i (x.key)}<button
                type="button"
                class="row row-choice"
                data-first={i ? undefined : ""}
                disabled={busy}
                onclick={() => choose(x)}
              >
                <span class="row-text"><strong>{x.title}</strong><small>{x.detail}</small></span>
              </button>{/each}
            {#each legacyMatches as match (match.document.id)}<button
                type="button"
                class="row row-choice"
                disabled={busy}
                onclick={() => onincome(match)}
              >
                <span class="row-text">
                  <strong>
                    {match.document.number || "Ohne Nummer"} · {match.document.partner}
                  </strong><small>Aus dem Altbestand, passt: {match.reasons?.join(", ")}</small>
                </span>
              </button>{/each}
          </div>
        </section>{/if}
      <section aria-labelledby="assign-other">
        <h3 id="assign-other" class="field-title">
          {suggested.length || legacyMatches.length ? "Oder" : "Wozu gehört der Bankumsatz?"}
        </h3>
        <div class="row-list">
          {#if others.length}<button
              type="button"
              class="row row-choice"
              data-first={suggested.length || legacyMatches.length ? undefined : ""}
              class:open={open === "invoices"}
              aria-expanded={open === "invoices"}
              disabled={busy}
              onclick={() => (open = open === "invoices" ? "" : "invoices")}
            >
              <span class="row-text">
                <strong>
                  {others.length < invoices.length ? "Andere offene Rechnung" : "Offene Rechnung"}
                </strong><small>
                  {others.length === 1 ? "1 Rechnung" : `${others.length} Rechnungen`}
                </small>
              </span>
            </button>
            {#if open === "invoices"}<div class="row picker" use:reveal>
                {#if others.length > 4}<input
                    type="search"
                    aria-label="Offene Rechnungen durchsuchen"
                    placeholder="Nummer, Name oder Betrag suchen"
                    bind:value={query}
                    disabled={busy}
                  />{/if}
                {#each found.slice(0, 6) as invoice (`${invoice.direction}:${invoice.id}`)}<button
                    type="button"
                    class="pick"
                    disabled={busy}
                    onclick={() =>
                      choose(
                        invoiceChoice(
                          invoice,
                          `${money(invoice.remaining, invoice.currency)} offen`,
                        ),
                      )}
                  >
                    <span>
                      {[invoice.number, invoice.partner].filter(Boolean).join(" · ")}
                    </span><span class="sum">{money(invoice.remaining, invoice.currency)}</span>
                  </button>{:else}<p class="empty">Keine passende Rechnung.</p>{/each}
                {#if found.length > 6}<p class="empty">
                    Noch {found.length - 6} weitere, grenze die Suche ein.
                  </p>{/if}
              </div>{/if}{/if}
          {#if euro && outgoing && untouched}<button
              type="button"
              class="row row-choice"
              disabled={busy}
              onclick={onexpense}
            >
              <span class="row-text">
                <strong>Neue Ausgabe</strong><small>Mit oder ohne Beleg erfassen</small>
              </span>
            </button>{:else if euro && !outgoing}<button
              type="button"
              class="row row-choice"
              disabled={busy}
              onclick={() => onincome(null)}
            >
              <span class="row-text">
                <strong>Neue Einnahme oder Erstattung</strong><small>
                  Ohne Rechnung aus dieser App
                </small>
              </span>
            </button>{/if}
          {#if untouched}<button
              type="button"
              class="row row-choice"
              class:open={open === "treatments"}
              aria-expanded={open === "treatments"}
              disabled={busy}
              onclick={() => (open = open === "treatments" ? "" : "treatments")}
            >
              <span class="row-text">
                <strong>Etwas anderes</strong><small>
                  Umsatzsteuer, Umbuchung, Privat, Darlehen …
                </small>
              </span>
            </button>{/if}
          {#if untouched && open === "treatments"}<div class="row picker" use:reveal>
              {#each treatmentKinds(freelance) as [kind, label] (kind)}<button
                  type="button"
                  class="pick"
                  disabled={busy}
                  onclick={() => choose(treatmentChoice(kind))}
                >
                  <span>{label}</span>
                </button>{/each}
              {#if euro}<button
                  type="button"
                  class="pick"
                  disabled={busy}
                  onclick={() =>
                    choose(
                      splitChoice(
                        "Zum Beispiel Einkommensteuer und Umsatzsteuer in einer Abbuchung. Jeder Teil zählt, wo seine Art zählt.",
                      ),
                    )}
                >
                  <span>Auf mehrere aufteilen</span>
                </button>{/if}
            </div>{/if}
        </div>
      </section>
    {/if}
  </div>
  {#snippet footer()}
    {#if !chosen && booking.source === "csv" && !review.twin}<button
        class="danger-text"
        type="button"
        disabled={busy}
        onclick={onremove}
      >
        Bankumsatz entfernen
      </button>{/if}
    <button class="secondary" type="button" disabled={busy} onclick={onclose}>Abbrechen</button>
    {#if chosen}<button class="primary" type="submit" disabled={busy || !!problem}>
        Zuordnen
      </button>{/if}
  {/snippet}
</FormDialog>

<style>
  .amount {
    display: flex;
    flex: 1 1 100%;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
  }
  .amount-field {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .amount-field input {
    width: 132px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .unit {
    color: var(--theme-muted);
    font-size: 13px;
  }
  .amount-note {
    margin: 8px 0 0;
    color: var(--theme-muted);
    font-size: 12px;
  }
  .amount-note.error {
    color: var(--theme-error-text);
  }
  /* Kind, year and amount of a part stand in one line while there is room. */
  /* The dialog makes every field full width; these stand next to each other. */
  .row-list > .split-part > .split-kind {
    flex: 1 1 10rem;
    width: auto;
    min-width: 0;
  }
  .row-list > .split-part > .split-year {
    flex: none;
    width: auto;
    /* Fits "10-Tage-Regel", so the year of every part lines up. */
    min-width: 8.5rem;
  }
  .split-part > .remove-position {
    min-width: 0;
    margin-left: 0;
  }
  .split-status > .amount-note {
    flex: 1 1 12rem;
    margin: 0;
    text-align: right;
  }
  .split-status > button {
    margin-left: 0;
  }
  .note {
    display: grid;
    flex: 1 1 100%;
    gap: var(--ui-label-gap);
  }
  .note input {
    width: 100%;
  }
  .note small {
    font-size: 12px;
    font-weight: 400;
    line-height: 1.45;
    color: var(--theme-muted);
  }
  .row-choice.open::after {
    transform: rotate(45deg);
  }
  .row-list > .picker {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
    padding: 6px;
    background: var(--theme-surface-muted);
  }
  .row-list > .picker > input {
    width: 100%;
    margin-bottom: 4px;
  }
  .row-list > .picker > .pick {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    width: 100%;
    min-width: 0;
    margin: 0;
    padding: 8px;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--theme-text);
    font-size: 13px;
    text-align: left;
  }
  .pick:hover:not(:disabled) {
    background: var(--theme-hover);
  }
  .pick span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .pick .sum {
    flex: none;
    color: var(--theme-muted);
    font-variant-numeric: tabular-nums;
  }
  .empty {
    margin: 0;
    padding: 8px;
    color: var(--theme-muted);
    font-size: 12px;
  }
</style>
