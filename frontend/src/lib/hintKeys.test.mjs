import test from "node:test";
import assert from "node:assert/strict";
import { ruleKey } from "./hintKeys.ts";

test("names rules in lower case with hyphens", () => {
  assert.equal(ruleKey("BR-DE-15"), "br-de-15");
  assert.equal(ruleKey("APP-CORRECTION-IN-APP"), "app-correction-in-app");
  assert.equal(ruleKey("PEPPOL-EN16931-R001"), "peppol-en16931-r001");
  assert.equal(ruleKey("EXT-"), "ext");
  assert.equal(ruleKey("  "), "");
});

test("keeps a rule name short", () => {
  const key = ruleKey("X".repeat(40) + "-" + "Y".repeat(40));
  assert.ok(key.length <= 60 && !key.endsWith("-"), key);
});
