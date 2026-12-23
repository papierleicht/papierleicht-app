import assert from "node:assert/strict";
import test from "node:test";
import {
  errorDetail,
  isModuleReadOnly,
  moduleReadOnlyMessage,
  serviceErrorMessage,
} from "./errors.ts";

test("actionable service errors remain visible", () => {
  for (const text of [
    "Gib eine Bezeichnung ein.",
    "Wähle dein Konto aus.",
    "Bitte gib eine Bezeichnung ein.",
    // Updates of the Linux packages (internal/app/system_package.go).
    "Das Update braucht dein Passwort. Versuche es noch einmal oder lade das Paket herunter und installiere es selbst.",
    "Dein System fragt hier nicht nach dem Passwort für Updates. Lade das Paket herunter und installiere es mit deiner Softwareverwaltung.",
    "Die Paketverwaltung hat das Update nicht installiert. Lade das Paket herunter und installiere es selbst.",
  ]) {
    const error = new Error(text);
    assert.equal(serviceErrorMessage(error, "fallback"), text);
    assert.equal(errorDetail(error), text);
  }
});

test("technical errors use a safe contextual fallback", () => {
  assert.equal(
    serviceErrorMessage(
      new Error("Die Datei konnte nicht gelesen werden: permission denied"),
      "Fehler",
    ),
    "Die Datei konnte nicht gelesen werden",
  );
  assert.equal(
    serviceErrorMessage(new Error("SQLITE_BUSY: database is locked"), "Speichern fehlgeschlagen."),
    "Speichern fehlgeschlagen.",
  );
  assert.equal(errorDetail("bridge disconnected"), "bridge disconnected");
});

test("the read-only refusal of a module is recognised by the message of the core", async () => {
  const { readFileSync } = await import("node:fs");
  const go = readFileSync(new URL("../../../core/service/modules.go", import.meta.url), "utf8");
  const match = /ErrModuleReadOnly = errors\.New\("([^"]+)"\)/.exec(go);
  assert.ok(match, "ErrModuleReadOnly not found in core/service/modules.go");
  assert.equal(moduleReadOnlyMessage, match[1]);
  assert.equal(isModuleReadOnly(new Error(match[1])), true);
  assert.equal(isModuleReadOnly(match[1]), true);
  assert.equal(isModuleReadOnly(new Error("Eine Aufgabe braucht einen Text.")), false);
  assert.equal(isModuleReadOnly(undefined), false);
  // The message stays visible like other actionable service errors.
  assert.equal(serviceErrorMessage(new Error(match[1]), "fallback"), match[1]);
});

test("the refusals for an advance invoice taken over reach the window as written", async () => {
  const { readFileSync } = await import("node:fs");
  const go = readFileSync(new URL("../../../core/store/payments.go", import.meta.url), "utf8");
  const texts = [...go.matchAll(/fmt\.Errorf\("(Die Anzahlungsrechnung %s [^"]+)"/g)].map(
    (match) => match[1],
  );
  assert.ok(texts.length >= 2);
  for (const text of texts) assert.equal(serviceErrorMessage(new Error(text), "fallback"), text);
});
