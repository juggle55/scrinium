import assert from "node:assert/strict";
import test from "node:test";
import type { Mailbox, Rule } from "./apiTypes.ts";
import { describe, moveBy, newRule, put, replyText, ruleFor, stateOf } from "./rules.ts";

const rule = (text: string, change: Partial<Rule> = {}): Rule => ({ ...newRule({ field: "subject", match: "contains", text }), ...change });
const [a, b, c] = ["a", "b", "c"].map((text) => rule(text));
const names = (rules: Rule[]) => rules.map((r) => r.if[0].text).join("");

test("a rule in words", () => {
  const boxes = [
    { id: 1, accountId: 1, name: "INBOX/Travel", delimiter: "/", role: "", unread: 0 },
    { id: 2, accountId: 1, name: "Archive.2026", delimiter: ".", role: "archive", unread: 0 },
  ] satisfies Mailbox[];
  const then = { trash: false, read: true, star: false, stop: true };
  assert.deepEqual(describe(rule("bill", { then: { ...then, folder: "INBOX/Travel" } }), boxes), { when: "Subject contains “bill”", does: "Move to “Travel” · Mark as read" });
  assert.equal(describe(rule("bill", { then: { ...then, folder: "Archive.2026" } }), boxes).does, "Move to “Archive” · Mark as read");
  assert.equal(describe(rule("bill", { then: { ...then, folder: "Gone" } }), boxes).does, "Move to “Gone” · Mark as read");
  // One that does nothing else keeps the mail from the rules after it.
  assert.equal(describe(rule("bill"), boxes).does, "Leave in the inbox");
  const several = rule("x", { if: [{ field: "sender", match: "is", text: "a@b.example" }, { field: "larger", size: 5 * 1024 }, { field: "attachment" }], then: { ...then, read: false, trash: true, stop: false } });
  assert.deepEqual(describe(several, boxes), { when: "Sender is “a@b.example”, Size over 5 MB, and Any attachment", does: "Move to the trash · Later rules count, too" });
  assert.equal(describe({ ...several, any: true }, boxes).when, "Sender is “a@b.example”, Size over 5 MB, or Any attachment");
});

test("a rule for a message is about its list, or its sender", () => {
  const from = [{ name: "Ada", addr: "ada@example.org" }];
  assert.deepEqual(ruleFor({ listId: "news.example.org", from })!.if, [{ field: "list", match: "is", text: "news.example.org" }]);
  assert.deepEqual(ruleFor({ from })!.if, [{ field: "sender", match: "is", text: "ada@example.org" }]);
  assert.equal(ruleFor({ from: [] }), undefined);
  assert.equal(ruleFor({ from: [{ addr: "" }] }), undefined);
});

test("rules are found by what they say", () => {
  assert.equal(names(put([a, b, c], b, rule("x"))), "axc");
  assert.equal(names(put([a, b, c], b)), "ac");
  assert.equal(names(put([a, c], undefined, b)), "acb");
  assert.equal(names(put([a, c], b, rule("x"))), "acx"); // gone meanwhile
  assert.equal(names(put([a, c], b)), "ac");
  assert.equal(names(moveBy([a, b, c], c, -1)), "acb");
  assert.equal(names(moveBy([a, b, c], a, 1)), "bac");
  for (const [r, by] of [[a, -1], [c, 1], [rule("x"), 1]] as const) {
    assert.equal(names(moveBy([a, b, c], r, by)), "abc");
  }
});

test("when a reply goes out", () => {
  const now = Date.parse("2026-12-24T09:00:00Z");
  const [before, after] = ["2026-12-20T09:00:00Z", "2027-01-06T09:00:00Z"];
  assert.equal(stateOf(undefined, now), "off");
  assert.equal(stateOf({ on: false, until: after }, now), "off");
  assert.equal(stateOf({}, now), "on");
  assert.equal(stateOf({ on: true, from: before, until: after }, now), "on");
  assert.equal(stateOf({ from: after }, now), "planned");
  assert.equal(stateOf({ from: before, until: new Date(now).toISOString() }, now), "over");
  assert.equal(replyText({}, now), "Switched on, without an end");
  assert.match(replyText({ until: after }, now), /^Switched on until .*Jan/);
  assert.match(replyText({ from: after }, now), /^Begins .*Jan/);
  assert.match(replyText({ until: before }, now), /^Has ended .*Dec/);
});

test("a rule names its tag, or the keyword if there is none any more", () => {
  const rule = { ...newRule(), then: { trash: false, read: false, star: false, tag: "tax", stop: true } };
  assert.match(describe(rule, [], [{ keyword: "tax", name: "Taxes" }]).does, /Taxes/);
  assert.match(describe(rule, []).does, /tax/);
});
