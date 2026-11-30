import assert from "node:assert/strict";
import test from "node:test";
import { attributeIncomplete, cleanAttributes, withCleanAttributes } from "./lineAttributes.ts";

test("attributes need a name and a value", () => {
  assert.deepEqual(
    cleanAttributes([
      { name: " Seriennummer ", value: "SN-1\n" },
      { name: " ", value: "" },
      { name: "Farbe", value: "Blau\r\nGrün" },
    ]),
    {
      attributes: [
        { name: "Seriennummer", value: "SN-1" },
        { name: "Farbe", value: "Blau Grün" },
      ],
      incomplete: -1,
    },
  );
  assert.equal(
    cleanAttributes([
      { name: "", value: "" },
      { name: "Charge", value: " " },
    ]).incomplete,
    1,
  );
  assert.equal(cleanAttributes([{ name: "", value: "SN-1" }]).incomplete, 0);
  assert.equal(cleanAttributes(null).attributes.length, 0);
  assert.match(attributeIncomplete, /Namen und einen Wert/);
  const line = withCleanAttributes({ id: "a", attributes: [{ name: "", value: "" }] });
  assert.equal("attributes" in line, false);
});
