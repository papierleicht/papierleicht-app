<script lang="ts" generics="Id extends string">
  import { tick } from "svelte";
  let {
    tabs,
    active,
    label,
    idPrefix = "",
    disabled = false,
    onchange,
  }: {
    tabs: readonly { id: Id; label: string }[];
    active: Id;
    /** Accessible name of the tab list, e.g. "Kundenbelege". */
    label: string;
    /** Ties each tab to its panel: `<prefix>-tab-<id>` and `<prefix>-panel-<id>`. */
    idPrefix?: string;
    disabled?: boolean;
    onchange: (tab: Id) => void;
  } = $props();
  let list: HTMLDivElement;
  /** The focus follows the arrow keys, Home and End. */
  async function keydown(event: KeyboardEvent) {
    const index = tabs.findIndex((tab) => tab.id === active);
    let next: number;
    if (event.key === "ArrowRight") next = (index + 1) % tabs.length;
    else if (event.key === "ArrowLeft") next = (index + tabs.length - 1) % tabs.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = tabs.length - 1;
    else return;
    event.preventDefault();
    onchange(tabs[next].id);
    await tick();
    list?.querySelector<HTMLElement>('[aria-selected="true"]')?.focus();
  }
</script>

<!-- The views of a section, below its tiles: the same switch on every page. -->
<div bind:this={list} class="tabs no-print" role="tablist" aria-label={label}>
  {#each tabs as tab (tab.id)}
    <button
      type="button"
      role="tab"
      id={idPrefix ? `${idPrefix}-tab-${tab.id}` : undefined}
      aria-controls={idPrefix ? `${idPrefix}-panel-${tab.id}` : undefined}
      aria-selected={active === tab.id}
      tabindex={active === tab.id ? 0 : -1}
      {disabled}
      onclick={() => onchange(tab.id)}
      onkeydown={keydown}
    >
      {tab.label}
    </button>
  {/each}
</div>

<style>
  /* Many or long tab names wrap to a second row instead of leaving the page. */
  .tabs {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    width: fit-content;
    max-width: 100%;
    margin: 0 0 16px;
    padding: 4px;
    border: 1px solid var(--theme-border);
    border-radius: 9px;
    background: var(--theme-surface-muted);
  }
  .tabs button {
    padding: 6px 14px;
    border: 1px solid transparent;
    border-radius: 6px;
    background: transparent;
    color: var(--theme-muted);
    font: inherit;
    font-size: var(--ui-control-font-size);
    font-weight: 600;
    white-space: nowrap;
    cursor: pointer;
  }
  .tabs button[aria-selected="true"] {
    background: var(--theme-surface);
    border-color: var(--theme-border);
    color: var(--theme-accent);
  }
  .tabs button:hover:not(:disabled) {
    color: var(--theme-text);
  }
  .tabs button:focus-visible {
    outline: 2px solid var(--theme-focus);
    outline-offset: 2px;
  }
  /* Near the 900px minimum window the seven settings tabs still fit one row. */
  @media (max-width: 1050px) {
    .tabs button {
      padding-inline: 10px;
    }
  }
</style>
