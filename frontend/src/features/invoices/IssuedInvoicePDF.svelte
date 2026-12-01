<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { IssuedInvoicePDF } from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import { observePDFSize } from "../../lib/pdfSizing";
  import type { PDFDocumentLoadingTask, PDFDocumentProxy } from "pdfjs-dist/legacy/build/pdf.mjs";
  let {
    id,
    fallback,
  }: {
    id: string;
    /** Shown when there is no PDF, or while it can not be shown. */
    fallback: Snippet;
  } = $props();

  // What was issued is what you see: the stored PDF itself, all its pages.
  let host: HTMLDivElement;
  let size = $state({ width: 0, density: 1 });
  let missing = $state(false);
  let shown = $state(false);
  let loaded = $state.raw<{
    pdf: PDFDocumentProxy;
    render: typeof import("../../lib/pdfViewer").renderPDFPage;
  } | null>(null);
  onMount(() => observePDFSize(host, (width, density) => (size = { width, density })));
  $effect(() => {
    const wanted = id;
    loaded = null;
    missing = shown = false;
    host?.replaceChildren();
    let cancelled = false;
    let task: PDFDocumentLoadingTask | undefined;
    void (async () => {
      try {
        const [encoded, viewer] = await Promise.all([
          IssuedInvoicePDF(wanted),
          import("../../lib/pdfViewer"),
        ]);
        if (cancelled) return;
        if (!encoded) {
          missing = true;
          return;
        }
        task = viewer.loadPDF(encoded);
        const pdf = await task.promise;
        if (!cancelled) loaded = { pdf, render: viewer.renderPDFPage };
      } catch {
        if (!cancelled) missing = true;
      }
    })();
    return () => {
      cancelled = true;
      void task?.destroy().catch(() => {});
    };
  });
  $effect(() => {
    const document = loaded;
    const { width, density } = size;
    if (!document || !width) return;
    const controller = new AbortController();
    void (async () => {
      try {
        const pages: HTMLElement[] = [];
        for (let number = 1; number <= document.pdf.numPages; number++) {
          const page = await document.pdf.getPage(number);
          const { canvas, accessibleText } = await document.render(
            page,
            number,
            width,
            density,
            controller.signal,
          );
          pages.push(canvas, accessibleText);
        }
        if (controller.signal.aborted) return;
        host.replaceChildren(...pages);
        shown = true;
      } catch {
        if (!controller.signal.aborted) missing = true;
      }
    })();
    return () => controller.abort();
  });
</script>

{#if missing}{@render fallback()}{/if}
<div
  bind:this={host}
  class="issued-pdf"
  class:waiting={!shown}
  hidden={missing}
  aria-label="Ausgestellte Rechnung"
  aria-busy={!shown && !missing}
></div>

<style>
  .issued-pdf {
    position: relative;
    width: 100%;
    max-width: 210mm;
    margin: 0 auto;
  }
  .waiting {
    aspect-ratio: 210 / 297;
    background: var(--paper-white);
  }
  .issued-pdf :global(canvas) {
    display: block;
    width: 100%;
    height: auto;
    margin-bottom: 24px;
    background: var(--paper-white);
  }
  .issued-pdf :global(canvas:last-of-type) {
    margin-bottom: 0;
  }
</style>
