<script lang="ts">
  import Icon from "../../components/Icon.svelte";
  import ChoiceChips from "../../components/ChoiceChips.svelte";
  import DesignPreview from "./DesignPreview.svelte";
  import { PrepareCompanyLogo } from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { Company } from "../../../bindings/papierleicht.de/core/model/models";
  import { serviceErrorMessage } from "../../lib/errors";
  import {
    accents,
    defaultLogoScale,
    fonts,
    layouts,
    logoPositions,
    minLogoScale,
    printedLogo,
  } from "../../lib/design";
  let {
    company = $bindable(),
    disabled,
  }: {
    company: Company;
    disabled: boolean;
  } = $props();
  const group = $props.id();
  let input: HTMLInputElement;
  let preparing = $state(false),
    error = $state(""),
    warning = $state("");
  // Whose invoice the preview shows; the example until there is an own logo.
  let sample = $state<"papierleicht" | "own" | "">("");
  const own = $derived(sample ? sample === "own" : Boolean(company.logo));
  const source = $derived(company.logo ? `data:image/png;base64,${company.logo}` : "");
  const hasLogo = $derived(!own || Boolean(source));
  const plain = $derived(company.design.layout === "plain");

  let pixels = $state<{ width: number; height: number } | null>(null);
  $effect(() => {
    if (!source) {
      pixels = null;
      return;
    }
    const image = new Image();
    image.onload = () => (pixels = { width: image.naturalWidth, height: image.naturalHeight });
    image.src = source;
    return () => (image.onload = null);
  });
  // The example shows papierleicht's logo (core/service/example).
  const shownPixels = $derived(own ? pixels : { width: 900, height: 134 });
  const printed = $derived(
    hasLogo && shownPixels ? printedLogo(company.design, shownPixels) : null,
  );
  // Enlarged beyond its pixels, the own logo prints blurred.
  const blurred = $derived(own && !!printed && printed.dpi < 150);
  const size = $derived(
    printed
      ? [printed.width, printed.height].map((value) => Math.round(value)).join(" × ") + " mm"
      : "",
  );

  function readBase64(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result).replace(/^data:[^,]*,/, ""));
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(file);
    });
  }
  async function choose(event: Event) {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    input.value = "";
    if (!file) return;
    error = warning = "";
    if (file.size > 10 * 1024 * 1024) {
      error = "Das Logo darf höchstens 10 MB groß sein.";
      return;
    }
    preparing = true;
    try {
      const prepared = await PrepareCompanyLogo(await readBase64(file));
      company.logo = prepared.logo;
      warning = prepared.warning;
      sample = "own";
    } catch (e) {
      error = serviceErrorMessage(
        e,
        "Das Logo ließ sich nicht übernehmen. Probiere eine andere PNG- oder JPG-Datei.",
      );
    } finally {
      preparing = false;
    }
  }
  function remove() {
    company.logo = "";
    error = warning = "";
  }
</script>

