<script lang="ts">
  // Connects the user's mailbox step by step: address, provider (recognised
  // where possible), password, test. Used by the first-run setup and by the
  // settings while no account is set up. It may sit inside another form, so it
  // brings its own buttons and handles Enter itself.
  import { onMount, tick } from "svelte";
  import * as MailAPI from "../../../bindings/papierleicht.de/core/service/mailservice";
  import type { Settings, Preset } from "../../../bindings/papierleicht.de/core/mail/models";
  import MailGuide from "../../components/MailGuide.svelte";
  import Monogram from "../../components/Monogram.svelte";
  import Notice from "../../components/Notice.svelte";
  import ProviderList from "../../components/ProviderList.svelte";
  import {
    applyMailPreset,
    mailDomain,
    portForSecurity,
    providerEntries,
    providerName,
    securityChoices,
    validMailAddress,
  } from "../../lib/mail";
  import { errorDetail, serviceErrorMessage } from "../../lib/errors";
  let {
    email = "",
    name = "",
    busy = false,
    onsaved,
  }: {
    /** Suggested sender address, e.g. the contact address of the company. */
    email?: string;
    /** Sender name customers see. */
    name?: string;
    busy?: boolean;
    /** tested: the test mail went out before saving. */
    onsaved?: (address: string, tested: boolean) => void;
  } = $props();
  type Stage = "address" | "provider" | "password" | "done";
  let stage = $state<Stage>("address");
  let settings = $state<Settings | null>(null);
  let presets = $state<Preset[]>([]);
  // svelte-ignore state_referenced_locally
  let address = $state(email.trim());
  let username = $state("");
  let password = $state("");
  let working = $state("");
  let error = $state("");
  // The test failed for another reason than the sign-in, e.g. without internet;
  // saving stays possible.
  let testFailed = $state(false);
  let tested = $state(false);
  let root: HTMLElement | undefined = $state();
  const preset = $derived(presets.find((item) => item.id === settings?.account.preset));
  // A stored password belongs to the stored address.
  let storedAddress = $state("");
  const hasPassword = $derived(Boolean(settings?.hasPassword) && storedAddress === address);
  const locked = $derived(busy || Boolean(working));
  onMount(async () => {
    try {
      const [loaded, list] = await Promise.all([MailAPI.Settings(), MailAPI.Presets()]);
      presets = list ?? [];
      settings = loaded;
      storedAddress = loaded.account.fromAddress;
      if (storedAddress) address = storedAddress;
      if (loaded.account.host && loaded.hasPassword) stage = "done";
    } catch (cause) {
      error = serviceErrorMessage(
        cause,
        "Deine E-Mail-Einstellungen konnten nicht geladen werden.",
      );
    }
  });
  async function show(next: Stage) {
    stage = next;
    error = "";
    testFailed = false;
    await tick();
    root?.querySelector<HTMLElement>("input, [role=radio]")?.focus();
  }
  function choose(id: string) {
    if (!settings) return;
    const before = settings.account.preset;
    settings.account = applyMailPreset(settings.account, presets, id);
    // A server of the provider chosen before does not belong to another one.
    if (!id && before) settings.account.host = "";
    void show("password");
  }
  async function confirmAddress() {
    if (!settings || locked) return;
    if (!validMailAddress(address)) {
      error = "Gib deine E-Mail-Adresse vollständig ein, zum Beispiel info@deine-firma.de.";
      return;
    }
    error = "";
    address = address.trim();
    working = "Anbieter wird erkannt …";
    let found = "";
    try {
      found = await MailAPI.DetectProvider(address);
    } catch {
      // Unknown provider: the user chooses.
    }
    working = "";
    if (found && presets.some((item) => item.id === found)) choose(found);
    else void show("provider");
  }
  const account = () => ({
    ...settings!.account,
    fromAddress: address,
    fromName: settings!.account.fromName || name.trim(),
    username: (preset ? "" : username.trim()) || address,
  });
  async function connect() {
    if (!settings || locked) return;
    testFailed = false;
    if (!settings.account.host.trim()) {
      error = "Trage den Postausgangsserver deines Anbieters ein.";
      return;
    }
    if (!password && !hasPassword) {
      error = "Gib das Passwort ein.";
      return;
    }
    error = "";
    working = "Verbindung wird getestet …";
    try {
      await MailAPI.SendTestMail(account(), password);
    } catch (cause) {
      error = errorDetail(cause) || "Die Testmail ließ sich nicht senden.";
      testFailed = !/\b53[45]\b/.test(error);
      working = "";
      return;
    }
    await save(true);
  }
  async function save(afterTest = false) {
    working = "Wird gespeichert …";
    error = "";
    try {
      settings = await MailAPI.SaveSettings({ ...settings!, account: account() }, password);
      password = "";
      storedAddress = address;
      tested = afterTest;
      onsaved?.(address, afterTest);
      await show("done");
    } catch (cause) {
      error = serviceErrorMessage(cause, "Dein E-Mail-Konto ließ sich nicht speichern.");
    } finally {
      working = "";
    }
  }
  function onkeydown(event: KeyboardEvent) {
    if (event.key !== "Enter" || !(event.target instanceof HTMLInputElement)) return;
    event.preventDefault();
    if (stage === "address") void confirmAddress();
    else if (stage === "password") void connect();
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="mail-setup" bind:this={root} {onkeydown}>
  {#if !settings}
    {#if !error}<p class="form-help">Wird geladen …</p>{/if}
  {:else if stage === "done"}
    <Notice tone="success" title="Dein E-Mail-Konto ist verbunden">
      <p>
        {tested
          ? `Wir haben eine Testmail an ${address} geschickt. Schau kurz in dein Postfach.`
          : `Deine Rechnungen gehen von ${address} raus.`}
      </p>
      {#snippet actions()}<button
          type="button"
          class="secondary"
          disabled={locked}
          onclick={() => show("address")}
        >
          Ändern
        </button>{/snippet}
    </Notice>
  {:else if stage === "address"}
    <div class="mail-field">
      <label for="mail-setup-address">Von welcher E-Mail-Adresse sollen Rechnungen kommen?</label>
      <div class="mail-row">
        <input
          id="mail-setup-address"
          type="text"
          inputmode="email"
          autocomplete="email"
          placeholder="info@deine-firma.de"
          bind:value={address}
          disabled={locked}
          oninput={() => (error = "")}
        /><button type="button" class="primary" disabled={locked} onclick={confirmAddress}>
          {working || "Weiter"}
        </button>
      </div>
    </div>
  {:else if stage === "provider"}
    <div class="mail-field">
      <h2>Bei welchem Anbieter ist {address}?</h2>
      <p class="form-help">
        Das ist die Firma, bei der du deine E-Mails liest oder „{mailDomain(address)}“ gemietet
        hast.
      </p>
    </div>
    <ProviderList
      entries={providerEntries(presets)}
      value="__none"
      label="E-Mail-Anbieter"
      onchoose={choose}
    />
    <div>
      <button type="button" class="text" onclick={() => show("address")}>Andere Adresse</button>
    </div>
  {:else}
    <div class="mail-account">
      <Monogram name={preset ? providerName(preset) : address} size={32} />
      <div>
        <strong>{address}</strong>
        <small>{providerName(preset)}</small>
      </div>
      <button type="button" class="text" disabled={locked} onclick={() => show("address")}>
        Andere Adresse
      </button><button
        type="button"
        class="text"
        disabled={locked}
        onclick={() => show("provider")}
      >
        Anderer Anbieter
      </button>
    </div>
    {#if preset?.unsupported}
      <Notice tone="warning" title="Mit dieser Adresse geht es leider nicht">
        <p>{preset.hint}</p>
      </Notice>
    {:else}
      {#if preset}<MailGuide {preset} />{:else}
        <p class="mail-text">
          Dein Anbieter nennt dir diese Angaben in seiner Hilfe, meist unter „E-Mail-Programm
          einrichten“ oder „Postausgang (SMTP)“.
        </p>
        <div class="mail-grid">
          <label>
            Postausgangsserver<input
              bind:value={settings.account.host}
              placeholder="smtp.dein-anbieter.de"
              disabled={locked}
            />
          </label><label>
            Verschlüsselung<select
              value={settings.account.security}
              disabled={locked}
              onchange={(event) => {
                settings!.account.security = event.currentTarget.value;
                settings!.account.port = portForSecurity(
                  event.currentTarget.value,
                  settings!.account.port,
                );
              }}
            >
              {#each securityChoices as choice}<option value={choice.id}>
                  {choice.label}
                </option>{/each}
            </select>
          </label><label>
            Port<input
              type="number"
              min="1"
              max="65535"
              bind:value={settings.account.port}
              disabled={locked}
            />
          </label><label>
            Benutzername<input
              bind:value={username}
              placeholder={address}
              autocomplete="username"
              disabled={locked}
            />
          </label>
        </div>
      {/if}
      <div class="mail-field">
        <label for="mail-setup-password">
          {preset?.passwordLabel || "Passwort deines Postfachs"}
        </label>
        <div class="mail-row">
          <input
            id="mail-setup-password"
            type="password"
            autocomplete="new-password"
            bind:value={password}
            disabled={locked}
            placeholder={hasPassword ? "Schon gespeichert" : ""}
          /><button type="button" class="primary" disabled={locked} onclick={connect}>
            {working || "Verbinden und testen"}
          </button>
        </div>
        <p class="form-help">
          Wir schicken eine Testmail an dich selbst. Das Passwort bleibt auf diesem Gerät, im
          Schlüsselbund deines Betriebssystems.
        </p>
      </div>
    {/if}
  {/if}
  {#if error}
    <Notice tone="error" role="alert">
      <p>{error}</p>
      {#snippet actions()}{#if testFailed}<button
            type="button"
            class="secondary"
            disabled={locked}
            onclick={() => save()}
          >
            Trotzdem speichern
          </button>{/if}{/snippet}
    </Notice>
  {/if}
</div>

<style>
  .mail-setup {
    display: grid;
    gap: 18px;
    min-width: 0;
  }
  .mail-field {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .mail-field label,
  .mail-grid label {
    color: var(--theme-text);
    font-size: 13px;
    font-weight: 600;
  }
  .mail-field h2 {
    margin: 0;
    font-size: var(--ui-subsection-title-size);
    overflow-wrap: anywhere;
  }
  .mail-field .form-help {
    margin: 0;
  }
  .mail-text {
    margin: 0;
    font-size: 13px;
    line-height: 1.5;
  }
  .mail-row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .mail-row input {
    flex: 1 1 240px;
    min-width: 0;
  }
  .mail-row button {
    flex-shrink: 0;
  }
  .mail-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
    gap: 12px 16px;
  }
  .mail-grid label {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .mail-account {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .mail-account > div {
    display: grid;
    flex: 1 1 14rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .mail-account strong {
    font-size: 14px;
  }
  .mail-account small {
    color: var(--theme-muted);
    font-size: 12px;
  }
  button.text {
    padding: 4px 0;
    font-size: 13px;
  }
</style>
