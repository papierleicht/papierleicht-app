<script lang="ts">
  import { untrack } from "svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import Notice from "../../components/Notice.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import { recipientList, type MailDraftView, type MailFields } from "../../lib/mail";
  import { sizeLabel } from "../../lib/format";
  let {
    title,
    prepared,
    previewFirst = false,
    send: deliver,
    onpdf,
    onclose,
    onsent,
    onsettings,
  }: {
    title: string;
    prepared: MailDraftView;
    /** Starts with the finished message when nothing is missing. */
    previewFirst?: boolean;
    /** The way out while no e-mail account is set up. */
    onpdf?: () => void;
    /** Sends the confirmed fields for the dialog's document. */
    send: (fields: MailFields) => Promise<{ to?: string[] | null }>;
    onclose: () => void;
    onsent: (message: string) => void;
    onsettings: () => void;
  } = $props();
  // The dialog edits a copy; the document itself never changes.
  const initial = untrack(() => prepared);
  let to = $state(initial.to);
  let cc = $state("");
  let subject = $state(initial.subject);
  let body = $state(initial.body);
  let includePDF = $state(initial.includePdf ?? false);
  let confirmed = $state(false);
  let sending = $state(false);
  let error = $state("");
  const ready = $derived(prepared.configured && prepared.hasPassword);
  const complete = untrack(
    () =>
      ready && recipientList(to).length > 0 && subject.trim() !== "" && !initial.templateWarning,
  );
  // Nothing can be sent yet: the letter is shown, not a form that leads nowhere.
  const pdfOnly = untrack(() => !ready && !!onpdf);
  const direct = untrack(() => previewFirst && complete);
  let step = $state<"edit" | "preview">(direct ? "preview" : "edit");
  // Asked in the form; skipping it never saves an address unseen.
  let saveRecipient = $state(untrack(() => initial.canSaveEmail && !direct));
  // Only a preview reached from the form leads back to it.
  let edited = $state(!direct);
  const attachments = $derived([
    ...(prepared.attachments ?? []),
    ...(prepared.xrechnung && includePDF && prepared.pdfAttachment?.filename
      ? [prepared.pdfAttachment]
      : []),
  ]);
  function showPreview() {
    error = "";
    if (!recipientList(to).length) {
      error = "Gib die E-Mail-Adresse des Empfängers ein.";
      return;
    }
    if (!subject.trim()) {
      error = "Gib einen Betreff ein.";
      return;
    }
    confirmed = false;
    step = "preview";
  }
  async function send() {
    if (sending || !confirmed) return;
    sending = true;
    error = "";
    try {
      const entry = await deliver({
        to,
        cc,
        subject,
        body,
        includePdf: includePDF,
        saveRecipient: prepared.canSaveEmail && saveRecipient,
        confirmed,
      });
      onsent(`E-Mail an ${(entry.to ?? []).join(", ")} versendet`);
    } catch (cause) {
      error = serviceErrorMessage(cause, "Die E-Mail ließ sich nicht versenden.");
    } finally {
      sending = false;
    }
  }
</script>

<FormDialog
  {title}
  description={pdfOnly ? "" : step === "edit" ? "Nachricht bearbeiten" : "Vorschau und Bestätigung"}
  busy={sending}
  {error}
  {onclose}
  onsubmit={() => (step === "edit" ? showPreview() : send())}