<div class="design-settings">
  <div class="controls">
    <div class="group" role="group" aria-labelledby="{group}-layout-title">
      <h3 id="{group}-layout-title">Design</h3>
      <div class="layouts">
        {#each layouts as layout (layout.id)}
          <label class:selected={(company.design.layout ?? "") === layout.id}>
            <input
              type="radio"
              name="{group}-layout"
              checked={(company.design.layout ?? "") === layout.id}
              onchange={() => (company.design.layout = layout.id)}
              data-field={(company.design.layout ?? "") === layout.id
                ? "company.design"
                : undefined}
            />
            <span><strong>{layout.label}</strong><small>{layout.hint}</small></span>
          </label>
        {/each}
      </div>
    </div>
    {#if !plain}<div class="group" role="group" aria-labelledby="{group}-accent-title">
        <h3 id="{group}-accent-title">Farbe</h3>
        <div class="swatches">
          {#each accents as accent (accent.id)}
            <label title={accent.label} style:--swatch={accent.color}>
              <input
                type="radio"
                name="{group}-accent"
                aria-label={accent.label}
                checked={(company.design.accent ?? "") === accent.id}
                onchange={() => (company.design.accent = accent.id)}
              />
            </label>
          {/each}
        </div>
      </div>{/if}
    <div class="group" role="group" aria-labelledby="{group}-font-title">
      <h3 id="{group}-font-title">Schrift</h3>
      <ChoiceChips
        label="Schrift"
        choices={fonts}
        selected={company.design.font === "opensans" ? "opensans" : ""}
        onselect={(id) => (company.design.font = id)}
      />
    </div>
    <div class="group" role="group" aria-labelledby="{group}-head-title">
      <h3 id="{group}-head-title">Kopf</h3>
      <label class="check">
        <input
          type="checkbox"
          checked={!company.design.hideSender}
          onchange={(event) => (company.design.hideSender = !event.currentTarget.checked)}
        /> Firmenname und Anschrift zeigen
      </label>
      {#if company.design.hideSender}<p class="form-help">
          Beides steht weiter in der Absenderzeile und in der Fußzeile.
        </p>{/if}
    </div>
    <div class="group" role="group" aria-labelledby="{group}-logo-title">
      <h3 id="{group}-logo-title">Logo</h3>
      <div class="logo-actions">
        <button
          type="button"
          class="secondary"
          disabled={disabled || preparing}
          onclick={() => input.click()}
        >
          <Icon name={source ? "folder" : "plus"} size={16} />
          {preparing ? "Logo wird vorbereitet …" : source ? "Logo ersetzen …" : "Logo auswählen …"}
        </button>
        {#if source}
          <button
            type="button"
            class="text danger-text"
            disabled={disabled || preparing}
            onclick={remove}
          >
            <Icon name="trash" size={16} /> Entfernen
          </button>
        {/if}
        <input
          bind:this={input}
          class="hidden-file"
          type="file"
          accept="image/png,image/jpeg,.png,.jpg,.jpeg"
          data-field="company.logo"
          onchange={choose}
        />
      </div>
      {#if !source}<p class="form-help">
          PNG oder JPG. Transparente und weiße Ränder schneiden wir ab.
        </p>{/if}
      {#if error}<p class="logo-message error" role="alert">{error}</p>{/if}
      {#if hasLogo}
        <div class="field">
          <span>Position</span>
          <ChoiceChips
            label="Position des Logos"
            choices={logoPositions}
            selected={company.design.logoPosition === "left" ||
            company.design.logoPosition === "center"
              ? company.design.logoPosition
              : ""}
            onselect={(id) => (company.design.logoPosition = id)}
          />
        </div>
        <label class="field">
          <span>
            Größe{#if size}<small>{size}</small>{/if}
          </span>
          <input
            type="range"
            min={minLogoScale}
            max="100"
            step="1"
            {disabled}
            aria-valuetext={size}
            value={company.design.logoScale || defaultLogoScale}
            oninput={(event) => (company.design.logoScale = event.currentTarget.valueAsNumber)}
          />
        </label>
      {/if}
      {#if blurred}<p class="logo-message" role="status">
          In dieser Größe kann das Logo im Druck unscharf wirken. Stelle es kleiner oder lade eine
          Datei mit mehr Pixeln hoch.
        </p>{:else if warning}<p class="logo-message" role="status">{warning}</p>{/if}
    </div>
  </div>
  <div class="preview">
    <ChoiceChips
      label="Beispielrechnung"
      choices={[
        { id: "papierleicht", label: "Beispiel von papierleicht" },
        { id: "own", label: "Mit deinen Angaben" },
      ]}
      selected={own ? "own" : "papierleicht"}
      onselect={(id) => (sample = id)}
    />
    <DesignPreview {company} {own} />
  </div>
</div>

<style>
  .design-settings {
    display: grid;
    grid-template-columns: minmax(200px, 250px) minmax(0, 1fr);
    align-items: start;
    gap: 24px;
  }
  /* On the wide settings page the sheet keeps a height that fits the window. */
  :global(.settings) .design-settings {
    grid-template-columns: minmax(240px, 1fr) minmax(0, 540px);
    gap: 32px;
  }
  .controls {
    display: grid;
    gap: 20px;
    min-width: 0;
  }
  /* The preview stays in view while the choices scroll. */
  .preview {
    min-width: 0;
    position: sticky;
    top: 76px;
  }
  .group {
    display: grid;
    gap: 8px;
    min-width: 0;
  }
  h3 {
    margin: 0;
  }
  .group p {
    margin: 0;
  }
  .group > :global(.choice-chips) {
    margin: 0;
  }
  .layouts {
    display: grid;
    gap: 8px;
  }
  .layouts label {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    margin: 0;
    padding: 10px 12px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    cursor: pointer;
  }
  .layouts label.selected {
    border-color: var(--theme-accent);
    background: var(--theme-selected);
  }
  .layouts input {
    flex: none;
    margin: 2px 0 0;
  }
  .layouts span {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .layouts strong {
    font-size: 14px;
  }
  .layouts small {
    color: var(--theme-muted);
    font-size: 12px;
    font-weight: 400;
    line-height: 1.45;
    overflow-wrap: anywhere;
  }
  .swatches {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .swatches label {
    display: block;
    margin: 0;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--swatch);
    cursor: pointer;
  }
  .swatches label:has(input:checked) {
    outline: 2px solid var(--theme-text);
    outline-offset: 2px;
  }
  .swatches label:has(input:focus-visible) {
    outline: 2px solid var(--theme-focus);
    outline-offset: 3px;
  }
  .swatches input {
    width: 100%;
    height: 100%;
    margin: 0;
    opacity: 0;
    cursor: pointer;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 14px;
    font-weight: 400;
  }
  .logo-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .field {
    display: grid;
    gap: 6px;
    min-width: 0;
    margin: 4px 0 0;
  }
  .field > span {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 12px;
    color: var(--theme-text);
    font-size: 13px;
    font-weight: 400;
  }
  .field small {
    color: var(--theme-muted);
    font-size: 12px;
  }
  .field :global(.choice-chips) {
    margin: 0;
  }
  .field input[type="range"] {
    width: 100%;
    margin: 0;
  }
  .logo-message {
    overflow-wrap: anywhere;
    padding: 8px 12px;
    border: 1px solid var(--theme-warning-border);
    border-radius: 8px;
    background: var(--theme-warning-bg);
    color: var(--theme-warning-text);
    font-size: 13px;
  }
  .logo-message.error {
    border-color: var(--theme-error-border);
    background: var(--theme-error-bg);
    color: var(--theme-error-text);
  }
</style>
