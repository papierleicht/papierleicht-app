<script lang="ts">
  import Term from "../../components/Term.svelte";
  import DateField from "../../components/DateField.svelte";
  import SettingSection from "../../components/SettingSection.svelte";
  import { onDestroy } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type {
    Payment,
    PaymentBalance,
    PaymentMethod,
    InstallmentPlan,
  } from "../../../bindings/papierleicht.de/core/store/models";
  import type { CashNotice } from "../../../bindings/papierleicht.de/core/service/models";
  import PaymentStatus from "./PaymentStatus.svelte";
  import AmountBar from "../../components/AmountBar.svelte";
  import { allocate, typedCents } from "../../lib/allocation";
  import Notice from "../../components/Notice.svelte";
  import Icon from "../../components/Icon.svelte";
  import {
    collectable,
    creditSetOff,
    defaultPaymentWay,
    missingOnAbsorbed,
    offsetTotal,
    type PaymentWay,
    paymentDescription,
    paymentTitle,
    paymentWayLabel,
    paymentWays,
    refundOwed,
    settledState,
  } from "../../lib/paymentWorkflow";
  import { dateLabel, decimalInput, localToday, plainDecimal, amountLabel } from "../../lib/format";
  import { shiftDate } from "../../lib/dateInput";
  import { serviceErrorMessage } from "../../lib/errors";
  import Slot from "../../editions/Slot.svelte";
  import MoreMenu, { type MoreMenuItem } from "../../components/MoreMenu.svelte";
  import Undo2Icon from "@lucide/svelte/icons/undo-2";
  import CalendarClockIcon from "@lucide/svelte/icons/calendar-clock";
  import CalendarXIcon from "@lucide/svelte/icons/calendar-x";
  import PercentIcon from "@lucide/svelte/icons/percent";
  import BanIcon from "@lucide/svelte/icons/ban";
  let {
    invoiceID,
    direction = "outgoing",
    onchanged = async () => {},
    onbusychange = (_busy: boolean) => {},
    oncorrection,
  }: {
    invoiceID: string;
    direction?: string;
    onchanged?: () => Promise<void>;
    onbusychange?: (busy: boolean) => void;
    oncorrection?: () => void;
  } = $props();
  let balance = $state<PaymentBalance | null>(null),
    history = $state<Payment[]>([]),
    adjustments = $state<Payment[]>([]),
    methods = $state<Record<string, PaymentMethod | undefined>>({}),
    cashLimit = $state<CashNotice | null>(null),
    cashPreview = $state<CashNotice | null>(null),
    plan = $state<InstallmentPlan | null>(null);
  let mode = $state<"" | "payment" | "refund" | "plan" | "cancel" | "discount" | "writeoff">("");
  let amount = $state(""),
    date = $state(""),
    note = $state(""),
    refundKind = $state<"" | "repaid" | "reduction">(""),
    way = $state<PaymentWay>("noncash"),
    wayOpen = $state(false),
    rate = $state(""),
    first = $state(new Date().toLocaleDateString("sv-SE"));
  let proposed = $state<InstallmentPlan | null>(null),
    revokeID = $state(""),
    revokeReason = $state(""),
    error = $state(""),
    notice = $state(""),
    busy = $state(false);
  let loading = $state(true);
  let loadedID = "",
    loadedDirection = "";
  let version = 0,
    disposed = false;
  async function load(id: string) {
    const v = ++version;
    loading = true;
    error = "";
    try {
      const [o, p, limit] = await Promise.all([
        API.Payments(),
        direction === "outgoing" ? API.InstallmentPlan(id) : Promise.resolve(null),
        API.CashLimit(direction, id),
      ]);
      if (disposed || v !== version) return;
      balance = o.invoices?.find((b) => b.id === id && b.direction === direction) ?? null;
      history = o.payments?.filter((p) => p.invoiceId === id && p.direction === direction) ?? [];
      adjustments =
        o.adjustments?.filter((p) => p.invoiceId === id && p.direction === direction) ?? [];
      methods = o.methods ?? {};
      plan = p;
      cashLimit = limit;
    } catch (e) {
      if (!disposed && v === version)
        error = serviceErrorMessage(
          e,
          "Der Zahlungsstatus konnte nicht geladen werden. Versuche es gleich noch einmal.",
        );
    } finally {
      if (!disposed && v === version) loading = false;
    }
  }
  $effect(() => {
    const id = invoiceID;
    const kind = direction;
    if (id === loadedID && kind === loadedDirection) return;
    loadedID = id;
    loadedDirection = kind;
    mode = "";
    proposed = null;
    revokeID = "";
    notice = "";
    balance = null;
    history = [];
    adjustments = [];
    void load(id);
  });
  onDestroy(() => {
    disposed = true;
    version++;
    onbusychange(false);
  });
  async function perform(action: () => Promise<unknown>, mutation = true) {
    if (busy) return;
    busy = true;
    onbusychange(true);
    error = "";
    notice = "";
    try {
      await action();
      if (mutation) {
        await load(invoiceID);
        await onchanged();
      }
    } catch (e) {
      error = serviceErrorMessage(
        e,
        "Deine Änderung konnte nicht gespeichert werden. Versuche es noch einmal.",
      );
    } finally {
      busy = false;
      if (!disposed) onbusychange(false);
    }
  }
  // Before saving a cash payment the form says whether it reaches a cash limit.
  // A form closed without saving takes its error along.
  function cancel() {
    mode = "";
    error = "";
  }
  function cancelRevoke() {
    revokeID = "";
    error = "";
  }
  // The hint never blocks saving.
  let previewVersion = 0;
  $effect(() => {
    const request =
      (mode === "payment" || mode === "refund") && way === "cash" && balance
        ? {
            invoiceId: invoiceID,
            direction,
            amount: mode === "refund" ? `-${plainDecimal(amount)}` : plainDecimal(amount),
            currency: balance.currency,
            date,
            source: "manual",
            method: "cash",
          }
        : null;
    const v = ++previewVersion;
    if (!request) {
      cashPreview = null;
      return;
    }
    const timer = setTimeout(() => {
      API.CashLimitPreview(request as Payment)
        .then((n) => {
          if (!disposed && v === previewVersion) cashPreview = n;
        })
        .catch(() => {
          if (!disposed && v === previewVersion) cashPreview = null;
        });
    }, 250);
    return () => clearTimeout(timer);
  });
  // One cash notice at a time, in one place: while a payment or refund is being
  // recorded it stands in the form, with the payment once there is an amount.
  /** A form that opens below the fold comes into view. */
  function reveal(node: HTMLElement) {
    requestAnimationFrame(() => node.scrollIntoView({ block: "nearest" }));
  }
  // The bar shows at once what the amount being entered changes.
  const parts = $derived(
    allocate(
      balance?.gross ?? 0,
      balance?.remaining ?? 0,
      mode === "payment" ? typedCents(amount) : 0,
    ),
  );
  // The bar says what is open; the state only adds what it cannot show.
  const status = $derived({
    title: balance ? paymentTitle(balance) : "",
    description:
      balance && !paymentDescription(balance).endsWith(" offen") ? paymentDescription(balance) : "",
    overdue: balance?.state === "überfällig" || balance?.planNeedsReview,
    paid: !!balance && settledState(balance),
  });
  // A correction with a negative total is settled by paying the money back.
  const owesRefund = $derived(!!balance && refundOwed(balance) > 0);
  // Skonto and write-offs sit in the list with the payments, oldest first.
  const entries = $derived(
    [...history, ...adjustments].sort(
      (a, b) => a.date.localeCompare(b.date) || a.createdAt.localeCompare(b.createdAt),
    ),
  );
  const defaultSkontoReason = "Skonto abgezogen";
  const isAdjustment = (p: Payment) => p.method === "discount" || p.method === "writeoff";
  const recording = $derived(mode === "payment" || mode === "refund");
  const adjusting = $derived(mode === "discount" || mode === "writeoff");
  const formNotice = $derived(cashPreview ?? cashLimit);
  // Payments settled by offset count as paid; the status says how much.
  const offset = $derived(offsetTotal(history, methods));
  // A negative correction already says the price went down: its refund only pays it out.
  const askRefundKind = $derived(
    mode === "refund" &&
      direction === "outgoing" &&
      !balance?.credit &&
      !(Number(balance?.gross) < 0),
  );
  function start(next: typeof mode) {
    mode = next;
    note = "";
    proposed = null;
    refundKind = "";
    way = defaultPaymentWay(balance);
    wayOpen = false;
    if (next === "refund")
      amount = Number(balance?.overpaid) > 0 ? decimalInput(balance?.overpaid ?? "") : "";
    else if (next === "discount" || next === "writeoff") {
      amount = decimalInput(String(balance ? collectable(balance) : ""));
      date = localToday();
    } else amount = decimalInput(balance?.remaining ?? "");
  }
  async function saveAdjustment() {
    if (!balance) return;
    const kind = mode;
    await perform(async () => {
      await API.RecordAdjustment(
        direction,
        kind,
        invoiceID,
        plainDecimal(amount),
        date,
        note.trim() || (kind === "discount" ? defaultSkontoReason : ""),
      );
      mode = "";
      notice = kind === "discount" ? "Skonto gespeichert." : "Forderung ausgebucht.";
    });
  }
  async function savePayment() {
    if (!balance || (askRefundKind && !refundKind)) return;
    await perform(async () => {
      const a = plainDecimal(amount);
      await API.RecordPayment({
        invoiceId: invoiceID,
        direction,
        amount: mode === "refund" ? `-${a}` : a,
        reduction: mode === "refund" && refundKind === "reduction",
        currency: balance!.currency,
        date,
        source: "manual",
        method: way,
        reason:
          note.trim() ||
          (mode === "refund" ? "Erstattung manuell erfasst" : "Zahlung manuell erfasst"),
      } as Payment);
      mode = "";
      notice = "Zahlung gespeichert.";
    });
  }
  const open = $derived(
    !!balance &&
      balance.state !== "bezahlt" &&
      balance.state !== "verrechnet" &&
      balance.state !== "ausgebucht",
  );
  // An advance another invoice took over takes a payment only to fill what that
  // invoice names as received; refunds, Skonto and instalments belong to the invoice.
  const takenOver = $derived(!!balance?.absorbedBy);
  // A credit note set off against its invoice is done: no money goes either way.
  const setOff = $derived(!!balance && creditSetOff(balance));
  const recordable = $derived(
    !setOff && (!takenOver || (!!balance && missingOnAbsorbed(balance) > 0)),
  );
  // Skonto and write-offs exist for what the customer still owes on an invoice.
  const adjustable = $derived(open && !!balance && !balance.credit && collectable(balance) > 0);
  // Recording a payment is the common case; the rest sits in the "Mehr" menu.
  const moreItems = $derived.by((): MoreMenuItem[] => [
    {
      id: "refund",
      icon: Undo2Icon,
      label: "Erstattung erfassen",
      hint:
        direction === "incoming"
          ? "Geld, das du vom Lieferanten zurückbekommen hast."
          : "Geld, das du dem Kunden zurückgezahlt hast.",
      onclick: () => start("refund"),
    },
    ...(direction === "outgoing" && open
      ? [
          {
            id: "plan",
            icon: CalendarClockIcon,
            label: plan?.active ? "Ratenvereinbarung ändern" : "Ratenzahlung vereinbaren",
            hint: "Verteilt den Restbetrag auf monatliche Raten. Die Rechnung bleibt gleich.",
            onclick: () => start("plan"),
          },
        ]
      : []),
    ...(adjustable
      ? [
          {
            id: "discount",
            icon: PercentIcon,
            label: "Skonto abziehen",
            hint:
              direction === "incoming"
                ? "Du hast weniger gezahlt, weil du Skonto abgezogen hast. Den Rest schließt die App ohne Zahlung ab."
                : "Der Kunde hat weniger gezahlt, weil er Skonto abgezogen hat. Den Rest schließt die App ohne Zahlung ab.",
            onclick: () => start("discount"),
          },
          ...(direction === "outgoing"
            ? [
                {
                  id: "writeoff",
                  icon: BanIcon,
                  danger: true,
                  label: "Als uneinbringlich ausbuchen",
                  hint: "Du rechnest nicht mehr damit, dass der Kunde zahlt. Die App mahnt den Rest nicht mehr an.",
                  onclick: () => start("writeoff"),
                },
              ]
            : []),
        ]
      : []),
    ...(plan?.active
      ? [
          {
            id: "cancel",
            icon: CalendarXIcon,
            danger: true,
            label: "Ratenzahlung aufheben",
            hint: "Danach gilt wieder die Fälligkeit der Rechnung.",
            onclick: () => start("cancel"),
          },
        ]
      : []),
  ]);
