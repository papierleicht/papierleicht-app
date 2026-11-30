<script lang="ts" generics="N extends SlotName">
  import type { SlotName, SlotProps } from "../lib/editions";
  import { slotInserts } from "../lib/editions";
  import { host } from "./host.svelte";

  // A named place in a view of the app. Without a running edition that fills
  // it, it leaves nothing in the page: no element, no space, no call.
  let {
    name,
    props = {} as SlotProps[N],
  }: {
    name: N;
    props?: SlotProps[N];
  } = $props();
  const inserts = $derived(slotInserts(host.editions, name));
  // The settings give each edition a section headed by its name.
  const headed = $derived(name === "settings.section");
</script>

{#if inserts.length}<div class="edition-slot" data-slot={name}>
    {#each inserts as insert (insert.edition.id)}
      {#if headed}<section
          class="edition-settings"
          aria-labelledby={`edition-settings-${insert.edition.id}`}
        >
          <h2 id={`edition-settings-${insert.edition.id}`}>{insert.edition.name}</h2>
          <insert.component {...props} edition={insert.edition} nav={host.navigation} />
        </section>{:else}<insert.component
          {...props}
          edition={insert.edition}
          nav={host.navigation}
        />{/if}
    {/each}
  </div>{/if}

<style>
  .edition-slot {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .edition-slot > :global(*) {
    min-width: 0;
  }
  /* An insert that shows nothing leaves no gap either. */
  .edition-slot:empty {
    display: none;
  }
  [data-slot="invoice.line.extra"] {
    margin-top: 8px;
  }
  [data-slot="invoice.view.aside"],
  [data-slot="expense.dialog.aside"] {
    margin: 16px 0;
  }
  [data-slot="payment.dialog.before-save"] {
    margin: 0 0 12px;
  }
  [data-slot="customer.related"],
  [data-slot="dashboard.tile"] {
    margin-top: var(--ui-section-gap);
  }
  /* Each edition's section is set apart like the app's own sections of
     the settings (the backup below them): a line, 24px above and below it. */
  [data-slot="settings.section"] {
    gap: 0;
    margin: 0;
  }
  .edition-settings {
    margin-top: 24px;
    padding-top: 24px;
    border-top: 1px solid var(--theme-border);
  }
  [data-slot="about.notice"] {
    margin: 12px 0;
  }
  /* Like the other sections of the general settings. */
  .edition-settings h2 {
    margin: 0;
  }
  .edition-settings :global(p) {
    margin: 6px 0 0;
    color: var(--theme-muted);
    font-size: 13px;
    line-height: 1.45;
  }
</style>
