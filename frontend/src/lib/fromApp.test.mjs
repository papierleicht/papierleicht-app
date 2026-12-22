import test from "node:test";
import assert from "node:assert/strict";
import { fromApp } from "./fromApp.ts";

test("marks a website link with the place in the app", () => {
  assert.equal(
    fromApp("https://papierleicht.de/lexikon/skonto", "begriff", "skonto"),
    "https://papierleicht.de/lexikon/skonto?utm_source=app&utm_medium=begriff&utm_content=skonto",
  );
  assert.equal(
    fromApp("https://papierleicht.de", "menue"),
    "https://papierleicht.de/?utm_source=app&utm_medium=menue",
  );
});

test("keeps the plan of a booking link and names it", () => {
  assert.equal(
    fromApp("https://papierleicht.de/konto/wechsel?tarif=backup", "konto"),
    "https://papierleicht.de/konto/wechsel?tarif=backup&utm_source=app&utm_medium=konto&utm_content=backup",
  );
});

test("keeps the anchor after the marks", () => {
  assert.equal(
    fromApp("https://papierleicht.de/#preise", "plus-hinweis", "bank"),
    "https://papierleicht.de/?utm_source=app&utm_medium=plus-hinweis&utm_content=bank#preise",
  );
});

test("leaves other addresses alone", () => {
  for (const url of [
    "mailto:kontakt@papierleicht.de",
    "https://www.elster.de/eportal",
    "https://papierleicht.de.example.com/konto",
    "http://papierleicht.de/konto",
    "https://lizenz.papierleicht.de/konto",
  ]) {
    assert.equal(fromApp(url, "konto"), url);
  }
});
