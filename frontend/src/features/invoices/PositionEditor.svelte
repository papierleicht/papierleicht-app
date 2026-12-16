<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { dismissDialog } from "../../lib/dismissDialog";
  import { onDestroy, onMount, tick, untrack } from "svelte";
  import type {
    InvoiceLine,
    InvoiceSummary,
    Product,
  } from "../../../bindings/papierleicht.de/core/model/models";
  import Icon from "../../components/Icon.svelte";
  import Notice from "../../components/Notice.svelte";
  import { newLine, isBlankLine, invoiceUnits, linesFromEarlier } from "../../lib/invoiceDraft";
  import EarlierInvoiceDialog from "./EarlierInvoiceDialog.svelte";
  import { taxChoices, taxReasons } from "../../lib/tax";
  import { grossUnitPrice, netUnitPrice, roundPrice, typedPrice } from "../../lib/priceInput";
  import PurchaseSourceField from "./PurchaseSourceField.svelte";
  import {
    attributeIncomplete,
    cleanAttributes,
    withCleanAttributes,
  } from "../../lib/lineAttributes";
  import { linkText } from "../../lib/links";
  import Slot from "../../editions/Slot.svelte";
  import { applyLineChange } from "../../lib/editions";
  import type { InvoiceDraft } from "../../../bindings/papierleicht.de/core/model/models";

  let {
    lines,
    draft = null,
    quote = false,
    products,
    standardTax: storedStandard,
    taxTreatment: storedTreatment = "standard",
    mixedTax = false,
    defaultLineTax = "standard",
    signedQuantities = false,
    initialIndex = 0,
    earlier = [],
    loadEarlier,
    onsave,
    ondirtychange,
    oncancel,
  }: {
    lines: InvoiceLine[];
    /** The invoice the positions belong to; editions see it next to each position. */
    draft?: InvoiceDraft | null;
    quote?: boolean;
    products: Product[];
    standardTax: boolean;
    taxTreatment?: string;
    mixedTax?: boolean;
    defaultLineTax?: string;
    signedQuantities?: boolean;
    initialIndex?: number;
    /** The customer's earlier invoices whose positions can be taken over. */
    earlier?: InvoiceSummary[];
    loadEarlier?: (id: string) => Promise<InvoiceLine[]>;
    /** The tax treatment comes along when a rate of Umsatzsteuer was entered instead of § 19. */
    onsave: (lines: InvoiceLine[], taxTreatment?: string) => void;
    ondirtychange: (dirty: boolean) => void;
    oncancel: () => void;
  } = $props();

  // Under § 19 UStG the rate is filled in as 0 % and can still be changed, e.g. by
  // a business that has outgrown it. Corrections follow the original invoice.
  const changeable = $derived(
    storedTreatment === "small-business" &&
      !mixedTax &&
      (quote || !draft || draft.kind === "invoice"),
  );
  let charges = $state(false);
  const standardTax = $derived(storedStandard || charges);
  const taxTreatment = $derived(charges ? "standard" : storedTreatment);
  const smallBusiness = $derived(defaultLineTax === "small-business");
  // 0 % stays on screen until a rate is entered; then it counts for the document.
  function shownRate(line: InvoiceLine) {
    return changeable && !charges ? "0" : line.taxRate;
  }
  function setRate(line: InvoiceLine, value: string) {
    if (changeable && !charges) {
      if (!(Number(value.trim().replace(",", ".")) > 0)) return;
      line.taxCategory = "S";
      charges = true;
    }
    line.taxRate = value;
  }

  // Typing replaces the filled-in 0 wherever the cursor stands, or 19 would become 190 %.
  // Selecting on focus is not enough: WebKit sets the cursor again after a click.
  function selectFilled(event: Event & { currentTarget: HTMLInputElement }) {
    if (changeable && !charges) event.currentTarget.select();
  }

  let dialog: HTMLDialogElement;
  let working: InvoiceLine[] = $state([]);
  let query = $state("");
  let catalog = $state(false);
  let fromEarlier = $state(false);
  let earlierBusy = $state(false);
  let earlierError = $state("");
  let submissionError = $state("");
  const initial = untrack(() => JSON.stringify(lines));
  let ready = $state(false);
  const matches = $derived(
    products.filter((product) =>
      (product.name + " " + product.description)
        .toLocaleLowerCase("de")
        .includes(query.trim().toLocaleLowerCase("de")),
    ),
  );
  async function focusLine(index: number) {
    await tick();
    dialog.querySelector<HTMLInputElement>(`[data-line-index="${index}"] input`)?.focus();
  }
  async function addFree() {
    let index = working.findIndex(isBlankLine);
    if (index < 0) {
      working = [
        ...working,
        { ...newLine(), ...(mixedTax ? { taxTreatment: defaultLineTax } : {}) },
      ];
      index = working.length - 1;
    }
    catalog = false;
    await focusLine(index);
  }
  async function useProduct(product: Product) {
    const line: InvoiceLine = {
      id: crypto.randomUUID(),
      productId: product.id,
      articleNumber: product.articleNumber,
      name: product.name,
      description: product.description,
      quantity: "1",
      unit: product.unit,
      unitPrice: product.unitPrice,
      taxRate: product.taxRate,
      taxCategory: product.taxCategory,
      ...(mixedTax ? { taxTreatment: defaultLineTax } : {}),
    };
    let index = working.findIndex(isBlankLine);
    if (index >= 0) {
      working[index] = line;
      working = [...working];
    } else {
      working = [...working, line];
      index = working.length - 1;
    }
    catalog = false;
    query = "";
    await focusLine(index);
  }
  // Takes over every position of an earlier invoice in place of empty rows.
  async function useEarlier(item: InvoiceSummary) {
    if (!loadEarlier || earlierBusy) return;
    earlierBusy = true;
    earlierError = "";
    try {
      const taken = linesFromEarlier(await loadEarlier(item.id), mixedTax, defaultLineTax);
      if (!taken.length) {
        earlierError = `Rechnung ${item.number} hat keine Positionen.`;
        return;
      }
      const kept = working.filter((line) => !isBlankLine(line));
      working = [...kept, ...taken];
      fromEarlier = false;
      await focusLine(kept.length);
    } catch {
      earlierError = `Die Positionen von Rechnung ${item.number} ließen sich nicht laden.`;
    } finally {
      earlierBusy = false;
    }
  }
  function removeLine(index: number) {
    if (working.length <= 1) return;
    working = working.filter((_, i) => i !== index);
  }
  async function addAttribute(line: InvoiceLine, index: number) {
    line.attributes = [...(line.attributes ?? []), { name: "", value: "" }];
    await tick();
    dialog
      .querySelector<HTMLInputElement>(
        `[data-line-index="${index}"] [data-attribute="${line.attributes.length - 1}"] input`,
      )
      ?.focus();
  }
  function removeAttribute(line: InvoiceLine, attribute: number) {
    line.attributes = (line.attributes ?? []).filter((_, i) => i !== attribute);
  }
  // Keep the user's decimal input intact while typing; invalidate it when net or tax changes.
  let grossInputs: Record<string, { value: string; net: string; rate: string }> = $state({});
  let netInputs: Record<string, string> = $state({});
  function netPrice(line: InvoiceLine) {
    return netInputs[line.id] === line.unitPrice
      ? line.unitPrice
      : roundPrice(line.unitPrice) || line.unitPrice;
  }
  function setNetPrice(line: InvoiceLine, value: string) {
    line.unitPrice = value;
    netInputs[line.id] = value;
    delete grossInputs[line.id];
  }
  function finishNetPrice(line: InvoiceLine) {
    // Merely focusing the rounded display must not overwrite a precise converted price.
    if (netInputs[line.id] === line.unitPrice) {
      const rounded = roundPrice(typedPrice(line.unitPrice));
      if (rounded) line.unitPrice = rounded;
    }
    delete netInputs[line.id];
  }
  function finishGrossPrice(line: InvoiceLine) {
    const entry = grossInputs[line.id];
    if (entry && entry.net === line.unitPrice && entry.rate === effectiveRate(line)) {
      const rounded = roundPrice(typedPrice(entry.value));
      if (rounded) setGrossPrice(line, rounded);
    }
  }
  // The same columns with and without Umsatzsteuer, so nothing moves when a small
  // business grows out of § 19 UStG.
  const netLabel = $derived(
    standardTax || mixedTax || taxTreatment === "small-business" ? "Preis netto" : "Verkaufspreis",
  );
  function effectiveRate(line: InvoiceLine) {
    const treatment = mixedTax ? line.taxTreatment || "standard" : taxTreatment;
    return treatment === "standard" ? line.taxRate : "0";
  }
  function grossPrice(line: InvoiceLine) {
    const entry = grossInputs[line.id];
    const rate = effectiveRate(line);
    return entry && entry.net === line.unitPrice && entry.rate === rate
      ? entry.value
      : grossUnitPrice(line.unitPrice, rate);
  }
  function setGrossPrice(line: InvoiceLine, value: string) {
    const rate = effectiveRate(line);
    delete netInputs[line.id];
    line.unitPrice = netUnitPrice(value, rate);
    grossInputs[line.id] = { value, net: line.unitPrice, rate };
  }
  async function submit() {
    const invalid = working.findIndex((line) => !line.name.trim());
    if (!working.length || invalid >= 0) {
      submissionError = `Gib für Position ${Math.max(0, invalid) + 1} eine Bezeichnung ein.`;
      if (invalid >= 0) await focusLine(invalid);
      return;
    }
    // BR-54: name and value of an attribute go together.
    for (const [index, line] of working.entries()) {
      const { incomplete } = cleanAttributes(line.attributes);
      if (incomplete < 0) continue;
      submissionError = `Position ${index + 1}: ${attributeIncomplete}`;
      await tick();
      const row = dialog.querySelector(
        `[data-line-index="${index}"] [data-attribute="${incomplete}"]`,
      );
      [...(row?.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>("input, textarea") ?? [])]
        .find((field) => !field.value.trim())
        ?.focus();
      return;
    }
    submissionError = "";
    working.forEach((line) => {
      finishNetPrice(line);
      finishGrossPrice(line);
    });
    onsave(working.map(withCleanAttributes), charges ? taxTreatment : undefined);
  }

  onMount(async () => {
    working = lines.map((line) => ({
      ...line,
      ...(mixedTax && !line.taxTreatment ? { taxTreatment: defaultLineTax } : {}),
    }));
    ready = true;
    dialog.showModal();
    await focusLine(initialIndex);
  });
  $effect(() => {
    if (ready) ondirtychange(charges || JSON.stringify(working) !== initial);
  });
  onDestroy(() => ondirtychange(false));
