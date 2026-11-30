import { plainDecimal } from "./format.ts";

/** Parts of an amount in cents, for the bar and what it says. */
export interface Allocation {
  /** Settled before. */
  done: number;
  /** Settled by what is being entered. */
  now: number;
  /** Still open afterwards. */
  open: number;
  /** More than was open. */
  over: number;
  total: number;
}

const cents = (value: string | number) => Math.round(Number(value) * 100) || 0;

/** A typed amount in cents; 0 while it is none. */
export function typedCents(value: string): number {
  const amount = Number(plainDecimal(value));
  return Number.isFinite(amount) ? Math.max(0, Math.round(amount * 100)) : 0;
}

/** How an amount entered now changes what is open of an invoice. */
export function allocate(gross: string | number, remaining: string | number, now = 0): Allocation {
  const open = Math.max(0, cents(remaining));
  const total = Math.max(cents(gross), open);
  return {
    total,
    done: total - open,
    now: Math.min(now, open),
    open: Math.max(0, open - now),
    over: Math.max(0, now - open),
  };
}

/** What to enter first: as much as fits both the booking and the invoice. */
export function suggestedAmount(left: string | number, remaining: string | number): string {
  const amount = Math.min(Math.abs(cents(left)), Math.max(0, cents(remaining)));
  return (amount / 100).toFixed(2).replace(".", ",");
}
