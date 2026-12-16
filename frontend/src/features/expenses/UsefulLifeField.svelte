<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { MAX_USEFUL_LIFE, parseUsefulLife, usefulLives } from "../../lib/expenses";

  let {
    years = $bindable(0),
    onchange = () => {},
  }: {
    /** Useful life in years; 0 while none is chosen. */
    years?: number;
    /** Called after the user chose or entered another useful life. */
    onchange?: () => void;
  } = $props();

  const OTHER = -1;
  let own = $state(false);
  // The text as typed, so an unfinished entry is not replaced while typing.
  let typed = $state<string | null>(null);
  const other = $derived(own || (years > 0 && !usefulLives.some((l) => l.years === years)));
  const invalid = $derived(!!typed?.trim() && !years);

  function choose(value: number) {
    own = value === OTHER;
    typed = null;
    years = own ? 0 : value;
    onchange();
  }
</script>

<div class="useful-life">
  <label>
    Wie lange nutzt du es?<select
      value={other ? OTHER : years}
      onchange={(event) => choose(Number(event.currentTarget.value))}
      required
    >
      <option value={0} disabled>Auswählen …</option>
      {#each usefulLives as l (l.years)}<option value={l.years}>{l.label}</option>{/each}
      <option value={OTHER}>Andere Dauer …</option>
    </select>
  </label>
  {#if other}<label>
      Jahre<input
        type="number"
        min="1"
        max={MAX_USEFUL_LIFE}
        step="1"
        required
        aria-invalid={invalid}
        value={typed ?? (years || "")}
        oninput={(event) => {
          own = true;
          typed = event.currentTarget.value;
          years = parseUsefulLife(typed);
        }}
        {onchange}
      />
    </label>{/if}
</div>
{#if other && !years}<p class="form-help wide">
    Für Altfälle oder wenn deine Nutzung von der <Term id="nutzungsdauer">AfA-Tabelle</Term> abweicht,
    zum Beispiel 10 Jahre für einen Bürostuhl aus einem früheren Programm.
  </p>{/if}
{#if invalid}<p class="form-help wide" role="status">
    Gib ganze Jahre an, 1 bis {MAX_USEFUL_LIFE}.
  </p>{/if}

<style>
  .useful-life {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    flex: 1 1 260px;
    min-width: 0;
  }
  label + label {
    flex: 0 1 120px;
  }
  select,
  input {
    width: 100%;
    min-width: 0;
  }
  p {
    margin: 0;
  }
</style>
