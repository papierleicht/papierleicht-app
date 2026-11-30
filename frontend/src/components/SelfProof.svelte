<script lang="ts">
  import { untrack } from "svelte";
  import { proofReasons } from "../lib/selfProof";

  // Why there is no other document, and what to know about that. The reason
  // is optional; the purpose of the entry is what counts.
  let {
    reason = $bindable(""),
    hints = [],
    disabled = false,
  }: {
    reason?: string;
    /** What to know for this entry. */
    hints?: string[];
    disabled?: boolean;
  } = $props();

  const listed = (value: string) => (proofReasons as readonly string[]).includes(value);
  let other = $state(untrack(() => !!reason && !listed(reason)));
</script>

<div class="self-proof">
  <label
    >Warum gibt es keinen Beleg? (optional)<select
      value={other ? "other" : reason}
      {disabled}
      onchange={(event) => {
        other = event.currentTarget.value === "other";
        reason = other ? "" : event.currentTarget.value;
      }}
    >
      <option value="">Keine Angabe</option>
      {#each proofReasons as r (r)}<option value={r}>{r}</option>{/each}
      <option value="other">Anderer Grund …</option>
    </select></label
  >
  {#if other}<label
      >Grund<input
        bind:value={reason}
        maxlength="200"
        {disabled}
        placeholder="In ein paar Worten"
      /></label
    >{/if}
  {#each hints as hint (hint)}<p class="form-help">{hint}</p>{/each}
</div>

<style>
  .self-proof {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    min-width: 0;
  }
  label {
    display: grid;
    gap: var(--ui-label-gap);
    min-width: 0;
  }
  input,
  select {
    width: 100%;
    min-width: 0;
  }
  .form-help {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
