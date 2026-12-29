import assert from "node:assert/strict";
import test from "node:test";
import type { Account, DAVSettings } from "../apiTypes.ts";
import { davLoginMoves, davOf, hasOf, mailLoginMoves, mailOf, same, type Settings } from "./accountSettings.ts";

const mail = { email: "a@x.test", username: "a", imapHost: "i", imapPort: 993, imapSecurity: "tls", smtpHost: "s", smtpPort: 465, smtpSecurity: "tls", saveSent: true, saveDrafts: true } as const;
const dav: DAVSettings = { builtin: false, address: "https://dav.x.test/", mailLogin: true, username: "a" };
const account = (change: Partial<Account> = {}): Account => ({
  id: 1, name: "A", color: "#123456", icon: "", enabled: true, readOnly: false, syncFoldersMinutes: 0, syncDavMinutes: 0,
  mail: { ...mail, hasPassword: true, authMethod: "password", needsSignIn: false, senders: [], authServer: "", hasRules: false },
  dav: { ...dav, hasPassword: true }, ...change,
});
const settings = (a: Account, change: Partial<Settings> = {}): Settings => ({ name: a.name, color: a.color, icon: a.icon, readOnly: a.readOnly, mail: mailOf(a) ?? null, dav: davOf(a) ?? null, ...change });

test("what an account has", () => {
  assert.deepEqual([account(), account({ dav: null }), account({ mail: null })].map(hasOf), ["both", "mail", "dav"]);
  assert.ok(same(mailOf(account())!, { ...mail, sieveHost: "" })); // what is as usual is left out
  assert.ok(!same(mail, { ...mail, imapPort: 143 }));
  assert.equal(mailOf(account({ mail: null })), undefined);
});

test("when a password is needed again", () => {
  const moves = (a: Account, change: Partial<Settings>) => [mailLoginMoves(settings(a, change), a), davLoginMoves(settings(a, change), a)].map(Number).join("");
  const both = account();
  const own = account({ dav: { ...dav, mailLogin: false, username: "b", hasPassword: true } });
  assert.equal(moves(both, { name: "B" }), "00");
  assert.equal(moves(both, { mail: { ...mail, imapHost: "other" } }), "10");
  assert.equal(moves(both, { dav: { ...dav, address: "dav.x.test/calendars" } }), "00"); // the same server
  assert.equal(moves(both, { dav: { ...dav, address: "http://dav.x.test/" } }), "10");
  assert.equal(moves(both, { dav: { ...dav, contactsAddress: "https://cards.x.test" } }), "10");
  assert.equal(moves(both, { dav: { ...dav, alsoTo: ["https://more.x.test"] } }), "10");
  assert.equal(moves(both, { dav: { ...dav, mailLogin: false } }), "01"); // a login of its own
  assert.equal(moves(own, { dav }), "10"); // the one of the mail goes there for the first time
  assert.equal(moves(account({ dav: null }), { dav }), "10");
  assert.equal(moves(own, { dav: { ...dav, mailLogin: false, username: "c" } }), "01");
  assert.equal(moves(both, { mail: null, dav: { ...dav, mailLogin: false } }), "00"); // it stays with the calendars
  const builtin = account({ mail: null, dav: { ...dav, builtin: true, address: "http://radicale:5232/", mailLogin: false, hasPassword: true } });
  assert.equal(moves(builtin, { dav: { ...davOf(builtin)!, address: "" } }), "00");
  assert.equal(moves(builtin, { dav: { ...davOf(builtin)!, username: "c" } }), "01");
});
