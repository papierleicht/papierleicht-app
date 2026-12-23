<script lang="ts">
  import { onMount } from "svelte";
  import { fromApp } from "../lib/fromApp";
  import { Browser } from "@wailsio/runtime";
  import CheckList from "./CheckList.svelte";
  import Notice from "./Notice.svelte";
  import * as AccountAPI from "../../bindings/papierleicht.de/e-rechnung-studio/internal/app/accountservice";
  import type { Status } from "../../bindings/papierleicht.de/e-rechnung-studio/internal/account/models";
  import { accountErrorMessage, formatPlanDate } from "../lib/planStatus";
  import {
    newsletterConsent,
    newsletterConsentButton,
    newsletterPrivacyURL,
    trialConsent,
    trialConsentButton,
    validNewsletterEmail,
  } from "../lib/newsletter";
  import { plusHighlights } from "../lib/setupOffers";

  // The free month of Plus as a thank-you for the newsletter: the offer, the
  // sign-in with the e-mail code and the start. The setup shows it in a
  // dialog, the settings in a section; both bring the heading and the frame.
  let {
    email: suggested = "",
    source,
    busy = $bindable(false),
    action = $bindable(null),
    inlineAction = true,
    prominent = false,
    agreed = false,
    onstatus = () => {},
    onpending = () => {},
    onoutcome = () => {},
  }: {
    /** Prefills the address, e.g. with the company's contact address. */
    email?: string;
    /** Where the consent is given. */
    source: "app-onboarding" | "app-settings";
    /** True while a request runs, so a dialog around it stays open. */
    busy?: boolean;
    /** The next step as a button, null once there is none. A dialog shows it
        in its footer and sets inlineAction to false. */
    action?: { label: string; disabled: boolean; run: () => void } | null;
    inlineAction?: boolean;
    /** The short form for a window about something else: the address and one
        large button first, without the list of what Plus brings. */
    prominent?: boolean;
    /** The consent was given with this code's request, e.g. earlier in the setup. */
    agreed?: boolean;
    /** Every new account status, for the pages that show the plan. */
    onstatus?: (status: Status) => void;
    /** Whether a sign-in code this offer asked for is open. */
    onpending?: (pending: boolean) => void;
    /** How the start ended; periodEnd is set when the free month runs. */
    onoutcome?: (outcome: "started" | "used" | "unavailable", periodEnd: string) => void;
  } = $props();

  let status = $state<Status | null>(null);
  // svelte-ignore state_referenced_locally
  let email = $state(suggested);
  let code = $state("");
  // The consent is the customer's own click on the button that names it,
  // never set for them; it lasts while the code it asked for is open.
  // svelte-ignore state_referenced_locally
  let consent = $state(agreed);
  let error = $state("");
  let outcome = $state<"" | "started" | "used" | "unavailable">("");
  let periodEnd = $state("");
  let newsletterSentTo = $state("");
  const signedIn = $derived(status !== null && status.state !== "signed-out");

  function apply(next: Status) {
    status = next;
    onstatus(next);
  }

  onMount(async () => {
    try {
      status = await AccountAPI.Status();
    } catch {
      // Without a status the offer starts signed out.
    }
  });

  async function run(action: () => Promise<void>, fallback: string) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await action();
    } catch (e) {
      error = accountErrorMessage(e, fallback);
    } finally {
      busy = false;
    }
  }

  const requestCode = () =>
    run(async () => {
      const address = email.trim();
      if (!validNewsletterEmail(address)) throw new Error("Gib eine gültige E-Mail-Adresse ein.");
      apply(await AccountAPI.RequestCode(address));
      onpending(true);
    }, "Den Code konnten wir nicht anfordern. Versuche es gleich noch einmal.");

  const cancelCode = () =>
    run(async () => {
      code = "";
      consent = false;
      apply(await AccountAPI.CancelCode());
      onpending(false);
    }, "");

  const start = () =>
    run(async () => {
      if (!signedIn) {
        try {
          apply(await AccountAPI.SignIn(code));
        } catch (e) {
          // The code can be right while the plan could not be read yet: then
          // the account is signed in and the start goes on.
          const now = await AccountAPI.Status().catch(() => null);
          if (!now || now.state === "signed-out") throw e;
          apply(now);
        }
        code = "";
        onpending(false);
      }
      const result = await AccountAPI.StartTrial(consent, source);
      periodEnd = result.periodEnd;
      outcome =
        result.outcome === "started" || result.outcome === "used" ? result.outcome : "unavailable";
      // The outcome first: a page that hides the offer for Plus keeps it for the answer.
      onoutcome(outcome, periodEnd);
      apply(result.status);
    }, "Der Probemonat ließ sich nicht starten. Versuche es gleich noch einmal.");

  // Without the free month the plain newsletter stays: with its own mail to confirm.
  const subscribe = () =>
    run(async () => {
      const note = await AccountAPI.SubscribeNewsletter(status?.email ?? email.trim(), source);
      newsletterSentTo = note.email;
    }, "Die Anmeldung hat nicht geklappt. Versuche es noch einmal.");

  async function openPrivacy() {
    try {
      await Browser.OpenURL(fromApp(newsletterPrivacyURL, "probemonat"));
    } catch {
      window.open(fromApp(newsletterPrivacyURL, "probemonat"), "_blank", "noopener,noreferrer");
    }
  }

  // The button that gives the consent says so; after it only the code is left.
  const agree = (step: () => Promise<void>) => () => {
    consent = true;
    return step();
  };
  const next = $derived.by(() => {
    if (outcome) return null;
    if (!signedIn && !status?.codePending)
      return {
        label: busy ? "Wird gesendet …" : trialConsentButton,
        disabled: busy || !email.trim(),
        run: agree(requestCode),
      };
    return {
      label: busy ? "Wird gestartet …" : consent ? "Probemonat starten" : trialConsentButton,
      disabled: busy || (!signedIn && !code.trim()),
      run: agree(start),
    };
  });
  $effect(() => {
    action = next;
  });

  /** Enter in a field runs its button instead of the form around the offer. */
  const onEnter = (event: KeyboardEvent) => {
    if (event.key !== "Enter") return;
    event.preventDefault();
    if (next && !next.disabled) next.run();
  };
  const focus = (node: HTMLElement) => node.focus();
