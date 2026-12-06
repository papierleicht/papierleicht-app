import test from "node:test";
import assert from "node:assert/strict";
import {
  missingText,
  monthBounds,
  monthLabel,
  periodLabel,
  previousMonth,
} from "./bankStatements.ts";

test("statement periods: whole months by name, others by their days", () => {
  assert.equal(monthLabel("2026-10"), "Oktober 2026");
  assert.deepEqual(monthBounds("2028-02"), ["2028-02-01", "2028-02-29"]);
  assert.deepEqual(monthBounds("2026-12"), ["2026-12-01", "2026-12-31"]);
  assert.equal(periodLabel("2026-10-01", "2026-10-31"), "Oktober 2026");
  assert.equal(periodLabel("2026-10-01", "2026-10-15"), "01.10.2026 – 15.10.2026");
  assert.equal(periodLabel("2026-07-01", "2026-09-30"), "01.07.2026 – 30.09.2026");
});

test("the month before crosses the year", () => {
  assert.equal(previousMonth(new Date(2027, 0, 15)), "2026-12");
  assert.equal(previousMonth(new Date(2026, 9, 31)), "2026-09");
});

test("missing months are named, long lists shortened", () => {
  assert.equal(
    missingText(["2026-10"]),
    "Für Oktober 2026 fehlt noch der Kontoauszug. Dort gibt es Umsätze, die kein abgelegter Auszug abdeckt.",
  );
  assert.equal(
    missingText(["2026-10", "2026-09"]),
    "Für Oktober 2026 und September 2026 fehlen noch die Kontoauszüge. Dort gibt es Umsätze, die kein abgelegter Auszug abdeckt.",
  );
  assert.equal(
    missingText(["2026-10", "2026-09", "2026-08", "2026-07", "2026-06"]),
    "Für Oktober 2026, September 2026, August 2026 und 2 weitere Monate mit Umsätzen fehlt noch ein Kontoauszug.",
  );
});
