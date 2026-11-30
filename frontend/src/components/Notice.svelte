<script lang="ts">
  import type { Snippet } from "svelte";

  // The one box for what the user should know here. Plain explanations of a
  // field stay a .form-help below it.
  let {
    tone = "neutral",
    title = "",
    role = "status",
    element = $bindable(),
    children,
    actions,
  }: {
    tone?: "neutral" | "info" | "warning" | "error" | "success";
    title?: string;
    role?: "status" | "alert" | "note";
    element?: HTMLDivElement;
    children?: Snippet;
    /** Buttons that act on the notice. */
    actions?: Snippet;
  } = $props();
</script>

<div class="notice {tone}" {role} bind:this={element}>
  <div class="notice-text">
    {#if title}<strong>{title}</strong>{/if}
    {@render children?.()}
  </div>
  {#if actions}<div class="notice-actions">{@render actions()}</div>{/if}
</div>

<style>
  .notice {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 16px;
    min-width: 0;
    padding: 12px 14px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface-muted);
    color: var(--theme-text);
    font-size: 13px;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  .notice.info {
    border-color: var(--theme-info-border);
    background: var(--theme-info-bg);
    color: var(--theme-info-text);
  }
  .notice.warning {
    border-color: var(--theme-warning-border);
    background: var(--theme-warning-bg);
    color: var(--theme-warning-text);
  }
  .notice.error {
    border-color: var(--theme-error-border);
    background: var(--theme-error-bg);
    color: var(--theme-error-text);
  }
  .notice.success {
    border-color: var(--theme-success-border);
    background: var(--theme-success-bg);
    color: var(--theme-success-text);
  }
  .notice-text {
    display: grid;
    gap: 4px;
    flex: 1 1 16rem;
    min-width: 0;
  }
  .notice-text :global(:is(p, ul)) {
    margin: 0;
  }
  .notice-text :global(ul) {
    padding-left: 18px;
  }
  .notice-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
