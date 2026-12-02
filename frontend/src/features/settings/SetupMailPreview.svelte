<script lang="ts">
  // What a customer receives: shows at a glance what sending from the app means.
  import FileTextIcon from "@lucide/svelte/icons/file-text";
  let { from = "", name = "" }: { from?: string; name?: string } = $props();
</script>

<figure class="mail-preview" aria-label="So sieht die E-Mail für deinen Kunden aus">
  <dl>
    <div>
      <dt>Von</dt>
      <dd>{name || "Dein Unternehmen"} &lt;{from || "info@deine-firma.de"}&gt;</dd>
    </div>
    <div>
      <dt>An</dt>
      <dd>Dein Kunde</dd>
    </div>
    <div>
      <dt>Betreff</dt>
      <dd>Rechnung RE-2026-0001 von {name || "deiner Firma"}</dd>
    </div>
  </dl>
  <p>Guten Tag, anbei erhalten Sie unsere Rechnung RE-2026-0001 über 119,00 € …</p>
  <span><FileTextIcon size={15} aria-hidden="true" /> Rechnung-RE-2026-0001.pdf</span>
</figure>

<style>
  .mail-preview {
    display: grid;
    gap: 10px;
    justify-items: start;
    margin: 0;
    padding: 14px 16px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    color: var(--theme-text);
    font-size: 12px;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  dl {
    display: grid;
    gap: 2px;
    margin: 0;
  }
  dl > div {
    display: grid;
    grid-template-columns: 3.5rem minmax(0, 1fr);
  }
  dt {
    color: var(--theme-muted);
  }
  dd {
    margin: 0;
  }
  p {
    margin: 0;
    color: var(--theme-muted);
  }
  span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border: 1px solid var(--theme-border);
    border-radius: 6px;
    background: var(--theme-surface-muted);
  }
</style>
