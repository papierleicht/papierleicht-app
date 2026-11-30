<script lang="ts">
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { LegacyMatch } from "../../../bindings/papierleicht.de/core/service/models";
  import { serviceErrorMessage } from "../../lib/errors";
  import { dateLabel } from "../../lib/format";
  import { paymentMoney as money } from "../../lib/paymentWorkflow";

  // A document of the legacy archive as the proof of an income or an expense.
  // Only documents of that side and unsorted ones are offered.
  let {
    side,
    bookingId = "",
    picked = $bindable(null),
    disabled = false,
    onpick = () => {},
  }: {
    /** "outgoing" for incomes, "incoming" for expenses. */
    side: "outgoing" | "incoming";
    /** A bank booking; fitting documents come first. */
    bookingId?: string;
    picked?: LegacyMatch | null;
    disabled?: boolean;
    onpick?: (match: LegacyMatch) => void;
  } = $props();

  let matches = $state<LegacyMatch[]>([]);
  let query = $state("");
  let searched = $state(false);
  let error = $state("");
  let request = 0;

  $effect(() => {
    const [wanted, booking, text] = [side, bookingId, query];
    const current = ++request;
    const timer = setTimeout(async () => {
      try {
        const found = (await API.LegacyMatches(wanted, booking, text)) ?? [];
        if (current !== request) return;
        matches = found;
        searched = true;
        error = "";
      } catch (cause) {
        if (current === request)
          error = serviceErrorMessage(cause, "Der Altbestand konnte nicht durchsucht werden.");
      }
    }, 200);
    return () => clearTimeout(timer);
  });

  const label = (match: LegacyMatch) =>
    [
      match.document.number || match.document.files?.[0]?.name || "Ohne Nummer",
      match.document.partner,
    ]
      .filter(Boolean)
      .join(" · ");
  const details = (match: LegacyMatch) =>
    [
      match.document.date ? dateLabel(match.document.date) : "",
      match.document.gross ? money(match.document.gross, "EUR") : "",
      Number(match.paid) > 0 ? `schon zugeordnet ${money(match.paid, "EUR")}` : "",
      match.reasons?.length ? `Passend: ${match.reasons.join(", ")}` : "",
      match.document.direction ? "" : "noch nicht sortiert",
    ]
      .filter(Boolean)
      .join(" · ");
  const belongs = $derived(side === "outgoing" ? "Einnahme" : "Ausgabe");
</script>

<div class="legacy">
  {#if error}<p class="form-help" role="alert">{error}</p>{/if}
  <input
    type="search"
    aria-label="Altbestand durchsuchen"
    placeholder={side === "outgoing"
      ? "Nummer, Kunde oder Dateiname suchen"
      : "Nummer, Lieferant oder Dateiname suchen"}
    bind:value={query}
    {disabled}
  />
  {#if matches.length}<div class="row-list">
      {#each matches.slice(0, 3) as match (match.document.id)}<button
          type="button"
          class="row row-choice"
          {disabled}
          onclick={() => {
            picked = match;
            onpick(match);
          }}
        >
          <span class="row-text">
            <strong>{label(match)}</strong><small>{details(match)}</small>
          </span>
        </button>{/each}
    </div>
    {#if matches.length > 3}<p class="form-help">Weitere Belege findest du über die Suche.</p>{/if}
  {:else if searched}<p class="form-help">
      {query ? "Kein passender Beleg gefunden." : `Kein Beleg für eine ${belongs}.`}
    </p>{/if}
</div>

<style>
  .legacy {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
    min-width: 0;
  }
  .form-help {
    margin: 0;
    overflow-wrap: anywhere;
  }
  input {
    width: 100%;
    min-width: 0;
  }
</style>
