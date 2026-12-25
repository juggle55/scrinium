import test from "node:test";
import assert from "node:assert/strict";
import type { ConversationMessage, Message } from "./api.ts";
import { isIn, middle, peopleText, startAt, summarize, toEntries } from "./conversations.ts";

const message = (id: number, conversation?: number, members?: number[], mailboxId = 1): Message => ({
  id, mailboxId, accountId: 1, subject: `S${id}`, fromName: "Ada", fromAddr: "ada@x.test", receivedAt: "", seen: id % 2 === 0, flagged: false, hasAttachments: false, snippet: "",
  ...(conversation && { conversation: { id: conversation, count: 9, people: [], members: (members ?? []).map((m) => ({ id: m, seen: m % 2 === 0, flagged: m === 3 })) } }),
});
const show = (list: ReturnType<typeof toEntries>) => list.map((e) => `${e.id}:${e.members.map((m) => m.id)}`).join(" ");

test("a list has one entry per conversation", () => {
  const list = [message(9, 1, [9, 4, 3]), message(8, 2, [8]), message(9, 1, [9, 4, 3]), message(7, 1, [7], 2)];
  assert.equal(show(toEntries(list, true)), "9:9,4,3 8:8 7:7"); // the third is from an overlapping page
  assert.equal(show(toEntries([message(9), message(8)], false)), "9:9 8:8");
});

test("a search groups what it has found", () => {
  const list = [message(9, 1), message(8, 2), message(7, 1, [], 2), message(6, 1)];
  assert.equal(show(toEntries(list, true)), "9:9,7,6 8:8");
  assert.equal(show(toEntries(list, false)), "9:9 8:8 7:7 6:6");
});

test("an entry sums up its messages", () => {
  const entries = toEntries([message(9, 1, [9, 4, 3])], true);
  const [all] = summarize(entries, (m) => m);
  assert.equal(`${all.seen} ${all.flagged}`, "false true");
  const [left] = summarize(entries, (m) => m.filter((x) => x.id === 4));
  assert.equal(`${left.seen} ${left.flagged}`, "true false");
  assert.equal(summarize(entries, () => []).length, 0);
  assert.ok(isIn(3)(all) && !isIn(5)(all) && !isIn(undefined)(all));
});

test("people are shortened", () => {
  const people = (...names: string[]) => names.map((name) => ({ name, me: name === "" }));
  for (const [names, want] of [
    [["Ada Lovelace"], "Ada Lovelace"],
    [[""], "ich"],
    [["Ada Lovelace", ""], "Ada, ich"],
    [["Lovelace, Ada", "bob@x.test"], "Ada, bob"],
    [["Ada", "Bob", "Cy", ""], "Ada … Cy, ich"],
  ] as const) {
    assert.equal(peopleText(people(...names), "ich"), want);
  }
});

test("where a conversation begins", () => {
  const list = (...seen: boolean[]) => seen.map((s, i) => ({ id: i + 1, seen: s }) as ConversationMessage);
  assert.equal(startAt(list(true, false, true, false), 4), 2); // from a list
  assert.equal(startAt(list(true, false, true, false), 3), 3); // from a link
  assert.equal(startAt(list(true, true), 2), 2);
  assert.equal(startAt([], 2), 2);
  const long = list(...Array<boolean>(12).fill(true));
  assert.deepEqual([...middle(long, (id) => id === 5)], [2, 3, 4, 6, 7, 8, 9]);
  assert.equal(middle(list(true, true, true, true, true, true), () => false).size, 0);
});
