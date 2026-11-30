<script lang="ts">
  import type { Allocation } from "../lib/allocation";

  // How far an invoice is paid: before, with the amount being entered, open.
  let {
    parts,
    label,
    left,
    right,
  }: {
    parts: Allocation;
    /** For screen readers; the texts below say the same to everyone else. */
    label: string;
    /** Below the bar, e.g. "200,00 € von 617,61 € erhalten". */
    left: string;
    right: string;
  } = $props();
  const share = (value: number) => (parts.total ? (value / parts.total) * 100 : 0);
</script>

<div class="amount-bar">
  <div
    class="track"
    role="progressbar"
    aria-label={label}
    aria-valuemin="0"
    aria-valuemax="100"
    aria-valuenow={Math.round(share(parts.done + parts.now))}
  >
    {#if parts.done}<span class="done" style:width="{share(parts.done)}%"></span>{/if}
    {#if parts.now}<span class="now" style:width="{share(parts.now)}%"></span>{/if}
  </div>
  <div class="texts"><span>{left}</span><strong class:settled={!parts.open}>{right}</strong></div>
</div>

<style>
  .amount-bar {
    display: grid;
    gap: 6px;
    min-width: 0;
    font-size: 12px;
    line-height: 1.5;
    font-variant-numeric: tabular-nums;
  }
  .track {
    display: flex;
    gap: 2px;
    height: 8px;
    overflow: hidden;
    border-radius: 4px;
    background: var(--theme-border);
  }
  .track span {
    min-width: 3px;
    transition: width 160ms ease;
  }
  .done {
    background: color-mix(in srgb, var(--theme-accent) 45%, var(--theme-surface));
  }
  .now {
    background: var(--theme-accent);
  }
  .texts {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 0 16px;
    color: var(--theme-muted);
  }
  .texts strong {
    color: var(--theme-text);
    font-weight: 600;
  }
  .texts strong.settled {
    color: var(--theme-success-text);
  }
  @media (prefers-reduced-motion: reduce) {
    .track span {
      transition: none;
    }
  }
</style>
