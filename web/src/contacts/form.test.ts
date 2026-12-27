import assert from "node:assert/strict";
import test from "node:test";
import type { ContactDetails } from "../apiTypes.ts";
import { applied, changes, isDirty, newAddress, newEntry, newValues, toBirthday, toNewContact, toValues } from "./form.ts";

const ada: ContactDetails = {
  id: 1, addressBookId: 2, etag: '"1"', hasPhoto: false, name: "Ada", firstName: "Ada", lastName: "", middleName: "", prefix: "", suffix: "",
  nickname: "", organization: "", department: "", title: "", birthday: "--12-10", note: "x",
  emails: [{ id: "a", value: "a@b", kind: "work", label: "", preferred: true }, { id: "b", value: "c@d", kind: "", label: "Boot", preferred: false }],
  phones: [], websites: [],
  addresses: [{ id: "c", street: "Weg 1", city: "Kiel", region: "", code: "", country: "", kind: "home", label: "", preferred: false }],
};

test("sends only what differs", () => {
  const before = toValues(ada);
  assert.deepEqual(changes(before, toValues(ada)), {});
  assert.deepEqual(changes(before, { ...before, note: " x ", phones: [newEntry("mobile", " ")], addresses: [...before.addresses, newAddress()] }), {});
  const [first, second] = before.emails;
  assert.deepEqual(changes(before, { ...before, firstName: "Bo", birthYear: "1990", addressBookId: 3, emails: [{ ...first, value: "new@b" }, newEntry("home", "e@f")] }), {
    firstName: "Bo", birthday: "1990-12-10", addressBookId: 3,
    emails: [
      { id: "a", value: "new@b", kind: "work", label: "", remove: false },
      { id: "b", value: "c@d", kind: "", label: "Boot", remove: true },
      { id: "", value: "e@f", kind: "home", label: "", remove: false },
    ],
  });
  assert.deepEqual(changes(before, { ...before, emails: [first, { ...second, kind: "work", label: "" }], addresses: [{ ...before.addresses[0], city: "Bonn" }] }), {
    emails: [{ id: "b", value: "c@d", kind: "work", label: "", remove: false }],
    addresses: [{ id: "c", street: "Weg 1", city: "Bonn", region: "", code: "", country: "", kind: "home", label: "", remove: false }],
  });
  assert.ok(isDirty(before, { ...before, emails: [first] }));
});

test("a photo is only sent if there is another one, or none any more", () => {
  const before = toValues({ ...ada, hasPhoto: true });
  assert.deepEqual(changes(before, { ...before, photo: "/9j/" }), { photo: "/9j/" });
  assert.deepEqual(changes(before, { ...before, photo: "" }), { photo: "" });
  assert.equal(toNewContact({ ...newValues(2), photo: "/9j/" }).photo, "/9j/");
  assert.equal("photo" in toNewContact(newValues(2)), false);
});

test("birthdays", () => {
  assert.equal(toBirthday({ birthDay: "", birthMonth: "", birthYear: "" }), "");
  assert.equal(toBirthday({ birthDay: "1", birthMonth: "2", birthYear: "" }), "--02-01");
  assert.equal(toBirthday(toValues({ ...ada, birthday: "1990-02-03" })), "1990-02-03");
  assert.equal(toBirthday(toValues(ada)), "--12-10");
});

test("new contacts", () => {
  assert.ok(!isDirty(newValues(2), newValues(2)));
  assert.deepEqual(toNewContact(newValues(2, { firstName: "Bo", email: "b@c" })), {
    addressBookId: 2, firstName: "Bo", emails: [{ id: "", value: "b@c", kind: "", label: "", remove: false }],
  });
  // Created again after it was deleted elsewhere.
  const again = toNewContact(toValues(ada));
  assert.deepEqual(again.emails?.map((e) => [e.id, e.value, e.label, e.remove]), [["", "a@b", "", false], ["", "c@d", "Boot", false]]);
  assert.equal(again.birthday, "--12-10");
  assert.equal(again.addresses?.length, 1);
});

test("both changes to a list", () => {
  const before = toValues(ada).emails;
  const [a, b] = before;
  const there = [b, { ...newEntry("", "new@there"), id: "n" }]; // a is gone there
  const show = (list: typeof before) => list.map((e) => e.value).join();
  assert.equal(show(applied(there, before, before)), "c@d,new@there");
  assert.equal(show(applied(there, before, [a])), "new@there");
  assert.equal(show(applied(there, before, [{ ...a, value: "changed" }, b, newEntry("", "mine")])), "c@d,new@there,changed,mine");
});
