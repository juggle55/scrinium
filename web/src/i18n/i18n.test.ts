import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { addLanguage, language, locale, pickLanguage, say, setLanguage, t } from "./index.ts";

const read = (code: string) => JSON.parse(readFileSync(`locales/${code}.json`, "utf8"));
addLanguage("de", read("de"));

const available = [{ code: "de", name: "Deutsch" }, { code: "en", name: "English" }];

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
    ["fr", ["de"], "de de"], // the file is gone
  ] as const) {
    setLanguage(pickLanguage(chosen, preferred, available), preferred);
    assert.equal(`${language} ${locale}`, want, preferred.join());
    assert.equal(t.save, want.startsWith("de") ? "Speichern" : "Save");
    new Intl.DateTimeFormat(locale); // throws if it is malformed
  }
});

test("languages for a region or a script", () => {
  const more = ["pt-BR", "zh-Hant", "pt"].map((code) => ({ code, name: code }));
  assert.equal(pickLanguage("", ["pt-br"], more), "pt-BR");
  assert.equal(pickLanguage("", ["pt-PT"], more), "pt");
  assert.equal(pickLanguage("", ["zh-Hant-TW"], more), "zh-Hant");
  assert.equal(pickLanguage("", ["zh-CN"], more), "en");
  addLanguage("pt-BR", { meta: { name: "x" } });
  setLanguage("pt-BR", ["de-DE"]);
  assert.equal(locale, "pt-BR");
  addLanguage("zh-Hant", { meta: { name: "x" } });
  setLanguage("zh-Hant", ["zh-Hant-TW"]);
  assert.equal(locale, "zh-Hant-TW");
  setLanguage("en", []);
});

test("what a language lacks or has wrong is in English", () => {
  addLanguage("xx", {
    meta: { name: "X" },
    save: "S'ave",
    login: { wait: "{seconds}!", failed: "{raison}", wrong: 5, logIn: "{" },
    list: "no object",
    server: { inTo: "A:", notAnAddress: "{inputs}", unknown: "?" },
  });
  setLanguage("xx", []);
  assert.equal(t.save, "S'ave");
  assert.equal(t.cancel, "Cancel");
  assert.equal(t.login.wait({ seconds: 3 }), "3!");
  assert.equal(t.login.failed({ reason: "Why" }), "Login failed: Why");
  assert.equal(t.login.wrong, "Wrong user name or password.");
  assert.equal(t.login.logIn, "Log in");
  assert.equal(t.list.selected({ n: 2 }), "2 selected");
  assert.equal(say([{ code: "inTo", text: "To:" }, { code: "notAnAddress", values: { input: "a" }, text: "No." }, { code: "unknown", text: "New." }]), "A: No. New.");
  addLanguage("yy", undefined);
  setLanguage("yy", []);
  assert.equal(t.save, "Save");
  setLanguage("en", []);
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
  assert.equal(say([{ text: "Old." }, { code: "toString", text: "New." }, { code: "notAnAddress", text: "Other values." }]), "Old. New. Other values.");
  setLanguage("en", []);
});
