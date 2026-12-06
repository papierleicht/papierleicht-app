<script lang="ts">
  import type {
    FinanceEntry,
    FinanceReport,
  } from "../../../bindings/papierleicht.de/core/service/models";
  import EntriesDialog from "./EntriesDialog.svelte";
  import { amountLabel, dateLabel, localToday } from "../../lib/format";
  import { cashOnHand } from "../../lib/coverage";

  // One bar like an election result, valued today and independent of the chosen
  // period: what the business has and will receive on the left, what still goes
  // out on the right. Paid expenses are already part of the balance and do not
  // appear again, unless they were paid by bank and the balance does not show
  // them yet: those go out next to what is still to pay, and money recorded as
  // received that has not reached the account counts like an open invoice.
  // Cash that a module reports sits next to the balance: paid in cash, it is
  // neither on the account nor open. When the left side is longer than the
  // right, the money covers everything that is still to pay. The tax reserve in the report is
  // valued today whatever its period: every year whose tax is not paid yet.
  let {
    report,
    failed = false,
    onaddbalance,
  }: { report: FinanceReport | null; failed?: boolean; onaddbalance?: () => void } = $props();
  const today = localToday();

  type Part = {
    id: string;
    label: string;
    amount: number;
    hint: string;
    tone: string;
    // What a click on the row lists: the invoices, balances or tax lines behind it.
    entries: FinanceEntry[];
  };
  let shown = $state<Part | null>(null);
  const num = (value: string | undefined) => Math.abs(Number(value ?? 0)) || 0;
  const yearList = new Intl.ListFormat("de", { type: "conjunction" });
  // Names what the reserve is for, and its years once an earlier one is among them.
  function reserveLabel(r: FinanceReport) {
    const tradeTax = r.tradeTaxReserve?.available ?? false;
    const years = (r.taxYears ?? []).filter(
      (y) =>
        (!y.incomeTaxSettled && Number(y.incomeTaxReserve) > 0) ||
        (y.tradeTax && !y.tradeTaxSettled && Number(y.tradeTaxReserve) > 0),
    );
    const taxes = tradeTax ? "Einkommen- und Gewerbesteuer" : "Einkommensteuer";
    return years.some((y) => !y.running)
      ? `Rücklage ${taxes} ${yearList.format(years.map((y) => String(y.year)))}`
      : `Rücklage ${taxes}`;
  }

  const view = $derived.by(() => {
    if (!report) return null;
    const balance = Number(report.bankBalance.amount) || 0;
    const hasBalance = report.bankBalance.available;
    const cash = cashOnHand(report);
    const receivables = num(report.receivables.amount);
    const payables = num(report.payables.amount);
    // Older reports without the fields know nothing in transit.
    const leaving = report.inTransitOut?.entries ?? [];
    const arriving = report.inTransitIn?.entries ?? [];
    const outTransit = num(report.inTransitOut?.amount);
    const inTransit = num(report.inTransitIn?.amount);
    const taxes =
      num(report.vatReserve.amount) +
      num(report.incomeTaxReserve.amount) +
      num(report.tradeTaxReserve?.amount);
    // Older reports without the field count no tax on open invoices.
    const pending = num(report.pendingTax?.amount);
    const overdue = (report.receivables.entries ?? []).filter((e) => e.date && e.date < today);
    const latest = (report.bankBalance.entries ?? []).reduce(
      (date, e) => (e.date > date ? e.date : date),
      "",
    );
    const has: Part[] = [];
    const owes: Part[] = [];
    if (hasBalance && balance > 0)
      has.push({
        id: "balance",
        label: "Kontostand",
        amount: balance,
        hint: latest ? `Stand ${dateLabel(latest)}` : "",
        tone: "in-sure",
        entries: report.bankBalance.entries ?? [],
      });
    if (cash.amount > 0)
      has.push({
        id: "cash",
        label: "Bargeld in der Kasse",
        amount: cash.amount,
        hint: cash.latest ? `Stand ${dateLabel(cash.latest)}` : "",
        tone: "in-cash",
        entries: cash.entries,
      });
    const open = report.receivables.entries?.length ?? 0;
    has.push({
      id: "receivables",
      label: "Kommt noch rein",
      amount: receivables + inTransit,
      hint: [
        `${open} offene ${open === 1 ? "Rechnung" : "Rechnungen"}`,
        overdue.length ? `${overdue.length} überfällig` : "",
        arriving.length
          ? `${arriving.length} ${arriving.length === 1 ? "Zahlung" : "Zahlungen"} noch nicht gutgeschrieben`
          : "",
      ]
        .filter(Boolean)
        .join(", "),
      tone: "in-open",
      entries: [...(report.receivables.entries ?? []), ...arriving],
    });
    // An overdrawn account is money owed to the bank.
    if (hasBalance && balance < 0)
      owes.push({
        id: "overdraft",
        label: "Konto im Minus",
        amount: -balance,
        hint: latest ? `Stand ${dateLabel(latest)}` : "",
        tone: "out-sure",
        entries: report.bankBalance.entries ?? [],
      });
    owes.push({
      id: "in-transit",
      label: "Bezahlt, noch nicht abgebucht",
      amount: outTransit,
      hint: `${leaving.length} ${leaving.length === 1 ? "Zahlung" : "Zahlungen"}, noch ohne Bankumsatz`,
      tone: "out-sure",
      entries: leaving,
    });
    owes.push({
      id: "payables",
      label: "Muss noch bezahlt werden",
      amount: payables,
      hint: `${report.payables.entries?.length ?? 0} offene Eingangsrechnungen`,
      tone: "out-sure",
      entries: report.payables.entries ?? [],
    });
    owes.push({
      id: "taxes",
      label: "Steuer-Topf",
      amount: taxes,
      hint: report.incomeTaxReserve.available
        ? `Offene Umsatzsteuer und ${reserveLabel(report)}`
        : "Offene Umsatzsteuer, ohne Rücklage Einkommensteuer",
      tone: "out-open",
      entries: [
        ...(report.vatReserve.entries ?? []),
        ...(report.incomeTaxReserve.entries ?? []),
        ...(report.tradeTaxReserve?.entries ?? []),
      ],
    });
    // Only once customers pay: it lowers what is expected to remain, not what
    // is free today, and sits in the middle like the open invoices.
    owes.push({
      id: "pending",
      label: "Steuern auf offene Rechnungen",
      amount: pending,
      hint: "Fällt erst an, wenn Kunden zahlen",
      tone: "out-later",
      entries: report.pendingTax?.entries ?? [],
    });
    const total = [...has, ...owes].reduce((sum, p) => sum + p.amount, 0);
    const expected =
      balance + cash.amount + receivables + inTransit - outTransit - payables - taxes - pending;
    const free = balance + cash.amount - outTransit - payables - taxes;
    return { hasBalance, has, owes, total, expected, free };
  });

  const share = (amount: number) => (view && view.total > 0 ? (amount / view.total) * 100 : 0);
  // The inner, pale parts sit in the middle; certain money sits outside.
  const bar = $derived(view ? [...view.has, ...[...view.owes].reverse()] : []);
  const visible = $derived(bar.filter((part) => part.amount > 0));
  const outgoing = (part: Part) => view?.owes.some((p) => p.id === part.id) ?? false;

  // Hovering or focusing a part names it above the bar; a click lists its entries.
  // By id: a part kept in state is a proxy and never identical to the original.
  let hoveredId = $state("");
  const hovered = $derived(visible.find((part) => part.id === hoveredId) ?? null);
  const tipAt = $derived.by(() => {
    if (!hovered) return 50;
    let before = 0;
    for (const part of visible) {
      if (part.id === hoveredId) return before + share(part.amount) / 2;
      before += share(part.amount);
    }
    return 50;
  });
