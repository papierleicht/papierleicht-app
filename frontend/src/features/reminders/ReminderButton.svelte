<script lang="ts">
  import { onDestroy } from "svelte";
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { ReminderProposal } from "../../../bindings/papierleicht.de/core/store/models";
  import DocumentMailButton from "../invoices/DocumentMailButton.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import { offersReminder, reminderBasisLine } from "../../lib/reminders";
  import { saveReminderPDF } from "../../lib/reminderPdf";

  // The due reminder right in the invoice's top row, checked and sent from there.
  let {
    invoiceID,
    revision,
    busy = false,
    ondone,
    onerror,
    onsettings,
  }: {
    invoiceID: string;
    /** Changes whenever payments or reminders of this invoice changed. */
    revision: unknown;
    busy?: boolean;
    ondone: (message: string) => void;
    onerror: (message: string) => void;
    onsettings: () => void;
  } = $props();

  let proposal = $state<ReminderProposal | null>(null);
  let version = 0;
  const dialogs = new AbortController();
  onDestroy(() => {
    version++;
    dialogs.abort();
  });
  $effect(() => {
    revision;
    const id = invoiceID;
    const v = ++version;
    // Without an answer there is no button; the section below reports why.
    API.InvoiceReminders(id).then(
      (result) => {
        if (v === version) proposal = result.proposal;
      },
      () => {
        if (v === version) proposal = null;
      },
    );
  });
  const shown = $derived(proposal?.invoiceId === invoiceID && offersReminder(proposal));

  let saving = $state(false);
  async function savePDF() {
    // Every saved PDF is a reminder in the history that stays.
    if (!proposal || saving) return;
    saving = true;
    try {
      const saved = await saveReminderPDF(
        invoiceID,
        proposal.level,
        `${proposal.title}-${proposal.number}`,
        dialogs.signal,
      );
      if (saved) ondone(saved);
    } catch (cause) {
      onerror(
        serviceErrorMessage(
          cause,
          "Die Erinnerung konnte nicht erstellt werden. Versuche es noch einmal.",
        ),
      );
    } finally {
      saving = false;
    }
  }
</script>

{#if proposal && shown}<DocumentMailButton
    documentType="reminder"
    documentId={invoiceID}
    primary={proposal.due}
    label={proposal.level > 1 ? "Mahnung senden" : "Erinnerung senden"}
    tooltip={`${proposal.title} · ${reminderBasisLine(proposal)}`}
    busy={busy || saving}
    onsent={(message) => ondone(`${message}. Die Mahnhistorie ist aktualisiert.`)}
    {onerror}
    {onsettings}
    onpdf={savePDF}
  />{/if}
