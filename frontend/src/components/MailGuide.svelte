<script lang="ts">
  // What a mail provider expects before it lets the app send: one sentence,
  // the steps to the right password and the page they happen on.
  import { Browser } from "@wailsio/runtime";
  import ExternalLinkIcon from "@lucide/svelte/icons/external-link";
  import type { MailPreset } from "../lib/mail";
  let { preset }: { preset: MailPreset } = $props();
  let failed = $state(false);
  async function open() {
    failed = false;
    try {
      await Browser.OpenURL(preset.linkUrl ?? "");
    } catch {
      failed = true;
    }
  }
</script>

<div class="mail-guide">
  <p>{preset.hint}</p>
  {#if preset.steps?.length}
    <ol>
      {#each preset.steps as step}<li>{step}</li>{/each}
    </ol>
  {/if}
  {#if preset.linkUrl}
    <button type="button" class="secondary" onclick={open}>
      {preset.linkLabel}
      <ExternalLinkIcon size={15} aria-hidden="true" />
    </button>
    {#if failed}<p class="mail-guide-link">
        Die Seite ließ sich nicht öffnen: {preset.linkUrl}
      </p>{/if}
  {/if}
</div>

<style>
  .mail-guide {
    display: grid;
    gap: 12px;
    justify-items: start;
    min-width: 0;
    font-size: 13px;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  .mail-guide p {
    margin: 0;
  }
  ol {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
    counter-reset: step;
  }
  li {
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr);
    gap: 10px;
    counter-increment: step;
  }
  li::before {
    content: counter(step);
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--theme-selected);
    color: var(--theme-text);
    font-size: 12px;
    font-weight: 700;
  }
  .mail-guide-link {
    color: var(--theme-muted);
    font-size: 12px;
  }
</style>
