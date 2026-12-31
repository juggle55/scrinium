import assert from "node:assert/strict";
import test from "node:test";
import { filterFor, haveTag, shownTags } from "./tagRules.ts";

test("tags show in the order of the user, and keywords without one do not", () => {
  const tags = [{ keyword: "work" }, { keyword: "tax" }, { keyword: "$label1" }];
  assert.deepEqual(shownTags(["$label1", "holiday", "work"], tags).map((x) => x.keyword), ["work", "$label1"]);
  assert.deepEqual(shownTags(undefined, tags), []);
});

test("a search for a tag", () => {
  assert.deepEqual(["Tax", "To do", 'The "big" one'].map(filterFor), ['tag:"Tax"', 'tag:"To do"', 'tag:"The"']);
});

test("whether messages have a tag", () => {
  const with_ = (...keywords: string[]) => ({ keywords });
  assert.deepEqual([haveTag([with_("a"), with_("a", "b")], "a"), haveTag([with_("a"), {}], "a"), haveTag([{}], "a")], ["all", "some", "none"]);
});
