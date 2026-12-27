<script lang="ts">
  import Term from "../../components/Term.svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import Monogram from "../../components/Monogram.svelte";
  import { bankPresets } from "../../lib/bankPresets";

  let {
    onselect,
    onclose,
  }: {
    onselect: (id: string) => void;
    onclose: () => void;
  } = $props();
  let search = $state("");
  const groups = [
    {
      title: "Banken mit FinTS",
      entries: bankPresets
        .filter((bank) => bank.endpoint)
        .map((bank) => ({
          id: bank.id,
          name: bank.name,
        })),
    },
    {
      title: "Weitere Banken",
      entries: bankPresets
        .filter((bank) => !bank.endpoint)
        .map((bank) => ({
          id: bank.id,
          name: bank.name,
        })),
    },
  ];
  const filteredGroups = $derived(
    groups
      .map((group) => ({
        title: group.title,
        entries: group.entries.filter((item) =>
          item.name.toLocaleLowerCase("de").includes(search.trim().toLocaleLowerCase("de")),
        ),
      }))
      .filter((group) => group.entries.length),
  );
</script>

<FormDialog title="Anbieter auswählen" size="wide" {onclose}>
  <div class="dialog-stack">
    <p>
      Banken mit <Term id="fints">FinTS</Term> kannst du direkt verbinden. Bei den übrigen liest du Kontoauszüge
      als CSV-Datei ein.
    </p>
    <label>
      Anbieter suchen<input
        type="search"
        bind:value={search}
        placeholder="Name eingeben …"
        autocomplete="off"
      />
    </label>
    {#each filteredGroups as group}
      <section class="picker-group">
        <h3>{group.title}</h3>
        <div class="picker-grid">
          {#each group.entries as item}
            <button type="button" class="picker-card" onclick={() => onselect(item.id)}>
              <Monogram name={item.name} size={28} />
              <span class="picker-name">{item.name}</span>
            </button>
          {/each}
        </div>
      </section>
    {/each}
    {#if !filteredGroups.length}
      <p class="picker-empty">Kein Anbieter gefunden.</p>
    {/if}
  </div>
  {#snippet footer()}
    <button type="button" class="secondary" onclick={() => onselect("")}>
      Andere Bank manuell einrichten
    </button>
  {/snippet}
</FormDialog>

<style>
  .picker-group h3 {
    margin: 0 0 8px;
    font-size: 13px;
  }
  .picker-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(230px, 100%), 1fr));
    gap: 6px;
  }
  .picker-card {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    min-height: 40px;
    padding: 5px 10px 5px 6px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    color: var(--theme-text);
    text-align: left;
    cursor: pointer;
  }
  .picker-card > :global(.monogram) {
    margin-right: 2px;
  }
  .picker-card:hover,
  .picker-card:focus-visible {
    border-color: var(--theme-primary);
    outline: 2px solid var(--theme-primary);
    outline-offset: 1px;
  }
  .picker-name {
    font-size: 13px;
    font-weight: 650;
    overflow-wrap: anywhere;
  }
  .picker-empty {
    margin: 26px 0;
    text-align: center;
    color: var(--theme-muted);
  }
  @media (max-width: 520px) {
    .picker-grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
