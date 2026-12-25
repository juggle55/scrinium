import assert from "node:assert/strict";
import test from "node:test";
import type { Contact, ContactEntry } from "../apiTypes.ts";
import { addressLines, asWord, filterContacts, findByAddress, initials, mailAddresses, phoneLink, searchable, sortContacts, splitName, websiteLink } from "./contacts.ts";

let id = 0;
const contact = (firstName: string, lastName: string, rest: Partial<Contact> = {}): Contact => ({
  id: ++id, addressBookId: 1, name: `${firstName} ${lastName}`.trim(), firstName, lastName, nickname: "", organization: "", emails: [], phones: [], hasPhoto: false, ...rest,
});
const names = (list: Contact[]) => list.map((c) => c.name).join("; ");

test("sorts as the language does", () => {
  const list = [contact("Zoë", "Öz"), contact("Ada", "Zimmer"), contact("Émile", "Ost"), contact("Bo", "Paul"), contact("", "", { name: "Orga 10" }), contact("", "", { name: "Orga 9" })];
  assert.equal(names(sortContacts(list, "last", "de")), "Orga 9; Orga 10; Émile Ost; Zoë Öz; Bo Paul; Ada Zimmer");
  assert.equal(names(sortContacts(list, "first", "de")), "Ada Zimmer; Bo Paul; Émile Ost; Orga 9; Orga 10; Zoë Öz");
  assert.equal(names(sortContacts([contact("a", "Z"), contact("b", "Ö")], "last", "sv")), "a Z; b Ö");
});

test("filters by words and phone numbers", () => {
  const list = [
    contact("Zoë", "Groß", { emails: ["zoe@example.org"], phones: ["+49 (170) 12-34"], organization: "Boot & Co" }),
    contact("Ada", "Boot", { nickname: "Adi", phones: ["0431 99"] }),
  ].map(searchable);
  for (const [query, want] of [
    ["", "Zoë Groß; Ada Boot"], ["zoe gross", "Zoë Groß"], ["BOOT", "Zoë Groß; Ada Boot"], ["boot adi", "Ada Boot"], ["example.org", "Zoë Groß"],
    ["0170 1", "Zoë Groß"], ["170-123", "Zoë Groß"], ["+49170", "Zoë Groß"], ["0431", "Ada Boot"], ["99", "Ada Boot"], ["qq", ""], ["0", "Zoë Groß; Ada Boot"],
  ]) {
    assert.equal(names(filterContacts(list, query)), want, query);
  }
});

test("addresses to write to and to search for", () => {
  const emails = (...values: string[]): { emails: ContactEntry[] } => ({ emails: values.map((value) => ({ id: "", kind: "", label: "", preferred: false, value })) });
  assert.deepEqual(mailAddresses(emails("a@", "Ann <ann@x.test>", "@x.test", "no address", "ann@x.test", "-b@y.test")), ["ann@x.test", "-b@y.test"]);
  assert.deepEqual([asWord("ann@x.test"), asWord("-b@y.test")], ["ann@x.test", '"-b@y.test"']);
});

test("small things", () => {
  assert.equal(initials(contact("ada", "östlich")), "AÖ");
  assert.equal(initials(contact("", "", { name: "(Firma) 3 x" })), "F3");
  assert.equal(initials(contact("", "", { name: "🧀" })), "?");
  for (const [url, ok] of [["https://a.example/?x", true], ["HTTP://a", true], ["javascript:alert(1)", false], ["https:x", false], ["a.example", false], [" https://a", false], ["ftp://a", false]] as const) {
    assert.equal(!!websiteLink(url), ok, url);
  }
  assert.equal(phoneLink("+49 (170) 1-2"), "tel:+4917012");
  assert.equal(phoneLink("call me"), undefined);
  assert.equal(addressLines({ street: "Weg 1\nHof", code: "1", city: "Kiel", region: "", country: "DE" }), "Weg 1\nHof\n1 Kiel\nDE");
  assert.deepEqual(splitName("Muster, Ada"), { firstName: "Ada", lastName: "Muster" });
  assert.deepEqual(splitName(' "Ada Maria Muster" '), { firstName: "Ada Maria", lastName: "Muster" });
  assert.deepEqual(splitName("Ada"), { firstName: "Ada", lastName: "" });
  assert.equal(findByAddress([contact("Ada", "", { emails: ["A@b.example"] })], "a@B.example")?.name, "Ada");
});