</script>

{#snippet nextButton()}
  {#if inlineAction && next}<button
      type="button"
      class="primary"
      class:trial-big={prominent}
      disabled={next.disabled}
      onclick={next.run}
    >
      {next.label}
    </button>{/if}
{/snippet}

<div class="dialog-stack trial-offer" class:prominent aria-busy={busy}>
  {#if outcome === "started"}
    <Notice tone="success" title="Dein Probemonat läuft">
      <p>Plus läuft bis {formatPlanDate(periodEnd)} und endet automatisch.</p>
    </Notice>
  {:else if outcome === "used"}
    <Notice tone="info" title="Für dieses Konto gibt es keinen Probemonat mehr">
      <p>
        Es gibt ihn einmal je Konto und nur vor dem ersten Abo. Den Newsletter kannst du trotzdem
        abonnieren.
      </p>
      {#if !newsletterSentTo}<p class="form-help">{newsletterConsent}</p>{/if}
      {#snippet actions()}
        {#if !newsletterSentTo}<button
            type="button"
            class="secondary"
            disabled={busy}
            onclick={subscribe}
          >
            {busy ? "Wird gesendet …" : newsletterConsentButton}
          </button>{/if}
      {/snippet}
    </Notice>
    {#if newsletterSentTo}
      <Notice tone="success">
        <p>
          Wir haben dir eine E-Mail an <strong>{newsletterSentTo}</strong> geschickt. Klicke auf den Link
          darin, dann bist du dabei.
        </p>
      </Notice>
    {/if}
  {:else if outcome === "unavailable"}
    <Notice tone="info">
      <p>Der Probemonat ist gerade nicht verfügbar. Die App bleibt wie bisher nutzbar.</p>
    </Notice>
  {:else}
    <!-- With the code on its way the offer is read; the room is for the code. -->
    {#if signedIn || !status?.codePending}
      <p>
        Als Dankeschön für deine Newsletter-Anmeldung schalten wir Plus 30 Tage frei. Der Probemonat
        endet automatisch: kein Abo, keine Zahlungsdaten, nichts zu kündigen.
      </p>
      {#if !prominent}<CheckList items={plusHighlights} />{/if}
    {/if}
    {#if prominent && !signedIn && !status?.codePending}
      <div class="trial-row">
        <label>
          E-Mail<input
            type="email"
            autocomplete="email"
            placeholder="name@beispiel.de"
            bind:value={email}
            disabled={busy}
            onkeydown={onEnter}
          />
        </label>
        {@render nextButton()}
      </div>
    {/if}
    {#if !consent}<p class="trial-consent">{trialConsent}</p>{/if}
    <p class="form-help">
      {#if signedIn}
        Der Newsletter geht an {status?.email}.
      {:else}
        Dafür legen wir ein kostenloses Konto für diese Adresse an.
      {/if}
      <button type="button" class="text" onclick={openPrivacy}>Datenschutzerklärung</button>
    </p>
    {#if !signedIn && !status?.codePending}
      <!-- The short form shows the field and its button above. -->
      {#if !prominent}<div class="trial-row">
          <label>
            E-Mail<input
              type="email"
              autocomplete="email"
              placeholder="name@beispiel.de"
              bind:value={email}
              disabled={busy}
              onkeydown={onEnter}
            />
          </label>
          {@render nextButton()}
        </div>{/if}
    {:else if !signedIn}
      <p>
        Wir haben einen achtstelligen Code an <strong>{status?.pendingEmail}</strong> geschickt. Er gilt
        24 Stunden.
      </p>
      <div class="trial-row">
        <label>
          Code aus der E-Mail<input
            inputmode="numeric"
            autocomplete="one-time-code"
            bind:value={code}
            disabled={busy}
            onkeydown={onEnter}
            use:focus
          />
        </label>
        {@render nextButton()}
        <button type="button" class="text" disabled={busy} onclick={cancelCode}>
          Andere E-Mail
        </button>
      </div>
    {:else if inlineAction}
      <div class="trial-row">{@render nextButton()}</div>
    {/if}
  {/if}
  {#if error}<Notice tone="error" role="alert"><p>{error}</p></Notice>{/if}
</div>

<style>
  .trial-offer {
    max-width: 720px;
  }
  .trial-offer :global(strong) {
    overflow-wrap: anywhere;
  }
  .form-help button {
    padding: 0;
    font-size: inherit;
  }
  /* A field with its button: side by side while there is room, below otherwise. */
  .trial-row {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 10px;
    min-width: 0;
  }
  .trial-row label {
    display: grid;
    flex: 1 1 240px;
    gap: var(--ui-label-gap);
    min-width: 0;
    max-width: 380px;
  }
  .trial-row input {
    width: 100%;
    min-width: 0;
  }
  .trial-row button {
    flex-shrink: 0;
  }
  .trial-consent {
    margin: 0;
  }
  .trial-big {
    min-height: 3rem;
    justify-content: center;
    font-size: 1.1rem;
  }
  /* The short form: the field takes the rest of the row, as high as the button. */
  .prominent .trial-row label {
    flex: 1 1 160px;
    max-width: none;
  }
  .prominent .trial-row input {
    min-height: 3rem;
  }
</style>
