<script lang="ts">
  import * as MailAPI from "../../../bindings/papierleicht.de/core/service/mailservice";
  import type { DocumentMailDraft } from "../../../bindings/papierleicht.de/core/service/models";
  import MailIcon from "@lucide/svelte/icons/mail";
  import InvoiceMailDialog from "./InvoiceMailDialog.svelte";
  import { serviceErrorMessage } from "../../lib/errors";

  // Sends a reminder or quote through the shared e-mail delivery.
  let {
    documentType,
    documentId,
    level = 0,
    label = "Per E-Mail senden",
    tooltip,
    primary = false,
    busy = false,
    onsent,
    onerror,
    onsettings,
    onpdf,
  }: {
    documentType: "reminder" | "quote";
    documentId: string;
    /** Reminder level; 0 uses the proposed level. */
    level?: number;
    label?: string;
    tooltip?: string;
    primary?: boolean;
    busy?: boolean;
    onsent?: (message: string) => void;
    onerror?: (message: string) => void;
    onsettings?: () => void;
    /** Saves the document instead while no e-mail account is set up. */
    onpdf?: () => void;
  } = $props();

  let prepared = $state<DocumentMailDraft | null>(null);
  let opening = $state(false);

  async function open() {
    if (opening) return;
    opening = true;
    try {
      prepared = await MailAPI.PrepareDocumentMail(documentType, documentId, level);
    } catch (cause) {
      onerror?.(serviceErrorMessage(cause, "Die E-Mail ließ sich nicht vorbereiten."));
    } finally {
      opening = false;
    }
  }
</script>

<button
  type="button"
  class={primary ? "primary" : "secondary"}
  title={tooltip}
  disabled={busy || opening}
  onclick={open}
>
  <MailIcon size={16} aria-hidden="true" />
  {label}
</button>
{#if prepared}
  <InvoiceMailDialog
    title={onpdf && !(prepared.configured && prepared.hasPassword)
      ? prepared.title
      : `${prepared.title} per E-Mail senden`}
    {prepared}
    previewFirst={documentType === "reminder"}
    send={(fields) =>
      MailAPI.SendDocumentMail({
        documentType,
        documentId,
        level: prepared?.level ?? level,
        ...fields,
      })}
    onclose={() => (prepared = null)}
    onsent={(message) => {
      prepared = null;
      onsent?.(message);
    }}
    onsettings={() => {
      prepared = null;
      onsettings?.();
    }}
    onpdf={onpdf
      ? () => {
          prepared = null;
          onpdf();
        }
      : undefined}
  />
{/if}