</script>

<section class="sheet-card invoice-payments" aria-label="Zahlungsstatus">
  {#if error}<p role="alert" class="error">{error}</p>{/if}
  {#if notice}<p role="status">{notice}</p>{/if}
  {#if balance}
    <div class="payment-heading">
      <div>
        <h3>{direction === "incoming" ? "Bezahlung" : "Zahlungseingang"}</h3>
        <!-- An outgoing invoice names its state once, at the top of the page. -->
        {#if direction === "incoming"}<PaymentStatus
            summary={status}
          />{:else if status.description}<p class="payment-note">
            {status.description}
          </p>{/if}
      </div>
      <div class="payment-actions">
        {#if owesRefund}<button
            class="secondary"
            disabled={busy}
            aria-expanded={mode === "refund"}
            onclick={() => start("refund")}
          >
            <Icon name="plus" size={16} /> Erstattung erfassen
          </button>{:else if recordable}<button
            class="secondary"
            disabled={busy}
            aria-expanded={mode === "payment"}
            onclick={() => start("payment")}
          >
            <Icon name="plus" size={16} /> Zahlung erfassen
          </button>{/if}
        {#if !takenOver && !setOff}<MoreMenu
            items={moreItems}
            disabled={busy}
            title="Weitere Zahlungsaktionen"
          />{/if}
      </div>
    </div>
    {#if parts.total}<AmountBar
        {parts}
        label="Bezahlter Teil der Rechnung"
        left={`${amountLabel((parts.done + parts.now + parts.over) / 100, balance.currency)} von ${amountLabel(parts.total / 100, balance.currency)}${offset ? `, davon ${amountLabel(offset, balance.currency)} verrechnet` : ""}${balance.adjusted ? `, davon ${amountLabel(balance.adjusted, balance.currency)} ohne Zahlung ausgeglichen` : ""}`}
        right={parts.over
          ? `${amountLabel(parts.over / 100, balance.currency)} zu viel`
          : parts.open
            ? `${amountLabel(parts.open / 100, balance.currency)} offen`
            : balance.state === "ausgebucht"
              ? "ausgebucht"
              : "vollständig bezahlt"}
      />{/if}
    {#if cashLimit && !recording}<Notice
        tone={cashLimit.rule === "ban" ? "error" : "warning"}
        title={cashLimit.title}
      >
        <p>{cashLimit.message} Mehr dazu: <Term id="barzahlung" />.</p>
      </Notice>{/if}
    {#if balance.awaitingCredit}<Notice tone="warning" role="note">
        <p>
          {amountLabel(balance.awaitingCredit, balance.currency)} hast du als Minderung erstattet. Die
          App mahnt diesen Betrag nicht an. In die Umsatzsteuer geht die Minderung erst mit einer Rechnungskorrektur
          ein.
        </p>
        {#snippet actions()}{#if oncorrection}<button
              class="secondary"
              disabled={busy}
              onclick={oncorrection}
            >
              Rechnungskorrektur erstellen
            </button>{/if}{/snippet}
      </Notice>{/if}
    {#if recording}<form
        use:reveal
        onsubmit={(e) => {
          e.preventDefault();
          void savePayment();
        }}
      >
        <h4>{mode === "refund" ? "Erstattung" : "Zahlung"} erfassen</h4>
        {#if askRefundKind}<fieldset class="refund-kind" disabled={busy}>
            <legend>Schuldet der Kunde den Betrag noch?</legend>
            <label>
              <input type="radio" bind:group={refundKind} value="repaid" required />
              <span>
                Ja, ich zahle nur Zuviel oder eine Fehlbuchung zurück<small>
                  Der Rechnungsbetrag bleibt geschuldet. Was danach offen ist, kann die App
                  anmahnen.
                </small>
              </span>
            </label><label>
              <input type="radio" bind:group={refundKind} value="reduction" required />
              <span>
                Nein, der Preis sinkt, etwa durch Rückgabe oder Storno<small>
                  Die App mahnt den Betrag nicht an. Eine solche <Term id="minderung">
                    Minderung
                  </Term> berichtigst du in der Regel mit einer Rechnungskorrektur.
                </small>
              </span>
            </label>
          </fieldset>{/if}
        <div class="fields">
          <label>
            Betrag in {balance.currency}<input
              bind:value={amount}
              inputmode="decimal"
              required
              disabled={busy}
            />
          </label><label>
            Datum<DateField
              bind:value={date}
              required
              disabled={busy}
              shortcuts={[
                { label: "Heute", value: localToday() },
                { label: "Gestern", value: shiftDate(localToday(), -1) },
              ]}
            />
          </label>
        </div>
        <label>Notiz (optional)<input bind:value={note} maxlength="2000" disabled={busy} /></label>
        <SettingSection
          title="Zahlungsweg"
          summary={paymentWays.find((option) => option.id === way)?.label ?? ""}
          bind:open={wayOpen}
        >
          <fieldset class="payment-way" disabled={busy} aria-label="Zahlungsweg">
            {#each paymentWays as option (option.id)}<label>
                <input type="radio" bind:group={way} value={option.id} />
                <span>{option.label}<small>{option.hint}</small></span>
              </label>{/each}
          </fieldset>
        </SettingSection>
        {#if formNotice}<Notice
            tone={formNotice.rule === "ban" ? "error" : "warning"}
            title={`${cashPreview ? "Mit dieser Zahlung: " : ""}${formNotice.title}`}
          >
            <p>{formNotice.message}</p>
            {#if cashPreview}<p>Du kannst die Zahlung trotzdem speichern.</p>{/if}
          </Notice>{/if}
        <Slot
          name="payment.dialog.before-save"
          props={{
            invoiceId: invoiceID,
            direction: direction === "incoming" ? "incoming" : "outgoing",
            amount: mode === "refund" ? `-${plainDecimal(amount)}` : plainDecimal(amount),
            date,
            method: way,
            // The app's one notice: with this payment, or the invoice's cash so
            // far (also while the amount is empty).
            cashHint: !!formNotice,
          }}
        />
        <div class="form-actions">
          <button class="primary" disabled={busy || (askRefundKind && !refundKind)}>
            Speichern
          </button>
          <button type="button" class="secondary" disabled={busy} onclick={cancel}>
            Abbrechen
          </button>
        </div>
      </form>{/if}
    {#if adjusting}<form
        use:reveal
        onsubmit={(e) => {
          e.preventDefault();
          void saveAdjustment();
        }}
      >
        <h4>
          {#if mode === "discount"}Skonto abziehen{:else}Als uneinbringlich <Term id="ausbuchen">
              ausbuchen
            </Term>{/if}
        </h4>
        {#if mode === "discount" && direction === "incoming"}<p class="hint">
            Der Betrag ist der Teil der Rechnung, den du abgezogen hast, brutto. Die App schließt
            ihn ab, ohne eine Zahlung zu erfassen. Deine Vorsteuer kürzt sie im
            Voranmeldungszeitraum des Datums um den Anteil des Skontos.
          </p>{:else if mode === "discount"}<p class="hint">
            Der Betrag ist der Teil der Rechnung, den der Kunde abgezogen hat, brutto. Die App
            schließt ihn ab, ohne eine Zahlung zu erfassen. Versteuerst du nach <Term
              id="soll-versteuerung"
            >
              Leistung (Soll)
            </Term>, korrigiert sie die Umsatzsteuer im Voranmeldungszeitraum des Datums.
            Versteuerst du nach
            <Term id="ist-versteuerung">Zahlung (Ist)</Term> oder bist du Kleinunternehmer, ändert sich
            in der Steuer nichts.
          </p>{:else}<p class="hint">
            Uneinbringlich ist eine <Term id="forderung">Forderung</Term> nicht schon bei verspäteter
            Zahlung, sondern wenn du nicht mehr mit Geld rechnest, etwa bei Insolvenz, erfolgloser Vollstreckung
            oder wenn der Kunde endgültig nicht zahlt. Das entscheidest du. Versteuerst du nach <Term
              id="soll-versteuerung"
            >
              Leistung (Soll)
            </Term>, korrigiert die App die Umsatzsteuer im Voranmeldungszeitraum des Datums. Zahlt
            der Kunde später doch, hebe die Ausbuchung auf und erfasse die Zahlung.
          </p>{/if}
        <div class="fields">
          <label>
            Betrag in {balance.currency}<input
              bind:value={amount}
              inputmode="decimal"
              required
              disabled={busy}
            />
          </label><label>
            Datum<DateField
              bind:value={date}
              required
              disabled={busy}
              shortcuts={[
                { label: "Heute", value: localToday() },
                { label: "Gestern", value: shiftDate(localToday(), -1) },
              ]}
            />
          </label>
        </div>
        <label>
          {mode === "discount" ? "Notiz (optional)" : "Grund der Ausbuchung"}<input
            bind:value={note}
            required={mode === "writeoff"}
            maxlength="2000"
            disabled={busy}
            placeholder={mode === "discount"
              ? "2 % Skonto laut Vereinbarung"
              : "Zum Beispiel: Insolvenzverfahren eröffnet"}
          />
        </label>
        <div class="form-actions">
          <button class="primary" disabled={busy}>Speichern</button>
          <button type="button" class="secondary" disabled={busy} onclick={cancel}>
            Abbrechen
          </button>
        </div>
      </form>{/if}
    {#if mode === "plan"}<form
        onsubmit={(e) => {
          e.preventDefault();
          void perform(async () => {
            const plan = await API.PreviewInstallments(invoiceID, plainDecimal(rate), first);
            proposed = {
              ...plan,
              rates: plan.rates?.map((r) => ({ ...r, amount: decimalInput(r.amount) })) ?? [],
            };
          }, false);
        }}
      >
        <h4>Ratenzahlung vereinbaren</h4>
        <p>
          Der aktuelle Restbetrag von {amountLabel(balance.remaining, balance.currency)} wird auf monatliche
          Raten verteilt. Die Rechnung selbst ändert sich nicht.
        </p>
        <div class="fields">
          <label>
            Monatliche Rate in {balance.currency}<input
              bind:value={rate}
              oninput={() => (proposed = null)}
              inputmode="decimal"
              required
              disabled={busy}
            />
          </label><label>
            Erste Fälligkeit<DateField
              bind:value={first}
              oninput={() => (proposed = null)}
              required
              disabled={busy}
            />
          </label>
        </div>
        <label>
          Notiz zur Vereinbarung (optional)<input
            bind:value={note}
            maxlength="2000"
            disabled={busy}
          />
        </label>
        <div class="form-actions">
          <button class={proposed ? "secondary" : "primary"} disabled={busy}>
            Ratenplan anzeigen
          </button>
          <button type="button" class="secondary" disabled={busy} onclick={cancel}>
            Abbrechen
          </button>
        </div>
      </form>
      {#if proposed}<div class="plan">
          <h4>Vorschau der Vereinbarung</h4>
          {#each proposed.rates ?? [] as r}<p>
              {dateLabel(r.date)} · {amountLabel(plainDecimal(r.amount), balance.currency)}
            </p>{/each}
          <SettingSection
            title="Raten einzeln anpassen"
            action="Anpassen"
            summary={`${proposed.rates?.length ?? 0} Raten, Termine und Beträge änderbar`}
          >
            {#each proposed.rates ?? [] as r, i}<div class="fields">
                <label>
                  Fälligkeit Rate {i + 1}<DateField bind:value={r.date} disabled={busy} />
                </label><label>
                  Betrag Rate {i + 1} in {balance.currency}<input
                    bind:value={r.amount}
                    inputmode="decimal"
                    disabled={busy}
                  />
                </label>
              </div>{/each}
          </SettingSection>
          <button
            class="primary"
            disabled={busy}
            onclick={() =>
              perform(async () => {
                await API.SaveInstallmentPlan({
                  ...proposed!,
                  rates:
                    proposed!.rates?.map((r) => ({ ...r, amount: plainDecimal(r.amount) })) ?? [],
                  note,
                });
                mode = "";
                proposed = null;
                notice =
                  "Ratenvereinbarung gespeichert. Die App berücksichtigt jetzt die vereinbarten Termine.";
              })}
          >
            Vereinbarung speichern
          </button>
        </div>{/if}{/if}
    {#if mode === "cancel"}<form
        onsubmit={(e) => {
          e.preventDefault();
          void perform(async () => {
            await API.SaveInstallmentPlan({ ...plan!, active: false, note });
            mode = "";
            notice = "Ratenvereinbarung aufgehoben.";
          });
        }}
      >
        <label>
          Grund der Aufhebung<input bind:value={note} required maxlength="2000" disabled={busy} />
        </label>
        <div class="form-actions">
          <button class="primary" disabled={busy}>Vereinbarung aufheben</button>
          <button type="button" class="secondary" disabled={busy} onclick={cancel}>
            Abbrechen
          </button>
        </div>
      </form>{/if}
    {#if entries.length}<ul class="payment-history" aria-label="Erfasste Zahlungen">
        {#each entries as p}<li>
            <span class="payment-entry">
              <strong>{amountLabel(p.amount, p.currency)}</strong> · {dateLabel(p.date)}<small>
                {#if isAdjustment(p)}{p.method === "discount"
                    ? "Skonto"
                    : "Ausgebucht, keine Zahlung"}{p.reason === defaultSkontoReason
                    ? ""
                    : ` · ${p.reason}`}{:else}{p.source === "bank"
                    ? "Bankabgleich"
                    : p.source === "csv"
                      ? "Kontoimport"
                      : p.source === "shop"
                        ? "Shop"
                        : p.bookingId
                          ? "Manuell erfasst, mit Bankumsatz verknüpft"
                          : "Manuell erfasst"}{paymentWayLabel(methods[p.id])
                    ? ` · ${paymentWayLabel(methods[p.id])}`
                    : ""} · {p.reason}{/if}
              </small>{#if p.revokedAt}<small>
                  Aufgehoben: {p.revocationReason} · {dateLabel(p.revokedAt.slice(0, 10))}
                </small>{/if}
            </span>{#if !p.revokedAt}<button
                class="secondary"
                title={isAdjustment(p)
                  ? "Diesen Eintrag aufheben"
                  : "Zuordnung dieser Zahlung korrigieren"}
                disabled={busy}
                onclick={() => {
                  revokeID = p.id;
                  revokeReason = "";
                }}
              >
                {isAdjustment(p) ? "Aufheben" : "Korrigieren"}
              </button>{/if}
          </li>{/each}
      </ul>{:else}<p class="hint">
        Noch keine Zahlung erfasst. Beim Abruf deines Bankkontos ordnet die App Zahlungen
        automatisch zu.
      </p>{/if}
    {#if revokeID}<form
        onsubmit={(e) => {
          e.preventDefault();
          void perform(async () => {
            await API.RevokePayment(revokeID, revokeReason);
            revokeID = "";
            notice = "Zuordnung aufgehoben. Der Restbetrag ist aktualisiert.";
          });
        }}
      >
        <p class="hint">
          Stimmt nur der Zahlungsweg nicht, hebe die Zahlung auf und erfasse sie danach mit dem
          richtigen Zahlungsweg neu.
        </p>
        <label>
          Grund der Korrektur<input
            bind:value={revokeReason}
            required
            maxlength="2000"
            disabled={busy}
          />
        </label>
        <div class="form-actions">
          <button class="primary" disabled={busy}>Zuordnung aufheben</button>
          <button class="secondary" type="button" disabled={busy} onclick={cancelRevoke}>
            Abbrechen
          </button>
        </div>
      </form>{/if}
    {#if plan?.active}<div class="plan">
        <h4>Vereinbarte Raten</h4>
        {#each plan.rates ?? [] as r}<p>
            {dateLabel(r.date)} · {amountLabel(r.amount, plan.currency)}
          </p>{/each}{#if plan.note}<p>{plan.note}</p>{/if}
      </div>{/if}
  {:else if loading}<p class="hint" role="status">
      Zahlungsstatus wird geladen …
    </p>{:else if !error}<p class="hint">
      Für diesen Beleg konnte die App keinen Rechnungsbetrag auslesen. Erfasse die Beträge, dann
      ordnest du ihn unter „Belege“ oder „Zuordnen“ einem Bankumsatz zu.
    </p>{/if}
</section>

<style>
  .invoice-payments {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
    font-size: 13px;
    line-height: 1.5;
  }
  .invoice-payments > p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .payment-heading {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 12px 16px;
    align-items: start;
  }
  .payment-heading > div:first-child {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  h3,
  h4 {
    margin: 0;
    font-size: var(--ui-subsection-title-size);
    font-weight: 600;
    line-height: 1.4;
  }
  .payment-actions,
  .form-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .payment-actions {
    margin-left: auto;
  }
  small {
    display: block;
    color: var(--theme-muted);
    font-size: 12px;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  .hint {
    color: var(--theme-muted);
    font-size: 12px;
  }
  label {
    display: grid;
    gap: var(--ui-label-gap);
    min-width: 0;
  }
  input {
    width: 100%;
    min-width: 0;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
    gap: 16px;
  }
  form,
  .plan {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
    scroll-margin-bottom: 24px;
    padding-top: 16px;
    border-top: 1px solid var(--theme-border);
  }
  :is(form, .plan) > p {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .plan > button {
    justify-self: start;
  }
  :is(form, .plan) > :global(.setting-section) {
    margin-top: 0;
  }
  .refund-kind,
  .payment-way {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 24px;
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .refund-kind {
    flex-direction: column;
  }
  .refund-kind legend {
    margin-bottom: 8px;
    font-weight: 600;
  }
  .payment-way label {
    flex: 1 1 14rem;
  }
  .refund-kind label,
  .payment-way label {
    display: flex;
    gap: 8px;
    align-items: start;
  }
  .refund-kind label span,
  .payment-way label span {
    min-width: 0;
  }
  .refund-kind input,
  .payment-way input {
    width: auto;
  }
  .payment-history {
    margin: 0;
    padding: 0;
    border-top: 1px solid var(--theme-border);
    list-style: none;
  }
  .payment-history li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding: 12px 0;
  }
  .payment-history li + li {
    border-top: 1px solid var(--theme-border);
  }
  .payment-history li:last-child {
    padding-bottom: 0;
  }
  .payment-entry {
    flex: 1 1 14rem;
    min-width: 0;
  }
  .payment-history button {
    margin-left: auto;
  }
  .error {
    color: var(--theme-error-text);
  }
  @media (max-width: 720px) {
    .fields {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
