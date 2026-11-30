import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { accents, defaultLogoScale, designSummary, minLogoScale, printedLogo } from "./design.ts";

const source = (path) => readFileSync(new URL(`../../../core/${path}`, import.meta.url), "utf8");
const logo = { width: 900, height: 300 };

// The same numbers as core/service/design_test.go.
test("the logo prints as large as the renderer sets it", () => {
  const size = (design) => {
    const { width, height } = printedLogo(design, logo);
    return [width, height].map((value) => Number(value.toFixed(2)));
  };
  assert.deepEqual(size({}), [45.5, 15.17]);
  assert.deepEqual(size({ logoScale: 100 }), [70, 23.33]);
  assert.deepEqual(size({ hideSender: true }), [58.5, 19.5]);
  assert.deepEqual(size({ hideSender: true, logoScale: 30 }), [27, 9]);
  assert.deepEqual(size({ hideSender: true, logoScale: 900 }), [90, 30]);
});

test("a logo enlarged beyond its pixels is known as blurred", () => {
  const small = { width: 200, height: 60 };
  assert.ok(printedLogo({ hideSender: true, logoScale: 100 }, small).dpi < 150);
  assert.ok(printedLogo({ logoScale: 30 }, small).dpi >= 150);
});

test("the choices are the renderer's", () => {
  const colors = source("pdfinvoice/colors.go");
  for (const { id, color } of accents)
    assert.ok(id ? colors.includes(`"${id}": "${color}"`) : colors.includes(`Accent: "${color}"`));
  const model = source("model/model.go");
  assert.match(model, new RegExp(`MinLogoScale\\s+= ${minLogoScale}\\b`));
  assert.match(model, new RegExp(`DefaultLogoScale\\s+= ${defaultLogoScale}\\b`));
});

test("a design is named in a few words", () => {
  assert.equal(designSummary({}), "Klassisch, Grün");
  assert.equal(designSummary({ layout: "modern", accent: "navy" }), "Modern, Marine");
  assert.equal(designSummary({ layout: "plain", accent: "navy" }), "Schlicht");
});
