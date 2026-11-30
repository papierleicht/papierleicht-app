<script lang="ts">
  import { onMount } from "svelte";
  import { DesignExample } from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import type { Company } from "../../../bindings/papierleicht.de/core/model/models";
  import { previewFonts } from "../invoices/InvoiceHTML.svelte";
  import { paginateInvoice, prepareInvoice } from "../../lib/htmlInvoice";
  import { forwardSideButtons } from "../../lib/mouseBack";
  import { serviceErrorMessage } from "../../lib/errors";
  let { company, own }: { company: Company; own: boolean } = $props();

  // The next picture is set out of sight and then takes the place of the one
  // shown, so every change is seen at once and without a flash.
  const frames: HTMLIFrameElement[] = $state([]);
  let front = $state(-1);
  let height = $state(0);
  let error = $state("");
  let ready = $state(0);
  let running = false;
  let shown = "";
  const wanted = $derived(JSON.stringify({ company, own }));

  $effect(() => {
    if (ready === 2 && wanted) void draw();
  });
  async function draw() {
    if (running) return;
    running = true;
    try {
      while (wanted !== shown) {
        const current = wanted;
        const { company, own } = JSON.parse(current);
        try {
          const [html, fonts] = await Promise.all([DesignExample(company, own), previewFonts()]);
          const next = front === 0 ? 1 : 0;
          const doc = frames[next]?.contentDocument;
          if (!doc) return;
          prepareInvoice(doc, html, fonts);
          // The frame is as high as the page, so nothing scrolls inside it.
          doc.documentElement.style.overflow = "hidden";
          void doc.body.offsetHeight;
          await doc.fonts.ready;
          await Promise.all(Array.from(doc.images).map((image) => image.decode()));
          paginateInvoice(doc);
          front = next;
          error = "";
          fit();
        } catch (e) {
          error = serviceErrorMessage(e, "Die Vorschau ließ sich nicht laden.");
        }
        shown = current;
      }
    } finally {
      running = false;
    }
  }
  function fit() {
    for (const frame of frames) {
      const doc = frame?.contentDocument;
      if (!doc) continue;
      const zoom = Math.min(1, frame.clientWidth / ((210 * 96) / 25.4));
      doc.documentElement.style.zoom = String(zoom);
    }
    const doc = frames[front]?.contentDocument;
    if (doc) height = Math.ceil(doc.body.getBoundingClientRect().height);
  }
  onMount(() => {
    let scheduled = 0;
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(scheduled);
      scheduled = requestAnimationFrame(fit);
    });
    observer.observe(frames[0]);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(scheduled);
    };
  });
</script>

<div class="design-preview" aria-busy={front < 0}>
  {#if error}<p class="preview-message" role="alert">{error}</p>{/if}
  <div class="sheets" style:height={height ? `${height}px` : undefined}>
    {#each [0, 1] as index (index)}
      <!-- As in InvoiceHTML: scripts stay blocked by the policy of the page. -->
      <iframe
        bind:this={frames[index]}
        title="Beispielrechnung"
        aria-hidden={front !== index}
        tabindex="-1"
        sandbox="allow-same-origin allow-scripts"
        srcdoc={"<!doctype html><html lang=\"de\"><head><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:\"></head><body></body></html>"}
        onload={() => {
          forwardSideButtons(frames[index]);
          ready++;
        }}
        style:visibility={front === index ? "visible" : "hidden"}
      ></iframe>
    {/each}
  </div>
</div>

<style>
  .design-preview {
    width: 100%;
    min-width: 0;
    max-width: 210mm;
  }
  .sheets {
    box-sizing: content-box;
    position: relative;
    overflow: hidden;
    aspect-ratio: 210 / 297;
    border: 1px solid var(--theme-border);
    border-radius: 4px;
    background: var(--paper-white);
    box-shadow: 0 3px 16px var(--paper-shadow);
  }
  .sheets[style*="height"] {
    aspect-ratio: auto;
  }
  iframe {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    border: 0;
  }
  .preview-message {
    margin: 0 0 8px;
    color: var(--theme-error-text);
    font-size: 13px;
    overflow-wrap: anywhere;
  }
</style>
