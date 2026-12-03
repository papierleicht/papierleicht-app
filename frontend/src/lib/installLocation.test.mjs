import assert from "node:assert/strict";
import test from "node:test";
import { installProblemText, installTargetName, offerMoveAtStart } from "./installLocation.ts";

test("names the programs folder on every system", () => {
  assert.equal(installTargetName("/Applications/E-Rechnung-Studio.app"), "Programme");
  assert.equal(installTargetName("/Users/a/Applications/E-Rechnung-Studio.app"), "Programme");
  assert.equal(
    installTargetName(
      "C:\\Users\\a\\AppData\\Local\\Programs\\E-Rechnung-Studio\\e-rechnung-studio.exe",
    ),
    "Programme",
  );
  assert.equal(installTargetName("/home/a/Apps/x.AppImage"), "Apps");
});

test("explains every problem", () => {
  for (const problem of ["translocated", "diskImage", "temporary", "readOnly", ""]) {
    assert.match(installProblemText(problem), /Update/);
  }
});

test("explains a loose copy without promising updates", () => {
  for (const problem of ["downloads", "desktop"]) {
    assert.match(installProblemText(problem), /Startmenü/);
  }
});

test("offers to move a loose copy until the user postpones it", () => {
  const store = new Map();
  globalThis.localStorage = {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, v),
  };
  const loose = { canUpdate: true, suggestMove: true, current: "C:\\Users\\a\\Downloads\\p.exe" };
  assert.equal(offerMoveAtStart({ canUpdate: false }), true);
  assert.equal(offerMoveAtStart({ canUpdate: true }), false);
  assert.equal(offerMoveAtStart(loose), true);
  store.set("papierleicht-move-app-later", loose.current);
  assert.equal(offerMoveAtStart(loose), false);
  assert.equal(offerMoveAtStart({ ...loose, current: "C:\\Users\\a\\Desktop\\p.exe" }), true);
  delete globalThis.localStorage;
});