</script>

<section class="coverage" aria-labelledby="coverage-title">
  <header>
    <h2 id="coverage-title">Reicht das Geld?</h2>
    <span class="today">Stand heute</span>
  </header>
  {#if failed}
    <p class="hint">Der Überblick konnte nicht berechnet werden.</p>
  {:else if view}
    {#if !view.hasBalance}
      <p class="missing">
        Ohne Kontostand fehlt die wichtigste Zahl.
        {#if onaddbalance}<button type="button" class="text-button" onclick={onaddbalance}>
            Kontostand eintragen
          </button>{/if}
      </p>
    {/if}
    <p class="headline" class:short={view.expected < 0}>
      {#if view.expected >= 0}
        Voraussichtlich bleiben <strong>{amountLabel(view.expected)}</strong> übrig
      {:else}
        Voraussichtlich fehlen <strong>{amountLabel(-view.expected)}</strong>
      {/if}
    </p>
    {#if view.hasBalance}
      <p class="hint">
        {#if view.free >= 0}
          Auch ohne offene Kundenrechnungen ist alles gedeckt: {amountLabel(view.free)} frei.
        {:else}
          Ohne die offenen Kundenrechnungen fehlen {amountLabel(-view.free)}. Erst wenn Kunden
          zahlen, ist alles gedeckt.
        {/if}
      </p>
    {/if}

    {#if view.total > 0}
      <div class="track" role="group" aria-label="Geld und Eingänge gegen Ausgaben und Steuern">
        <div class="bar">
          {#each visible as part (part.id)}
            <button
              type="button"
              class="segment {part.tone}"
              class:active={hoveredId === part.id}
              style:flex-basis="{share(part.amount)}%"
              aria-label="{part.label}: {outgoing(part) ? '−' : ''}{amountLabel(
                part.amount,
              )}. {part.hint}"
              onmouseenter={() => (hoveredId = part.id)}
              onmouseleave={() => (hoveredId = "")}
              onfocus={() => (hoveredId = part.id)}
              onblur={() => (hoveredId = "")}
              onclick={() => (shown = part)}
            ></button>
          {/each}
        </div>
        {#if hovered}
          <div class="tip" style:--at="{tipAt}%" aria-hidden="true">
            <span class="tip-head"><span class="swatch {hovered.tone}"></span>{hovered.label}</span>
            <strong>{outgoing(hovered) ? "− " : ""}{amountLabel(hovered.amount)}</strong>
            {#if hovered.hint}<span class="tip-note">{hovered.hint}</span>{/if}
            <span class="tip-note">Klicken für die Einträge</span>
          </div>
        {/if}
      </div>
      <div class="scale" aria-hidden="true">
        <span>Geld und Eingänge</span>
        <span>Ausgaben und Steuern</span>
      </div>
    {/if}
  {:else}
    <p class="hint">Wird berechnet …</p>
  {/if}
</section>

{#if shown}
  <EntriesDialog
    title={shown.label}
    description="{amountLabel(shown.amount)} · {shown.hint}"
    entries={shown.entries}
    onclose={() => (shown = null)}
  />
{/if}

<style>
  .coverage {
    --in-sure: var(--theme-accent);
    --in-open: color-mix(in srgb, var(--theme-accent) 38%, var(--theme-surface));
    --out-sure: var(--theme-error-text);
    --out-open: color-mix(in srgb, var(--theme-error-text) 38%, var(--theme-surface));
    background: var(--theme-surface);
    border: 1px solid var(--theme-border);
    border-radius: 12px;
    padding: var(--ui-card-padding);
    min-width: 0;
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 4px 12px;
  }
  /* Size and weight come from the app's section title. */
  h2 {
    margin: 0;
    color: var(--theme-text);
  }
  .today,
  .hint,
  .scale {
    font-size: 12px;
    color: var(--theme-muted);
  }
  .headline {
    margin: 8px 0 2px;
    font-size: 15px;
    color: var(--theme-text);
  }
  .headline strong {
    font-size: 22px;
    font-variant-numeric: tabular-nums;
  }
  .headline.short strong {
    color: var(--theme-error-text);
  }
  .hint {
    margin: 0;
    line-height: 1.5;
  }
  .missing {
    margin: 8px 0 0;
    font-size: 13px;
    color: var(--theme-error-text);
  }
  .track {
    position: relative;
    margin: 12px 0 4px;
    padding: 6px 0;
  }
  .bar {
    display: flex;
    gap: 2px;
    height: 22px;
  }
  .segment {
    padding: 0;
    border: 0;
    cursor: pointer;
    min-width: 2px;
    flex-grow: 0;
    flex-shrink: 1;
  }
  .segment:first-child {
    border-radius: 4px 0 0 4px;
  }
  .segment:last-child {
    border-radius: 0 4px 4px 0;
  }
  .segment:hover,
  .segment:focus-visible,
  .segment.active {
    outline: 2px solid var(--theme-text);
    outline-offset: 1px;
    position: relative;
    z-index: 1;
  }
  /* Above the bar at the hovered part, kept inside the section's width. */
  .tip {
    position: absolute;
    bottom: calc(100% + 4px);
    left: clamp(125px, var(--at), calc(100% - 125px));
    transform: translateX(-50%);
    z-index: 3;
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 220px;
    max-width: 250px;
    padding: 8px 12px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    box-shadow: 0 6px 18px var(--theme-shadow);
    pointer-events: none;
  }
  .tip-head {
    white-space: nowrap;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--theme-text);
  }
  .tip strong {
    font-size: 15px;
    font-variant-numeric: tabular-nums;
    color: var(--theme-text);
  }
  .tip-note {
    font-size: 12px;
    color: var(--theme-muted);
  }
  .scale {
    display: flex;
    justify-content: space-between;
    gap: 12px;
  }
  /* Money that is certain is solid; money that is still expected is hatched. */
  .in-sure {
    background: var(--in-sure);
  }
  /* Cash is as certain as the balance, a shade towards the text to tell them
     apart in light and dark mode. */
  .in-cash {
    background: color-mix(in srgb, var(--in-sure) 68%, var(--theme-text));
  }
  .in-open {
    background: repeating-linear-gradient(
      135deg,
      var(--in-open) 0 5px,
      color-mix(in srgb, var(--in-sure) 55%, var(--theme-surface)) 5px 7px
    );
  }
  .out-sure {
    background: var(--out-sure);
  }
  .out-open {
    background: repeating-linear-gradient(
      45deg,
      var(--out-open) 0 5px,
      color-mix(in srgb, var(--out-sure) 55%, var(--theme-surface)) 5px 7px
    );
  }
  /* Tax that arises only with a customer payment: the diagonal of the tax pot
     beside it, in a red turned slightly towards the warning colour. */
  .out-later {
    --later: color-mix(in srgb, var(--out-sure) 60%, var(--theme-warning-border));
    background: repeating-linear-gradient(
      45deg,
      color-mix(in srgb, var(--later) 38%, var(--theme-surface)) 0 5px,
      color-mix(in srgb, var(--later) 55%, var(--theme-surface)) 5px 7px
    );
  }
  .swatch {
    flex: none;
    width: 12px;
    height: 12px;
    border-radius: 3px;
  }
</style>
