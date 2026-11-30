<script lang="ts" generics="T extends string">
  let {
    label,
    choices,
    selected,
    onselect,
  }: {
    /** Names the group for screen readers, e.g. "Anzeigen". */
    label: string;
    /** A count is shown next to the label; none or 0 shows nothing. */
    choices: readonly { id: T; label: string; count?: number; title?: string }[];
    selected: T;
    onselect: (id: T) => void;
  } = $props();
</script>

<!-- One click limits a list; every choice stays in view. -->
<div class="choice-chips" role="group" aria-label={label}>
  {#each choices as item (item.id)}
    <button
      type="button"
      aria-pressed={selected === item.id}
      title={item.title}
      onclick={() => onselect(item.id)}
    >
      {item.label}{#if item.count}<span class="count">{item.count}</span>{/if}
    </button>
  {/each}
</div>

<style>
  .choice-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 12px;
  }
  .choice-chips button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    max-width: 100%;
    padding: 4px 12px;
    border: 1px solid var(--theme-border);
    border-radius: 999px;
    background: var(--theme-surface);
    color: var(--theme-text);
    font: inherit;
    font-size: 13px;
    text-align: left;
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  .choice-chips button[aria-pressed="true"] {
    border-color: var(--theme-accent);
    background: var(--theme-selected);
    font-weight: 600;
  }
  .choice-chips button:focus-visible {
    outline: 2px solid var(--theme-focus);
    outline-offset: 2px;
  }
  .count {
    color: var(--theme-muted);
    font-size: 12px;
    font-weight: 400;
  }
</style>
