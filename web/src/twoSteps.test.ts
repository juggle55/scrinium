import assert from "node:assert/strict";
import test from "node:test";
import { appLink, asFile, inGroups } from "./twoSteps.ts";

test("an app reads who the key is for", () => {
  const link = appLink("robin@example.org", "ABCD2345");
  assert.equal(link, "otpauth://totp/Scrinium:robin@example.org?secret=ABCD2345&issuer=Scrinium");
  // The longest name fits into a code.
  assert.ok(appLink("a".repeat(64), "A".repeat(32)).length <= 213);
});

test("a key in groups, and codes in a file", () => {
  assert.equal(inGroups("ABCDEFGHIJ"), "ABCD EFGH IJ");
  assert.equal(decodeURIComponent(asFile("Für Robin", ["AAAA-BBBB", "CCCC-DDDD"]).split(",")[1]), "Für Robin\n\nAAAA-BBBB\nCCCC-DDDD\n");
});