>
  <div class="dialog-stack">
    {#if !ready}
      <Notice tone="warning">
        <p>
          {prepared.configured
            ? "Für dein E-Mail-Konto ist noch kein Passwort gespeichert."
            : "Du hast noch kein E-Mail-Konto eingerichtet."}
          {#if pdfOnly}Speichere das Schreiben als PDF und verschicke es selbst.{/if}
        </p>
        {#snippet actions()}<button type="button" class="secondary" onclick={onsettings}>
            E-Mail einrichten
          </button>{/snippet}
      </Notice>
    {/if}
    {#if prepared.templateWarning}<Notice tone="warning" role="note">
        <p>Vorlage: {prepared.templateWarning}</p>
      </Notice>{/if}
    {#if pdfOnly}
      <pre class="mail-preview-body">{body}</pre>
    {:else if step === "edit"}
      <div class="form-grid">
        <label>
          An<input
            type="text"
            bind:value={to}
            required
            placeholder="kunde@example.de"
            autocomplete="email"
          />
        </label>
        {#if prepared.canSaveEmail}<label class="mail-inline">
            <input type="checkbox" bind:checked={saveRecipient} /> Adresse beim Kunden {prepared.customerName}
            speichern
          </label>{:else if !prepared.customerId && !prepared.to}<p class="form-help">
            Dieser Beleg gehört zu keinem gespeicherten Kunden. Die Adresse gilt nur für diesen
            Versand.
          </p>{/if}
        <label>Kopie an (optional)<input type="text" bind:value={cc} /></label>
        <label>Betreff<input bind:value={subject} required /></label>
        <label>Text<textarea rows="10" bind:value={body}></textarea></label>
        {#if prepared.xrechnung}<label class="mail-inline">
            <input type="checkbox" bind:checked={includePDF} /> Zusätzlich die PDF-Ansicht anhängen
          </label>{/if}
      </div>
    {:else}
      <dl class="mail-preview">
        <dt>Von</dt>
        <dd>{prepared.from}</dd>
        <dt>An</dt>
        <dd>{recipientList(to).join(", ")}</dd>
        {#if recipientList(cc).length}<dt>Kopie</dt>
          <dd>{recipientList(cc).join(", ")}</dd>{/if}
        {#if prepared.bccSelf}<dt>Blindkopie</dt>
          <dd>{prepared.from}</dd>{/if}
        {#if prepared.replyTo}<dt>Antwort an</dt>
          <dd>{prepared.replyTo}</dd>{/if}
        <dt>Betreff</dt>
        <dd><strong>{subject}</strong></dd>
        <dt>Anhänge</dt>
        <dd>
          <ul>
            {#each attachments as file}<li>{file.filename} ({sizeLabel(file.size)})</li>{/each}
          </ul>
        </dd>
      </dl>
      <pre class="mail-preview-body">{body}</pre>
      <label class="mail-inline">
        <input type="checkbox" bind:checked={confirmed} /> Ich habe Empfänger, Text und Anhänge geprüft
        und möchte die E-Mail jetzt senden.
      </label>
    {/if}
  </div>
  {#snippet footer()}
    {#if step === "preview"}<button
        type="button"
        class="secondary"
        data-back={edited ? "" : undefined}
        disabled={sending}
        onclick={() => {
          step = "edit";
          edited = true;
        }}
      >
        Bearbeiten
      </button>{/if}
    <span class="footer-spacer"></span><button
      type="button"
      class="secondary"
      disabled={sending}
      onclick={onclose}
    >
      Abbrechen
    </button>{#if pdfOnly}<button type="button" class="primary" onclick={onpdf}>
        Als PDF speichern
      </button>{:else if step === "edit"}<button class="primary" disabled={!ready}>
        Vorschau anzeigen
      </button>{:else}<button class="primary" disabled={!ready || !confirmed || sending}>
        {sending ? "Wird gesendet …" : "Jetzt senden"}
      </button>{/if}
  {/snippet}
</FormDialog>

<style>
  .mail-inline {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 8px;
    min-width: 0;
    font-weight: 400;
    overflow-wrap: anywhere;
  }
  textarea {
    font: inherit;
    resize: vertical;
  }
  .mail-preview {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 14px;
    margin: 0;
  }
  .mail-preview dt {
    color: var(--theme-muted);
  }
  .mail-preview dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .mail-preview ul {
    margin: 0;
    padding-left: 18px;
  }
  .mail-preview-body {
    margin: 0;
    max-height: 260px;
    overflow: auto;
    padding: 12px;
    border: 1px solid var(--theme-border);
    border-radius: 7px;
    background: var(--theme-surface-muted);
    font: inherit;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    overscroll-behavior: contain;
  }
</style>
