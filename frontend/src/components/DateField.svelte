<script lang="ts">
  import { untrack } from "svelte";
  import CalendarIcon from "@lucide/svelte/icons/calendar";
  import { localToday } from "../lib/format";
  import { completeDateInput, parseDateInput, shiftDate, showDateInput } from "../lib/dateInput";

  // A date as text: typing and pasting works alike on every system. The
  // system's own calendar is only offered by the button.
  let {
    value = $bindable(""),
    required = false,
    disabled = false,
    min = "",
    max = "",
    shortcuts = [],
    oninput = () => {},
    onchange = () => {},
    ...rest
  }: {
    /** YYYY-MM-DD, or "" while there is no valid date. */
    value?: string;
    required?: boolean;
    disabled?: boolean;
    min?: string;
    max?: string;
    /** Dates offered below the field, e.g. "Heute". */
    shortcuts?: { label: string; value: string }[];
    oninput?: () => void;
    onchange?: () => void;
    [name: string]: unknown;
  } = $props();

  let input = $state<HTMLInputElement>();
  let native = $state<HTMLInputElement>();
  // The text while the user types; null shows the value.
  let typed = $state<string | null>(null);
  const text = $derived(typed ?? showDateInput(value));
  const picker =
    typeof HTMLInputElement !== "undefined" && "showPicker" in HTMLInputElement.prototype;

  const problem = $derived.by(() => {
    if (typed !== null && typed.trim() && !parseDateInput(typed, localToday()))
      return "Gib das Datum als TT.MM.JJJJ ein, zum Beispiel 29.11.2026.";
    if (value && min && value < min)
      return `Das Datum darf nicht vor dem ${showDateInput(min)} liegen.`;
    if (value && max && value > max)
      return `Das Datum darf nicht nach dem ${showDateInput(max)} liegen.`;
    return "";
  });
  $effect(() => input?.setCustomValidity(problem));

  // A date set from outside, e.g. read from a PDF, replaces unfinished typing.
  let own = untrack(() => value);
  $effect(() => {
    if (value === own) return;
    own = value;
    typed = null;
  });

  function set(next: string) {
    if (next === value) return;
    own = next;
    value = next;
    oninput();
  }
  function type(next: string) {
    typed = next;
    if (!next.trim()) set("");
    else if (completeDateInput(next)) set(parseDateInput(next, localToday()));
  }
  /** Leaving the field reads short forms such as 29.11. and tidies the text. */
  function settle() {
    if (typed !== null) {
      const parsed = parseDateInput(typed, localToday());
      if (!typed.trim() || parsed) {
        set(parsed);
        typed = null;
        // The same date in another spelling changes nothing above.
        if (input) input.value = showDateInput(parsed);
      } else set("");
    }
    // Enter submits the form right away: what is wrong must be known by then.
    input?.setCustomValidity(problem);
    onchange();
  }
  function choose(next: string) {
    typed = null;
    set(next);
    // As if typed: settle() and whoever watches the form for changes hear it.
    input?.dispatchEvent(new Event("change", { bubbles: true }));
  }
  function key(event: KeyboardEvent) {
    if ((event.key === "ArrowUp" || event.key === "ArrowDown") && value) {
      event.preventDefault();
      typed = null;
      set(shiftDate(value, event.key === "ArrowUp" ? 1 : -1));
    } else if (event.key === "Enter") settle();
  }
  function open() {
    try {
      native?.showPicker();
    } catch {
      input?.focus();
    }
  }
</script>

<span class="date-field">
  <span class="date-box">
    <input
      {...rest}
      bind:this={input}
      type="text"
      inputmode="numeric"
      autocomplete="off"
      spellcheck="false"
      placeholder="TT.MM.JJJJ"
      maxlength="25"
      value={text}
      {required}
      {disabled}
      aria-invalid={!!problem}
      oninput={(event) => type(event.currentTarget.value)}
      onchange={settle}
      onkeydown={key}
    />
    {#if picker}<button
        type="button"
        class="date-open"
        title="Kalender öffnen"
        aria-label="Kalender öffnen"
        tabindex="-1"
        {disabled}
        onclick={open}
      >
        <CalendarIcon size={16} aria-hidden="true" />
      </button><input
        bind:this={native}
        class="date-native"
        type="date"
        tabindex="-1"
        aria-hidden="true"
        {min}
        {max}
        {disabled}
        {value}
        onchange={(event) => choose(event.currentTarget.value)}
      />{/if}
  </span>
  {#if shortcuts.length && !disabled}<span class="date-shortcuts">
      <!-- A chosen one keeps its place: nothing below may move under the pointer. -->
      {#each shortcuts.filter((s) => s.value) as s (s.label)}<button
          type="button"
          class="text"
          class:chosen={s.value === value}
          onclick={() => choose(s.value)}
        >
          {s.label}
        </button>{/each}
    </span>{/if}
</span>

<style>
  .date-field {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 4px;
    min-width: 0;
  }
  .date-box {
    position: relative;
    display: block;
    min-width: 0;
  }
  .date-box input {
    width: 100%;
    min-width: 0;
    padding-right: 36px;
  }
  .date-open {
    position: absolute;
    inset: 0 2px 0 auto;
    display: grid;
    place-items: center;
    width: 32px;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: var(--theme-muted);
    cursor: pointer;
  }
  .date-open:disabled {
    cursor: default;
    opacity: 0.5;
  }
  /* Anchors the system calendar; never seen or focused itself. */
  .date-box .date-native {
    position: absolute;
    right: 0;
    bottom: 0;
    width: 1px;
    height: 1px;
    padding: 0;
    border: 0;
    opacity: 0;
    pointer-events: none;
  }
  .date-shortcuts {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    min-height: 17px;
  }
  .date-shortcuts .chosen {
    visibility: hidden;
  }
  .date-shortcuts button {
    padding: 0;
    min-height: 0;
    height: auto;
    font-size: 12px;
    font-weight: 500;
  }
</style>
