import test from "node:test";
import assert from "node:assert/strict";
import { language, locale, say, setLanguage, t } from "./index.ts";
import { serverGerman } from "./server.de.ts";
import { serverEnglish } from "./serverEnglish.ts";

test("the language follows the setting, otherwise the browser", () => {
  for (const [chosen, preferred, want] of [
    ["", ["de-DE", "de", "en-US", "en"], "de de-DE"],
    ["", ["de"], "de de"],
    ["", ["fr-FR", "de-CH", "en"], "de de-FR"],
    ["", ["fr-FR"], "en en-FR"],
    ["", ["zh-Hant-TW"], "en en-TW"],
    ["", ["constructor"], "en en"],
    ["", [], "en en"],
    ["en", ["de-DE", "de", "en-US"], "en en-DE"],
    ["de", ["en-US", "en"], "de de-US"],
  ] as const) {
    setLanguage(chosen, preferred);
    assert.equal(`${language} ${locale}`, want, preferred.join());
    assert.equal(t.save, want.startsWith("de") ? "Speichern" : "Save");
    new Intl.DateTimeFormat(locale); // throws if it is malformed
  }
});

test("server texts have the same placeholders in German", () => {
  const placeholders = (text: string) => [...new Set(text.match(/\{\w+\}/g))].sort().join();
  for (const [code, english] of Object.entries(serverEnglish)) {
    assert.equal(placeholders(serverGerman[code as keyof typeof serverEnglish]), placeholders(english), code);
  }
});

test("what the server says", () => {
  const text = [
    { code: "inTo", text: "To:" },
    { code: "notAnAddress", values: { input: "$& {input}" }, text: '"$& {input}" is not an email address.' },
  ];
  setLanguage("en", []);
  assert.equal(say(text), 'To: "$& {input}" is not an email address.');
  assert.equal(say(undefined), "");
  setLanguage("de", []);
  assert.equal(say(text), "An: „$& {input}“ ist keine E-Mail-Adresse.");
  // From before there were codes, or from a newer server.
  assert.equal(say([{ text: "Old." }, { code: "toString", text: "New." }]), "Old. New.");
  setLanguage("en", []);
});
