import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { cleanPassword, domainOf, isNoAppPassword, presetBehind, presetOf, presets } from "./presets.ts";

const name = (i: number) => presets[i].name;

test("the provider of an address", () => {
  for (const [email, want] of Object.entries({
    "ann@gmail.com": "Gmail", " Ann@GoogleMail.com ": "Gmail", "ann@outlook.com": "Outlook.com / Microsoft 365", "ann@hotmail.co.uk": "Outlook.com / Microsoft 365", "ann@live.de": "Outlook.com / Microsoft 365",
    "ann@posteo.de": "Posteo", "ann@posteo.co.uk": "Posteo", "ann@mailbox.org": "mailbox.org", "ann@fastmail.com": "Fastmail", "ann@gmx.de": "GMX", "ann@web.de": "Web.de", "ann@me.com": "iCloud",
    // Not those, which only look like it, and what is not finished.
    "ann@gmx.com": "", "ann@notgmail.com": "", "ann@gmail.com.example": "", "ann@example.org": "", "gmail.com": "", "ann@gmail.c": "", "ann@": "", "": "",
  })) {
    assert.equal(name(presetOf(email)), want, email);
  }
});

test("the domain of an address, once it is there", () => {
  assert.deepEqual(["ann@Example.org", "ann@example.", "ann@example", "ann@example.o", "ann", "a@b@example.org"].map(domainOf), ["example.org", "", "", "", "", "example.org"]);
});

test("who runs the mail of a domain", () => {
  for (const [exchanger, want] of Object.entries({
    "aspmx.l.google.com": "Gmail", "smtp.google.com": "Gmail", "alt1.aspmx.l.googlemail.com": "Gmail", "firm-example.mail.protection.outlook.com": "Outlook.com / Microsoft 365", "firm-example.a-v1.mx.microsoft": "Outlook.com / Microsoft 365",
    "mx1.mailbox.org": "mailbox.org", "in1-smtp.messagingengine.com": "Fastmail", "mx01.mail.icloud.com": "iCloud", "mx01.posteo.de": "Posteo", "mx.example.org": "", "google.com.example": "", "notgoogle.com": "",
  })) {
    assert.equal(name(presetBehind({ exchangers: ["filter.example", exchanger] })), want, exchanger);
  }
  // Something else may receive the mail, and the domain names the server of a provider.
  assert.equal(name(presetBehind({ exchangers: [], imap: { host: "imap.fastmail.com", port: 993, security: "tls" } })), "Fastmail");
  assert.equal(name(presetBehind({ exchangers: [], imap: { host: "", port: 993, security: "tls" } })), "");
});

test("app passwords of Google", () => {
  const gmail = "imap.gmail.com";
  assert.equal(cleanPassword(gmail, "abcd efgh ijkl mnop"), "abcdefghijklmnop");
  assert.equal(cleanPassword(gmail, " abcd\u00a0efgh ijkl mnop "), "abcdefghijklmnop");
  // Everything else stays as it was entered.
  for (const [host, password] of [[gmail, "correct horse battery"], [gmail, " x "], ["imap.example.org", "abcd efgh ijkl mnop"]]) {
    assert.equal(cleanPassword(host, password), password);
  }
  assert.deepEqual(["abcd efgh ijkl mnop", "abcdefghijklmnop", ""].map((p) => isNoAppPassword(gmail, p)), [false, false, false]);
  assert.deepEqual(["Secret123", "abcdefghijklmno", "abcdefghijklmnop1"].map((p) => isNoAppPassword(gmail, p)), [true, true, true]);
  assert.equal(isNoAppPassword("imap.example.org", "Secret123"), false);
});

test("the steps lead to pages with encryption, and none names a language", () => {
  const links = presets.flatMap((p) => [...(p.steps ?? []), ...(p.signInSteps ?? [])]).flatMap((s) => s.link?.to ?? []);
  assert.ok(links.length >= 7);
  assert.deepEqual(links.filter((to) => !to.startsWith("https://") || /\/(en|de)(-[a-z]{2})?\//i.test(to)), []);
  const { steps, stepLinks } = JSON.parse(readFileSync(new URL("../locales/en.json", import.meta.url), "utf8")).account;
  const used = presets.flatMap((p) => [...(p.steps ?? []), ...(p.signInSteps ?? [])]);
  assert.deepEqual(new Set(used.map((s) => s.text)), new Set(Object.keys(steps)));
  assert.deepEqual(new Set(used.flatMap((s) => s.link?.label ?? [])), new Set(Object.keys(stepLinks)));
});
