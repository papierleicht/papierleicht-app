import test from "node:test";
import assert from "node:assert/strict";
import {
  applyMailPreset,
  fileSizeLabel,
  mailDomain,
  portForSecurity,
  providerEntries,
  recipientList,
  unknownPlaceholders,
  validMailAddress,
} from "./mail.ts";

const account = {
  preset: "",
  host: "smtp.eigener-server.de",
  port: 2525,
  security: "starttls",
  username: "me@example.de",
  fromName: "Muster GmbH",
  fromAddress: "me@example.de",
  replyTo: "",
  bccSelf: true,
};
const presets = [
  { id: "strato", label: "Strato", host: "smtp.strato.de", port: 465, security: "tls", hint: "" },
];

test("presets fill server settings and keep sender data", () => {
  const applied = applyMailPreset(account, presets, "strato");
  assert.deepEqual(
    [applied.preset, applied.host, applied.port, applied.security],
    ["strato", "smtp.strato.de", 465, "tls"],
  );
  assert.equal(applied.fromAddress, "me@example.de");
  assert.equal(applied.bccSelf, true);
  const manual = applyMailPreset(applied, presets, "");
  assert.equal(manual.preset, "");
  assert.equal(manual.host, "smtp.strato.de");
});

test("security change only replaces default ports", () => {
  assert.equal(portForSecurity("tls", 587), 465);
  assert.equal(portForSecurity("starttls", 465), 587);
  assert.equal(portForSecurity("tls", 2525), 2525);
});

test("unknown placeholders are reported once", () => {
  const allowed = ["Rechnungsnummer", "Kunde"];
  assert.deepEqual(unknownPlaceholders("{Rechnungsnummer} { Kunde }", allowed), []);
  assert.deepEqual(unknownPlaceholders("{Nummer} und {Nummer} {Betrag}", allowed), [
    "{Nummer}",
    "{Betrag}",
  ]);
});

test("recipients and sizes are formatted for the preview", () => {
  assert.deepEqual(recipientList(" a@example.de; b@example.de, ,"), [
    "a@example.de",
    "b@example.de",
  ]);
  assert.equal(fileSizeLabel(512), "512 B");
  assert.equal(fileSizeLabel(2048), "2 KB");
  assert.equal(fileSizeLabel(1572864), "1,5 MB");
});

test("the setup reads addresses and lists providers with a way out", () => {
  assert.ok(validMailAddress(" info@muster.de "));
  for (const value of ["", "info", "info@muster", "a b@muster.de"])
    assert.equal(validMailAddress(value), false);
  assert.equal(mailDomain(" info@muster.de "), "muster.de");
  const entries = providerEntries([{ ...presets[0], label: "Strato / Webmail" }]);
  assert.deepEqual(
    entries.map(({ id, name, detail }) => [id, name, detail]),
    [
      ["strato", "Strato", "Webmail"],
      ["", "Anderer Anbieter", "Serverdaten selbst eintragen"],
    ],
  );
});
