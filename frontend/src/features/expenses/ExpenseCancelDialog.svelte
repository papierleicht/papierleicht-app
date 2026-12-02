<script lang="ts">
  import * as API from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { Expense } from "../../../bindings/papierleicht.de/core/store/models";
  import FormDialog from "../../components/FormDialog.svelte";
  import UsedByNotice from "../../components/UsedByNotice.svelte";
  import { serviceErrorMessage } from "../../lib/errors";
  import { amountLabel } from "../../lib/format";

  let {
    expense,
    onclose,
    oncancelled,
  }: {
    expense: Expense;
    onclose: () => void;
    /** Called once the receipt no longer counts. */
    oncancelled: () => Promise<void> | void;
  } = $props();

  let reason = $state("");
  let error = $state("");
  let busy = $state(false);

  async function cancelReceipt() {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await API.CancelExpense(expense.id, reason);
      await oncancelled();
    } catch (cause) {
      error = serviceErrorMessage(cause, "Der Beleg konnte nicht storniert werden.");
    } finally {
      busy = false;
    }
  }
</script>

<FormDialog
  title="Beleg {expense.number} stornieren?"
  description="Der Beleg von {expense.supplier} über {amountLabel(
    expense.gross,
  )} fehlt dann in Umsatzsteuer und EÜR, bleibt aber sichtbar."
  {busy}
  {error}
  {onclose}
  onsubmit={cancelReceipt}
>
  <div class="dialog-stack">
    <UsedByNotice kind="expense" id={expense.id} />
    <label>
      Warum stornierst du den Beleg?<input
        bind:value={reason}
        required
        maxlength="500"
        placeholder="z. B. doppelt erfasst"
      />
    </label>
  </div>
  {#snippet footer()}
    <span class="footer-spacer"></span>
    <button type="button" class="secondary" disabled={busy} onclick={onclose}>Abbrechen</button>
    <button class="primary" disabled={busy || !reason.trim()}>Stornieren</button>
  {/snippet}
</FormDialog>
