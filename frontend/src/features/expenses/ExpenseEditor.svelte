<script lang="ts">
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { Expense } from "../../../bindings/papierleicht.de/core/store/models";
  import type { Category } from "../../../bindings/papierleicht.de/core/taxforms/models";
  import ExpenseCancelDialog from "./ExpenseCancelDialog.svelte";
  import ExpenseDialog from "./ExpenseDialog.svelte";
  import { serviceErrorMessage } from "../../lib/errors";

  // The dialogs to record, change and cancel an expense.
  let {
    categories,
    smallBusiness,
    onsaved,
    onerror,
  }: {
    categories: Category[];
    smallBusiness: boolean;
    /** Something changed; the message says what. */
    onsaved: (message: string) => Promise<void> | void;
    onerror: (message: string) => void;
  } = $props();

  let editing = $state<Partial<Expense> | null>(null);
  let cancelling = $state<Expense | null>(null);
  let file = $state.raw<File | null>(null);
  let later = $state.raw<(() => void) | undefined>();

  /** A new expense, with its document and a way to record it later. */
  export function create(document: File | null = null, onlater?: () => void) {
    afterEdit = undefined;
    file = document;
    later = onlater;
    editing = {};
  }
  /**
   * Opens an expense, e.g. one an edition's page links to. onclosed runs once
   * the dialog is gone, however it closed (closed, saved or the expense
   * cancelled): the way back for a caller that came from elsewhere.
   */
  export function edit(expense: Expense, onclosed?: () => void) {
    afterEdit = onclosed;
    file = null;
    later = undefined;
    editing = expense;
  }
  let afterEdit: (() => void) | undefined;
  $effect(() => {
    if (editing || !afterEdit) return;
    const done = afterEdit;
    afterEdit = undefined;
    done();
  });

  async function openFile(e: Expense) {
    try {
      await API.OpenExpenseAttachment(e.id);
    } catch (cause) {
      onerror(serviceErrorMessage(cause, "Die Datei konnte nicht geöffnet werden."));
    }
  }
</script>

{#if editing}
  <ExpenseDialog
    initial={editing}
    {categories}
    {smallBusiness}
    {file}
    onlater={later
      ? () => {
          const keep = later;
          editing = null;
          keep?.();
        }
      : undefined}
    ondelete={editing.id && !editing.cancelledAt
      ? () => (cancelling = editing as Expense)
      : undefined}
    onopenfile={editing.attachmentName || editing.legacyId || editing.selfProof
      ? () => openFile(editing as Expense)
      : undefined}
    onclose={() => (editing = null)}
    onsaved={async () => {
      const message = editing?.id ? "Beleg gespeichert." : "Beleg erfasst.";
      editing = null;
      await onsaved(message);
    }}
  />
{/if}

{#if cancelling}
  <ExpenseCancelDialog
    expense={cancelling}
    onclose={() => (cancelling = null)}
    oncancelled={async () => {
      cancelling = null;
      editing = null;
      await onsaved(
        "Beleg storniert. Er zählt nicht mehr und bleibt unter „Stornierte anzeigen“ nachvollziehbar erhalten.",
      );
    }}
  />
{/if}
