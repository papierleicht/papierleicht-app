<script lang="ts">
  import * as API from "../../bindings/papierleicht.de/core/service/invoiceservice";
  let { kind, id }: { kind: "expense" | "received" | "customer"; id: string } = $props();
  let texts = $state<string[]>([]);
  // Modules name what still refers to the record. Without modules, or if the
  // question fails, there is nothing to say: the warning never blocks.
  $effect(() => {
    const current = id;
    texts = [];
    API.UsedBy(kind, current)
      .then((list) => {
        if (current === id) texts = list ?? [];
      })
      .catch(() => {});
  });
</script>

{#if texts.length}
  <div class="used-by" role="status">
    <strong>Wird noch verwendet</strong>
    <ul>
      {#each texts as text, i (i)}<li>{text}</li>{/each}
    </ul>
  </div>
{/if}

<style>
  .used-by {
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--theme-warning-border);
    border-radius: 8px;
    background: var(--theme-warning-bg);
    color: var(--theme-warning-text);
    font-size: 13px;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  strong {
    display: block;
    margin-bottom: 2px;
  }
  ul {
    margin: 0;
    padding-left: 18px;
  }
</style>
