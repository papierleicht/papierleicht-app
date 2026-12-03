<script lang="ts">
  import CheckIcon from "@lucide/svelte/icons/check";

  /** What an offer includes: one line per point, each with a check mark. */
  let { items }: { items: readonly string[] } = $props();
</script>

<ul class="check-list">
  {#each items as item}<li>
      <CheckIcon size={15} aria-hidden="true" /><span>{item}</span>
    </li>{/each}
</ul>

<style>
  .check-list {
    display: grid;
    gap: 7px;
    min-width: 0;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    min-width: 0;
    line-height: 1.45;
  }
  li :global(svg) {
    flex-shrink: 0;
    margin-top: 3px;
    color: var(--theme-accent);
  }
  li span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
