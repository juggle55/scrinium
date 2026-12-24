import assert from "node:assert/strict";
import test from "node:test";
import { addPeople, parsePerson, takePeople } from "./people.ts";

test("reads people", () => {
  for (const [text, name, addr] of [
    ["bob@x.test", "", "bob@x.test"],
    [" Bob Smith <bob@x.test> ", "Bob Smith", "bob@x.test"],
    ['"Müller, \\"Jo\\"" <j@x.test>', 'Müller, "Jo"', "j@x.test"],
    ["<a@x.test>", "", "a@x.test"],
  ]) {
    assert.deepEqual(parsePerson(text), { name, addr }, text);
  }
  for (const text of ["", "bob", "bob@", "@x.test", "a b@x.test", "Bob <bob>", "a@x.test b@x.test"]) {
    assert.equal(parsePerson(text), undefined, text);
  }
});

test("takes complete entries out of what is typed", () => {
  const take = (typed: string, all: boolean) => {
    const { people, rest } = takePeople(typed, all);
    return [people.map((p) => p.addr).join(" "), rest];
  };
  assert.deepEqual(take("a@x.test, b@x", false), ["a@x.test", "b@x"]);
  assert.deepEqual(take('"B, A" <a@x.test>, ', false), ["a@x.test", ""]);
  assert.deepEqual(take("a@x.test", false), ["", "a@x.test"]);
  assert.deepEqual(take("a@x.test; Bob <b@x.test>", true), ["a@x.test b@x.test", ""]);
  assert.deepEqual(take("a@x.test, nonsense, b@x.test", true), ["a@x.test b@x.test", "nonsense"]);
  assert.deepEqual(take("", true), ["", ""]);
});

test("nobody is there twice", () => {
  const list = addPeople([{ name: "A", addr: "a@x.test", optional: true }], [{ name: "", addr: "A@x.test" }, { name: "B", addr: "b@x.test" }]);
  assert.deepEqual(list, [{ name: "A", addr: "a@x.test", optional: true }, { name: "B", addr: "b@x.test", optional: false }]);
});
