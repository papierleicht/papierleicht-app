<script lang="ts">
  import FormDialog from "../../components/FormDialog.svelte";
  import TrialOffer from "../../components/TrialOffer.svelte";
  import { setPlanStatus } from "../../lib/plan";
  import ReleaseNotes from "./ReleaseNotes.svelte";
  import * as AccountAPI from "../../../bindings/papierleicht.de/e-rechnung-studio/internal/app/accountservice";
  import type { VersionNotes } from "../../../bindings/papierleicht.de/e-rechnung-studio/internal/app/models";
  let {
    versions,
    title,
    trial = null,
    onclose,
  }: {
    versions: VersionNotes[];
    /** Defaults to "Neu in Version …" for one version. */
    title?: string;
    /** Set after an update when the free month of Plus is still open. */
    trial?: { email: string } | null;
    /** declined is true when the free month was offered and put off. */
    onclose: (declined: boolean) => void;
  } = $props();
  let busy = $state(false);
  let pending = $state(false);
  let done = $state(false);
  function close() {
    // A code that was asked for and not used must not wait in the settings.
    if (pending) void AccountAPI.CancelCode().catch(() => undefined);
    onclose(trial !== null && !done);
  }
  const heading = $derived(
    title ?? (versions.length === 1 ? `Neu in Version ${versions[0].version}` : "Was ist neu?"),
  );
</script>

<FormDialog title={heading} {busy} onclose={close}>
  {#if trial}
    <section class="notes-trial" aria-labelledby="notes-trial-title">
      <h3 id="notes-trial-title">Plus einen Monat gratis ausprobieren</h3>
      <TrialOffer
        email={trial.email}
        source="app-settings"
        prominent
        bind:busy
        onpending={(value) => (pending = value)}
        onstatus={setPlanStatus}
        onoutcome={() => (done = true)}
      />
    </section>
  {/if}
  <div class="notes-list">
    {#each versions as version (version.version)}
      <section>
        {#if versions.length > 1 || title}<h3 class="notes-version">
            Version {version.version}
          </h3>{/if}
        <ReleaseNotes notes={version.notes} />
      </section>
    {/each}
  </div>
  {#snippet footer()}
    <button
      type="button"
      class={trial && !done ? "secondary" : "primary"}
      disabled={busy}
      onclick={close}
    >
      {trial && !done ? "Später" : "Verstanden"}
    </button>
  {/snippet}
</FormDialog>

<style>
  .notes-trial {
    display: grid;
    gap: 0.75rem;
    margin-bottom: 1.5rem;
    padding-bottom: 1.5rem;
    border-bottom: 1px solid var(--theme-border);
  }
  .notes-trial h3 {
    margin: 0;
    font-size: 1.25rem;
  }
  .notes-list {
    display: grid;
    gap: 18px;
    max-height: 420px;
    overflow: auto;
  }
  .notes-version {
    margin: 0 0 8px;
    padding-bottom: 4px;
    border-bottom: 1px solid var(--theme-border);
    font-size: 14px;
  }
</style>
