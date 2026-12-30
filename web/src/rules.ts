// What the rules of an account and its holiday reply say, in words.

import type { AutoReply, HolidayReply, Mailbox, Rule, RuleCondition, RulesContent, RulesPage, Tag } from "./apiTypes.ts";
import { folderLabel } from "./folders.ts";
import { fileSize, nameList, oneOf, pickedTime } from "./format.ts";
import { t } from "./i18n/index.ts";

/** Kilobytes on the mail server have 1024 bytes. */
export const megabyte = 1024;

const condition = ({ field, match = "contains", text = "", size = 0 }: RuleCondition) =>
  field === "attachment"
    ? t.rules.fields.attachment
    : field === "larger"
      ? t.rules.largerThan({ size: fileSize((size / megabyte) * 1e6) })
      : t.rules.described({ field: t.rules.fields[field], match: t.rules.matches[match], text });

/** What a folder is called. The server knows it by another name. */
export function nameOfFolder(name: string, mailboxes: Mailbox[]): string {
  const folder = mailboxes.find((b) => b.name === name);
  return folder ? folderLabel(folder) : name;
}

/** When a rule counts, and what it does. The folders are those of the account. */
export function describe({ any, if: conditions, then }: Rule, mailboxes: Mailbox[], tags: Pick<Tag, "keyword" | "name">[] = []): { when: string; does: string } {
  const does = [
    then.folder && t.rules.does.folder({ folder: nameOfFolder(then.folder, mailboxes) }),
    then.trash && t.rules.does.trash,
    then.read && t.rules.does.read,
    then.star && t.rules.does.star,
    then.tag && t.rules.does.tag({ name: tags.find((x) => x.keyword === then.tag)?.name ?? then.tag }),
  ].filter(Boolean);
  if (does.length === 0) {
    does.push(t.rules.does.stays);
  }
  // Most rules are the last one for a message.
  if (!then.stop) {
    does.push(t.rules.does.goesOn);
  }
  return { when: (any ? oneOf : nameList)(conditions.map(condition)), does: does.join(" · ") };
}

export const newRule = (first: RuleCondition = { field: "sender", match: "contains", text: "" }): Rule => ({
  off: false,
  any: false,
  if: [first],
  // Two rules that move the same message would leave two of it.
  then: { trash: false, read: false, star: false, stop: true },
});

/** A rule for messages like this one: from the same list or newsletter, otherwise from the same sender. */
export function ruleFor({ listId, from }: { listId?: string; from: { addr: string }[] }): Rule | undefined {
  const text = listId || from[0]?.addr;
  return text ? newRule({ field: listId ? "list" : "sender", match: "is", text }) : undefined;
}

export const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** Where a rule is now. Nothing but what it says tells it from others. */
export const placeOf = (rule: Rule, rules: Rule[]) => rules.findIndex((r) => same(r, rule));

/** Changes the rule that says this, or removes it. If it is gone meanwhile, a changed one comes last. */
export function put(rules: Rule[], before: Rule | undefined, after?: Rule): Rule[] {
  const at = before ? placeOf(before, rules) : -1;
  const instead = after ? [after] : [];
  return at < 0 ? [...rules, ...instead] : [...rules.slice(0, at), ...instead, ...rules.slice(at + 1)];
}

/** Moves a rule by one place, up (-1) or down (1). */
export function moveBy(rules: Rule[], rule: Rule, by: -1 | 1): Rule[] {
  const at = placeOf(rule, rules);
  if (at < 0 || !rules[at + by]) {
    return rules;
  }
  const moved = [...rules];
  [moved[at], moved[at + by]] = [moved[at + by], moved[at]];
  return moved;
}

/** What the user can set, without what the server says about it. */
export const contentOf = ({ rules, reply, include }: RulesPage): RulesContent => ({ rules, reply, include });

type ReplyState = "off" | "planned" | "on" | "over";

export function stateOf(reply: (AutoReply & { on?: boolean }) | undefined, now: number): ReplyState {
  if (!reply || reply.on === false) {
    return "off";
  }
  if (reply.until && Date.parse(reply.until) <= now) {
    return "over";
  }
  return reply.from && Date.parse(reply.from) > now ? "planned" : "on";
}

/** When a reply goes out. */
export function replyText(reply: AutoReply | HolidayReply | undefined, now: number): string {
  const from = reply?.from ? pickedTime(reply.from) : "";
  const until = reply?.until ? pickedTime(reply.until) : "";
  switch (stateOf(reply, now)) {
    case "off":
      return t.away.off;
    case "over":
      return t.away.over({ until });
    case "planned":
      return until ? t.away.plannedUntil({ from, until }) : t.away.planned({ from });
    case "on":
      return until ? t.away.until({ until }) : t.away.on;
  }
}
