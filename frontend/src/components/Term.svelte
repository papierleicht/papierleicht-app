<script lang="ts">
  import type { Snippet } from "svelte";
  import { fromApp } from "../lib/fromApp";
  import { tick } from "svelte";
  import { Browser } from "@wailsio/runtime";
  import { glossaryTerm, lexiconUrl, tipPosition } from "../lib/glossary";
  import { recordHint } from "../lib/usageHints";

  // A term the app explains where it stands: a short explanation on hover,
  // focus or tap, and a link to its page in the lexicon on papierleicht.de.
  // The word keeps the role of a term, not of a button: inside a <label> its
  // text stays part of the field's name, and a <button> would even become the
  // labelled control instead of the field. Focus and Enter open it all the same.
  // Mark a term once per view, where it first matters.
  let { id, children }: { id: string; children?: Snippet } = $props();

  const entry = $derived(glossaryTerm(id));
  const tipId = $props.id();
  let open = $state(false);
  let pinned = $state(false);
  let word = $state<HTMLSpanElement>();
  let tip = $state<HTMLSpanElement>();
  let position = $state({ left: 0, top: 0 });
  let timer: ReturnType<typeof setTimeout> | undefined;
  // An explanation counts as read once it stayed open a moment, not when the
  // mouse only passed over the word.
  let reading: ReturnType<typeof setTimeout> | undefined;

  // The popover API puts the tip into the top layer, above dialogs and outside
  // containers that clip; without it the tip is a fixed box all the same.
  const topLayer = typeof HTMLElement !== "undefined" && "showPopover" in HTMLElement.prototype;

  async function show() {
    clearTimeout(timer);
    if (open || !entry) return;
    open = true;
    clearTimeout(reading);
    reading = setTimeout(() => recordHint("begriff", id), 800);
    await tick();
    if (!tip) return;
    if (topLayer) tip.showPopover();
    if (!word) return;
    const rect = word.getBoundingClientRect();
    position = tipPosition(rect, tip.getBoundingClientRect(), {
      width: window.innerWidth,
      height: window.innerHeight,
    });
  }

  function hide() {
    clearTimeout(timer);
    clearTimeout(reading);
    if (tip && topLayer && tip.matches(":popover-open")) tip.hidePopover();
    open = false;
    pinned = false;
  }

  function later(action: () => void, ms: number) {
    clearTimeout(timer);
    timer = setTimeout(action, ms);
  }

  function toggle() {
    if (open && pinned) hide();
    else {
      pinned = true;
      void show();
    }
  }

  function key(event: KeyboardEvent) {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      toggle();
    } else if (event.key === "Escape" && open) {
      // Only the tip closes; a dialog around it stays open.
      event.preventDefault();
      event.stopPropagation();
      hide();
    }
  }

  function leave() {
    if (!pinned) later(hide, 200);
  }

  function blur(event: FocusEvent) {
    const next = event.relatedTarget as Node | null;
    if (next && (tip?.contains(next) || word?.contains(next))) return;
    later(hide, 120);
  }

  function outside(event: PointerEvent) {
    const target = event.target as Node;
    if (open && !word?.contains(target) && !tip?.contains(target)) hide();
  }

  async function openLexicon(event: MouseEvent) {
    event.preventDefault();
    const url = fromApp(lexiconUrl(id), "begriff", id);
    try {
      await Browser.OpenURL(url);
    } catch {
      window.open(url, "_blank", "noopener");
    }
    hide();
  }
</script>

<svelte:window
  onscroll={() => open && hide()}
  onresize={() => open && hide()}
  onpointerdown={outside}
/>

{#if entry}<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
  <span
    class="term"
    class:open
    role="term"
    tabindex="0"
    aria-describedby={open ? tipId : undefined}
    bind:this={word}
    onclick={(event) => {
      event.preventDefault();
      event.stopPropagation();
      toggle();
    }}
    onkeydown={key}
    onpointerenter={(event) => event.pointerType === "mouse" && later(show, 150)}
    onpointerleave={leave}
    onfocus={() => void show()}
    onblur={blur}
  >
    {#if children}{@render children()}{:else}{entry.term}{/if}
  </span>{#if open}<!-- The tip only times its own closing and lets Escape close it. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions --><span
      class="term-tip"
      id={tipId}
      role="note"
      popover={topLayer ? "manual" : undefined}
      style:left="{position.left}px"
      style:top="{position.top}px"
      bind:this={tip}
      onpointerenter={() => clearTimeout(timer)}
      onpointerleave={leave}
      onfocusout={blur}
      onkeydown={key}
    >
      <strong>{entry.term}</strong>
      <span>{entry.short}</span>
      <a href={lexiconUrl(id)} onclick={openLexicon}>Mehr im Lexikon</a>
    </span>{/if}{:else}{@render children?.()}{/if}

<style>
  .term {
    text-decoration: underline dotted;
    text-decoration-color: var(--theme-muted);
    text-underline-offset: 3px;
    cursor: help;
    border-radius: 3px;
  }
  .term:hover,
  .term.open {
    text-decoration-color: currentColor;
  }
  .term:focus-visible {
    outline: 2px solid var(--theme-focus);
    outline-offset: 1px;
  }
  .term-tip {
    position: fixed;
    inset: auto;
    z-index: 60;
    display: grid;
    gap: 4px;
    width: max-content;
    max-width: min(320px, calc(100vw - 16px));
    margin: 0;
    padding: 10px 12px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    box-shadow: 0 12px 35px var(--theme-shadow);
    color: var(--theme-text);
    font-size: 13px;
    font-weight: 400;
    line-height: 1.45;
    text-align: left;
    text-transform: none;
    letter-spacing: normal;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .term-tip strong {
    font-weight: 600;
  }
  .term-tip a {
    justify-self: start;
    color: var(--theme-primary);
    font-weight: 500;
  }
</style>
