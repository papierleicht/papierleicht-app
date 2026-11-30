<script lang="ts">
  // How customers pay, in everyday words. Only a transfer needs an account, and
  // of that only the IBAN: the bank and its BIC follow from a German one.
  import CheckIcon from "@lucide/svelte/icons/check";
  import { lookupGermanBank } from "../../lib/bankLookup";
  import { setupPaymentGuidance } from "../../lib/setupGuidance";
  import Notice from "../../components/Notice.svelte";
  import type { Company } from "../../../bindings/papierleicht.de/core/model/models";
  let {
    company,
    error = "",
  }: {
    company: Company;
    /** What is wrong with the account number, shown right below it. */
    error?: string;
  } = $props();
  const payment = $derived(company.paymentMeansCode || "58");
  const transfer = $derived(["58", "30"].includes(payment));
  const bank = $derived(lookupGermanBank(company.iban));
  // Accounts abroad: the app cannot look up the bank.
  const foreign = $derived(/^(?!DE)[A-Z]{2}/i.test(company.iban.trim()));
  // svelte-ignore state_referenced_locally
  const choices = ["58", "10", "97", ...(company.paymentMeansCode === "30" ? ["30"] : [])];
  // Without a transfer there is no field to correct a half-typed account in, so it
  // must not stop the setup; switching back brings it up again.
  let kept = { iban: "", bic: "", bankName: "" };
  function choose(id: string) {
    const wasTransfer = transfer;
    company.paymentMeansCode = id;
    if (wasTransfer && !["58", "30"].includes(id)) {
      kept = { iban: company.iban, bic: company.bic, bankName: company.bankName };
      Object.assign(company, { iban: "", bic: "", bankName: "" });
    } else if (!wasTransfer && ["58", "30"].includes(id) && !company.iban) {
      Object.assign(company, kept);
    }
  }
  function setIBAN(value: string) {
    company.iban = value;
    const found = lookupGermanBank(value);
    if (!found) return;
    company.bankName = found.name;
    if (found.bic) company.bic = found.bic;
  }
</script>

<div class="payment-choices">
  {#each choices as id}
    <label class:selected={payment === id}>
      <input type="radio" name="payment" checked={payment === id} onchange={() => choose(id)} />
      <span
        ><strong>{setupPaymentGuidance[id].title}</strong><small
          >{setupPaymentGuidance[id].hint}</small
        ></span
      >
    </label>
    {#if payment === id && transfer}
      <div class="payment-account">
        <label for="setup-iban">Deine IBAN</label>
        <input
          id="setup-iban"
          value={company.iban}
          placeholder="DE00 0000 0000 0000 0000 00"
          autocomplete="off"
          spellcheck="false"
          oninput={(event) => setIBAN(event.currentTarget.value)}
        />
        {#if error}<Notice tone="error" role="alert"><p>{error}</p></Notice>{:else if bank}<p
            class="payment-bank"
            role="status"
          >
            <CheckIcon size={16} aria-hidden="true" /><span>{bank.name}</span>
          </p>{:else}<p class="form-help">
            Steht in deiner Banking-App und auf deiner Bankkarte.
          </p>{/if}
        {#if foreign}<div class="payment-foreign">
            <label>Bank<input bind:value={company.bankName} /></label>
            <label>BIC<input bind:value={company.bic} /></label>
          </div>{/if}
      </div>
      <details class="link-toggle payment-help">
        <summary>Ist das eine SEPA-Überweisung?</summary>
        <p>
          Ja. SEPA heißt nur: die ganz normale Überweisung in Euro mit IBAN, in Deutschland und fast
          ganz Europa. Du musst dafür nichts weiter einrichten. Zahlt ein Kunde ausnahmsweise
          anders, stellst du das auf seiner Rechnung ein.
        </p>
      </details>
    {/if}
  {/each}
</div>

<style>
  .payment-choices {
    display: grid;
    gap: 10px;
  }
  .payment-choices > label {
    font-size: 14px;
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 14px 16px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    cursor: pointer;
  }
  .payment-choices > label.selected {
    border-color: var(--theme-focus);
    background: var(--theme-selected);
  }
  .payment-choices > label input {
    flex-shrink: 0;
    width: auto;
    min-height: 0;
    margin-top: 3px;
    accent-color: var(--theme-accent);
  }
  .payment-choices > label > span {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .payment-choices > label small {
    font-size: 13px;
    color: var(--theme-muted);
    font-weight: 400;
    line-height: 1.5;
  }
  .payment-account {
    display: grid;
    gap: 6px;
    max-width: 26rem;
    margin: 6px 0 2px;
  }
  .payment-account label {
    color: var(--theme-text);
    font-size: 13px;
    font-weight: 600;
  }
  .payment-account .form-help {
    margin: 0;
  }
  .payment-bank {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    color: var(--theme-success-text);
    font-size: 13px;
    line-height: 1.5;
    overflow-wrap: anywhere;
  }
  .payment-bank :global(svg) {
    flex-shrink: 0;
  }
  .payment-foreign {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(10rem, 100%), 1fr));
    gap: 12px;
    margin-top: 6px;
  }
  .payment-foreign label {
    display: grid;
    gap: 6px;
  }
  .payment-help {
    margin-bottom: 10px;
    font-size: 13px;
    line-height: 1.5;
  }
  .payment-help p {
    margin: 10px 0 0;
  }
</style>