</script>

<dialog
  use:dismissDialog
  aria-labelledby="position-title"
  bind:this={dialog}
  class="position-dialog"
  oncancel={(event) => {
    event.preventDefault();
    oncancel();
  }}
>
  <form
    class="modal position-editor"
    onsubmit={(event) => {
      event.preventDefault();
      submit();
    }}
    aria-labelledby="position-title"
  >
    <header>
      <div>
        <h2 id="position-title">Positionen bearbeiten</h2>
        <p class="heading-subtitle">{quote ? "Angebotsinhalt" : "Rechnungsinhalt"}</p>
        <p>
          Erfasse Leistungen, Mengen und Preise an einem Ort. Netto- und Bruttopreise gelten pro
          Einheit. Nenne in Bezeichnung und Beschreibung Art, Umfang und Inhalt der Leistung, zum
          Beispiel „Webdesign: Relaunch Startseite, 12 Std.“. Bei E-Rechnungen muss die Leistung
          schon in den strukturierten Daten genau genug stehen.
        </p>
        {#if standardTax || mixedTax}<p>
            Gibst du einen Bruttopreis ein, rechnet die App daraus den Nettopreis. Die E-Rechnung
            rechnet vom Nettobetrag aus, deshalb kann der Gesamtbetrag um wenige Cent vom
            Bruttopreis abweichen. Prüfe ihn in der Vorschau.
          </p>{/if}
      </div>
      <button
        type="button"
        aria-label="Schließen"
        class="dialog-close"
        title="Schließen (Esc)"
        onclick={oncancel}
      >
        <Icon name="close" />
      </button>
    </header>

    <div class="position-editor-toolbar">
      <button class="secondary" type="button" onclick={addFree}>
        <Icon name="plus" size={16} /> Position hinzufügen
      </button>
      {#if products.length}<button
          class="secondary"
          class:active={catalog}
          type="button"
          onclick={() => {
            catalog = !catalog;
            fromEarlier = false;
          }}
        >
          <Icon name="products" size={16} /> Aus Artikeln wählen
        </button>{/if}
      {#if earlier.length && loadEarlier}<button
          class="secondary"
          type="button"
          onclick={() => {
            fromEarlier = true;
            catalog = false;
            earlierError = "";
          }}
        >
          <Icon name="invoices" size={16} /> Aus früherer Rechnung
        </button>{/if}
      <span>{working.length} {working.length === 1 ? "Position" : "Positionen"}</span>
    </div>

    {#if catalog}
      <section class="position-catalog" aria-label="Gespeicherte Artikel">
        <input
          aria-label="Artikel suchen"
          placeholder="Artikel oder Leistung suchen"
          bind:value={query}
        />
        <div class="catalog-results">
          {#each matches as product}
            <button type="button" onclick={() => useProduct(product)}>
              <span class="catalog-text">
                <strong title={product.name}>{product.name}</strong>{#if product.description}<small
                    title={product.description}
                  >
                    {product.description}
                  </small>{/if}
              </span><span class="catalog-price">{product.unitPrice.replace(".", ",")} €</span>
            </button>
          {/each}
          {#if !matches.length}<p>Keine passenden Artikel.</p>{/if}
        </div>
      </section>
    {/if}

    <div class="position-table-wrap" oninput={() => (submissionError = "")}>
      {#if signedQuantities}<p class="form-help">
          <Term id="rechnungskorrektur">Rechnungskorrektur</Term>: negative Mengen mindern den
          Betrag. Einzelpreise bleiben positiv.
        </p>{/if}
      <table class="position-edit-table" class:per-position-tax={mixedTax}>
        <thead>
          <tr>
            <th>Pos.</th><th>Bezeichnung</th><th>Menge</th><th>Einheit</th><th>{netLabel}</th><th>
              {#if mixedTax}<Term id="steuerfall">Steuerfall</Term> / USt.{:else}USt.{/if}
            </th><th>Preis brutto</th><th aria-label="Aktion"></th>
          </tr>
        </thead>
        <tbody>
          {#each working as line, index (line.id)}
            <tr data-line-index={index}>
              <td class="position-number">{index + 1}</td>
              <td class="position-description">
                <input
                  required
                  aria-label={`Bezeichnung Position ${index + 1}`}
                  bind:value={line.name}
                  placeholder="Leistung oder Artikel"
                /><textarea
                  aria-label={`Beschreibung Position ${index + 1}`}
                  bind:value={line.description}
                  placeholder="Beschreibung (optional)"></textarea>
                {#if (mixedTax ? line.taxTreatment || "standard" : taxTreatment).startsWith("margin-")}
                  <p class="form-help">
                    {taxReasons[mixedTax ? line.taxTreatment! : taxTreatment]}
                  </p>
                  {#if !quote}<div class="position-tax-reason">
                      <label>
                        Einkaufspreis je Einheit (intern)<span class="input-suffix">
                          <input
                            data-field={`lines.${index}.purchasePrice`}
                            aria-label={`Einkaufspreis Position ${index + 1}`}
                            inputmode="decimal"
                            bind:value={line.purchasePrice}
                            placeholder="für die Steuer auf die Marge"
                            onblur={() => {
                              const rounded = roundPrice(typedPrice(line.purchasePrice ?? ""));
                              if (rounded) line.purchasePrice = rounded;
                            }}
                          /><span>€</span>
                        </span>
                      </label>
                      <PurchaseSourceField
                        source={line.purchaseLink}
                        quantity={line.quantity}
                        onchange={(choice) => {
                          if (choice) line.purchaseLink = choice.link;
                          else delete line.purchaseLink;
                          if (choice?.price) line.purchasePrice = choice.price;
                        }}
                      />
                      <p class="form-help">
                        Erscheint nicht auf der Rechnung. Die App rechnet damit die Umsatzsteuer auf
                        deine Marge aus.
                      </p>
                    </div>{/if}
                {/if}
                <div class="line-attributes" data-field={`lines.${index}.attributes`}>
                  {#if line.attributes?.length}
                    <p class="line-attributes-title">
                      Merkmale <span>
                        erscheinen unter der Position auf {quote ? "dem Angebot" : "der Rechnung"}
                      </span>
                    </p>
                    {#each line.attributes as attribute, a}
                      <div class="line-attribute" data-attribute={a}>
                        <input
                          aria-label={`Name des Merkmals ${a + 1}, Position ${index + 1}`}
                          placeholder="Name, z. B. Seriennummer"
                          bind:value={attribute.name}
                        /><textarea
                          rows="1"
                          aria-label={`Wert des Merkmals ${a + 1}, Position ${index + 1}`}
                          placeholder="Wert"
                          bind:value={attribute.value}
                          onkeydown={(event) => {
                            if (event.key === "Enter") event.preventDefault();
                          }}></textarea><button
                          class="remove-position"
                          type="button"
                          aria-label={`Merkmal ${a + 1} von Position ${index + 1} entfernen`}
                          title="Merkmal entfernen"
                          onclick={() => removeAttribute(line, a)}
                        >
                          <Icon name="trash" size={16} />
                        </button>
                      </div>
                    {/each}
                  {/if}
                  <button class="text" type="button" onclick={() => addAttribute(line, index)}>
                    <Icon name="plus" size={14} /> Merkmal hinzufügen
                  </button>
                </div>
                {#if line.links?.length}
                  <ul class="line-links" aria-label={`Verknüpfungen von Position ${index + 1}`}>
                    {#each line.links as link}<li>Verknüpft: {linkText(link)}</li>{/each}
                  </ul>
                {/if}
                {#if !quote}<Slot
                    name="invoice.line.extra"
                    props={{
                      draft,
                      line,
                      index,
                      change: (patch) => applyLineChange(line, patch),
                    }}
                  />{/if}
                {#if mixedTax && line.taxTreatment && !["standard", "zero-rated", "margin-goods", "margin-art", "margin-collectibles"].includes(line.taxTreatment)}
                  <div class="position-tax-reason">
                    <label>
                      Befreiungsgrund<input
                        data-field={`lines.${index}.exemptionReason`}
                        required={line.taxTreatment === "exempt" && !line.exemptionCode}
                        bind:value={line.exemptionReason}
                        placeholder="Standardhinweis automatisch verwenden"
                      />
                    </label>
                    {#if line.taxTreatment === "exempt"}<label>
                        Befreiungscode der E-Rechnung (optional)<input
                          data-field={`lines.${index}.exemptionCode`}
                          bind:value={line.exemptionCode}
                          placeholder="z. B. VATEX-EU-132"
                        />
                      </label>{/if}
                  </div>
                {/if}
              </td>
              <td>
                <input
                  required
                  aria-label={`Menge Position ${index + 1}`}
                  inputmode="decimal"
                  bind:value={line.quantity}
                />
              </td>
              <td>
                <select aria-label={`Einheit Position ${index + 1}`} bind:value={line.unit}>
                  {#each invoiceUnits as unit}<option value={unit[0]}>
                      {unit[1]}
                    </option>{/each}{#if !invoiceUnits.some((unit) => unit[0] === line.unit)}<option
                      value={line.unit}
                    >
                      {line.unit}
                    </option>{/if}
                </select>
              </td>
              <td data-label={netLabel}>
                <span class="input-suffix">
                  <input
                    required
                    aria-label={`Nettopreis Position ${index + 1}`}
                    inputmode="decimal"
                    bind:value={() => netPrice(line), (value) => setNetPrice(line, value)}
                    onblur={() => finishNetPrice(line)}
                  /><span>€</span>
                </span>
              </td>
              <td class="position-tax-cell">
                {#if mixedTax}<select
                    class="position-tax-select"
                    aria-label={`Steuerfall Position ${index + 1}`}
                    title={taxChoices.find(
                      (choice) => choice.id === (line.taxTreatment || "standard"),
                    )?.label}
                    data-field={`lines.${index}.taxTreatment`}
                    value={line.taxTreatment || "standard"}
                    onchange={(event) => {
                      line.taxTreatment = event.currentTarget.value;
                      line.taxCategory = "S";
                      line.exemptionCode = "";
                      line.exemptionReason = "";
                    }}
                  >
                    {#each taxChoices as choice}<option value={choice.id}>
                        {choice.label}
                      </option>{/each}
                  </select>{/if}
                {#if standardTax || changeable || (mixedTax && (!line.taxTreatment || line.taxTreatment === "standard"))}<span
                    class="input-suffix"
                  >
                    <input
                      required
                      aria-label={`Umsatzsteuer Position ${index + 1}`}
                      inputmode="decimal"
                      bind:value={() => shownRate(line), (value) => setRate(line, value)}
                      onkeydown={selectFilled}
                      onpaste={selectFilled}
                    /><span>%</span>
                  </span>{#if changeable && !charges}<small class="rate-reason">
                      Kleinunternehmer
                    </small>{/if}{:else}<span class="fixed-tax">
                    {taxTreatment.startsWith("margin-") ||
                    (mixedTax && line.taxTreatment?.startsWith("margin-"))
                      ? "—"
                      : (mixedTax ? line.taxTreatment : taxTreatment) === "zero-rated"
                        ? "0 %"
                        : (mixedTax ? line.taxTreatment : taxTreatment) === "small-business"
                          ? "0 % (Kleinunternehmer)"
                          : "Nicht ausgewiesen"}
                  </span>{/if}
              </td>
              <td class="position-amount">
                <span class="input-suffix">
                  <input
                    required
                    aria-label={`Bruttopreis Position ${index + 1}`}
                    inputmode="decimal"
                    pattern="[0-9]+([.,][0-9]+)?"
                    title="Bruttopreis pro Einheit, z. B. 119,00"
                    bind:value={() => grossPrice(line), (value) => setGrossPrice(line, value)}
                    onblur={() => finishGrossPrice(line)}
                  /><span>€</span>
                </span>
              </td>
              <td>
                <button
                  class="remove-position"
                  type="button"
                  aria-label={`Position ${index + 1} entfernen`}
                  title="Position entfernen"
                  disabled={working.length <= 1}
                  onclick={() => removeLine(index)}
                >
                  <Icon name="trash" size={16} />
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if submissionError}<p class="dialog-error position-error" role="alert">
        {submissionError}
      </p>{/if}

    {#if charges}<div class="rate-notice">
        <Notice tone="warning">
          <p>
            {#if smallBusiness}Im Profil bist du Kleinunternehmer. Diese Umsatzsteuer schuldest du
              in der Regel trotzdem.{:else}Diese {quote
                ? "Angebotspositionen"
                : "Rechnungspositionen"}
              weisen jetzt Umsatzsteuer aus.{/if} Die Nettopreise bleiben gleich.
          </p>
          {#snippet actions()}<button
              class="secondary"
              type="button"
              onclick={() => (charges = false)}
            >
              Wieder 0 %
            </button>{/snippet}
        </Notice>
      </div>{/if}
    <footer>
      <span class="footer-spacer"></span><button class="secondary" type="button" onclick={oncancel}>
        Abbrechen
      </button><button class="primary">Positionen übernehmen</button>
    </footer>
  </form>
</dialog>
{#if fromEarlier}<EarlierInvoiceDialog
    invoices={earlier}
    busy={earlierBusy}
    error={earlierError}
    onchoose={useEarlier}
    onclose={() => (fromEarlier = false)}
  />{/if}

<style>
  .rate-notice {
    flex: none;
    padding: 12px 20px;
  }
  .rate-reason {
    display: block;
    margin-top: 4px;
    color: var(--theme-muted);
    font-size: 12px;
  }
  /* Attributes: name and value side by side while there is room; a long
     value wraps inside its field. */
  .line-attributes {
    display: grid;
    gap: 6px;
    justify-items: start;
    min-width: 0;
    margin-top: 8px;
  }
  .line-attributes-title {
    margin: 0;
    font-size: 12px;
    font-weight: 600;
  }
  .line-attributes-title span {
    font-weight: 400;
    color: var(--theme-muted);
  }
  .line-attribute {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: flex-start;
    width: 100%;
    min-width: 0;
  }
  .line-attribute input {
    flex: 1 1 9rem;
    min-width: 0;
  }
  /* As high as the name until the value needs more lines. */
  .line-attributes .line-attribute textarea {
    flex: 3 1 12rem;
    min-width: 0;
    min-height: var(--ui-control-height);
    margin: 0;
    resize: vertical;
    field-sizing: content;
    overflow-wrap: anywhere;
  }
  .line-attributes > button.text {
    font-size: 13px;
  }
  .line-attribute .remove-position {
    flex: none;
  }
  .line-links {
    display: grid;
    gap: 2px;
    margin: 8px 0 0;
    padding: 0;
    list-style: none;
    font-size: 12px;
    color: var(--theme-muted);
    overflow-wrap: anywhere;
  }
  /* Saved articles with long names or descriptions stay two lines each
     (full text on hover); the price never breaks. In a low window the list
     gets shorter so the dialog footer stays visible. */
  .catalog-results {
    max-height: min(170px, 22vh);
    overscroll-behavior: contain;
  }
  .catalog-text {
    min-width: 0;
  }
  .catalog-text strong,
  .catalog-text small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .catalog-price {
    flex: none;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
</style>
