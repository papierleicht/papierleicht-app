import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { glossaryTerm, glossaryTerms, lexiconUrl, tipPosition } from "./glossary.ts";

test("every term has a unique id, a name and a short explanation of one or two sentences", () => {
  const ids = new Set();
  for (const t of glossaryTerms) {
    assert.match(t.id, /^[a-z0-9]+(-[a-z0-9]+)*$/, t.id);
    assert.ok(!ids.has(t.id), `${t.id} twice`);
    ids.add(t.id);
    assert.ok(t.term.trim(), t.id);
    assert.ok(t.short.length <= 140, `${t.id} is ${t.short.length} characters`);
    assert.match(t.short, /\.$/, t.id);
  }
});

test("a short explanation names no paragraph and no Kennzahl", () => {
  for (const t of glossaryTerms) {
    assert.doesNotMatch(t.short, /§|Abs\.|UStAE|\bKz\b|Kennzahl/, t.id);
  }
});

test("the lexicon link points to the page of the term", () => {
  assert.equal(lexiconUrl("vorsteuer"), "https://papierleicht.de/lexikon/vorsteuer");
  assert.equal(glossaryTerm("vorsteuer")?.term, "Vorsteuer");
  assert.equal(glossaryTerm("gibt-es-nicht"), undefined);
});

test("every <Term id> in the app names a term of the glossary", () => {
  const root = new URL("..", import.meta.url).pathname;
  const files = [];
  const walk = (dir) => {
    for (const name of readdirSync(dir)) {
      const path = join(dir, name);
      if (statSync(path).isDirectory()) walk(path);
      else if (name.endsWith(".svelte")) files.push(path);
    }
  };
  walk(root);
  let used = 0;
  for (const file of files) {
    for (const [, id] of readFileSync(file, "utf8").matchAll(/<Term\s+id="([^"]+)"/g)) {
      used++;
      assert.ok(glossaryTerm(id), `${file}: unknown term ${id}`);
    }
  }
  assert.ok(used > 0);
});

test("the hover stays inside the window and moves above the word when there is no room below", () => {
  const view = { width: 900, height: 700 };
  const tip = { width: 300, height: 80 };
  assert.deepEqual(tipPosition({ left: 100, top: 200, bottom: 220 }, tip, view), {
    left: 100,
    top: 226,
  });
  assert.deepEqual(tipPosition({ left: 800, top: 200, bottom: 220 }, tip, view), {
    left: 592,
    top: 226,
  });
  assert.deepEqual(tipPosition({ left: 100, top: 650, bottom: 670 }, tip, view), {
    left: 100,
    top: 564,
  });
  assert.deepEqual(
    tipPosition({ left: -20, top: 40, bottom: 60 }, tip, { width: 900, height: 120 }),
    {
      left: 8,
      top: 66,
    },
  );
});

test("every tax case with a term of its own points to a glossary entry", async () => {
  const { taxCaseTerm } = await import("./glossary.ts");
  for (const id of [
    "small-business",
    "reverse-charge",
    "intra-community",
    "zero-rated",
    "export",
    "exempt",
    "out-of-scope",
    "margin-goods",
    "margin-art",
    "margin-collectibles",
  ]) {
    assert.ok(glossaryTerm(taxCaseTerm(id)), id);
  }
  assert.equal(taxCaseTerm("standard"), undefined);
  assert.equal(taxCaseTerm(undefined), undefined);
});
