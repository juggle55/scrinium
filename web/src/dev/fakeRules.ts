// The part of the made-up API that has rules and holiday replies, see fakeApi.ts.

import type { Account, HolidayReply, Mailbox, Rule, RuleFeatures, RulesChange, RulesContent, RulesPage, ServerText } from "../apiTypes.ts";

export type RuleOptions = {
  /** What the script of the first account has. Without anything, there is none yet. */
  rules?: Rule[];
  reply?: Partial<HolidayReply>;
  /** Another program has a script that counts. */
  otherScript?: string;
  /** Someone has changed the one of Scrinium. */
  changedByHand?: boolean;
  /** Nothing counts at the moment. */
  inactive?: boolean;
  /** What the server cannot do. */
  lacks?: (keyof RuleFeatures)[];
  /** Why there are no rules at all. */
  noRules?: ServerText;
};

type Surroundings = {
  accounts: Account[];
  mailboxes: Mailbox[];
  /** Tells every page, as the server does. */
  changed: () => void;
  refused: (status: number, body: unknown) => unknown;
};

type Script = RulesContent & { version: number; active: boolean; other?: string; byHand?: string };

const byHand = `# Scrinium has written this.\r\nrequire ["fileinto"];\r\nif header :contains "subject" "invoice" {\r\n  fileinto "Travel";\r\n}\r\n`;

export function fakeRules({ rules, reply, otherScript, changedByHand = false, inactive = false, lacks = [], noRules }: RuleOptions, { accounts, mailboxes, changed, refused }: Surroundings) {
  const can = (what: keyof RuleFeatures) => !lacks.includes(what);
  const features: RuleFeatures = { move: can("move"), flags: can("flags"), attachments: can("attachments"), reply: can("reply"), period: can("period"), include: can("include") };
  const noReply: HolidayReply = { on: false, subject: "", text: "", days: 0 };
  const scripts = new Map<number, Script>(
    accounts.map(({ id }) => {
      const there = id === 1 && !!(rules ?? reply ?? changedByHand);
      return [
        id,
        {
          rules: (id === 1 && rules) || [], reply: { ...noReply, ...(id === 1 && reply) }, include: "", version: there ? 1 : 0, active: there && !inactive && !otherScript,
          ...(id === 1 && otherScript && { other: otherScript }), ...(id === 1 && changedByHand && { byHand }),
        },
      ];
    }),
  );
  /** What the list of accounts says about it. */
  function tell(id: number) {
    const { version, active, reply: { on, from, until } } = scripts.get(id)!;
    const a = accounts.find((a) => a.id === id)!;
    if (!a.mail) {
      return;
    }
    a.mail.hasRules = version > 0;
    delete a.mail.autoReply;
    if (on && active) {
      a.mail.autoReply = { ...(from && { from }), ...(until && { until }) };
    }
  }
  accounts.forEach((a) => tell(a.id));

  function page(id: number): RulesPage {
    const s = scripts.get(id)!;
    const names = mailboxes.filter((b) => b.accountId === id).map((b) => b.name);
    const missing = s.rules.flatMap(({ then: { folder } }) => (folder && !names.includes(folder) ? [folder] : []));
    return { ...s, ...(noRules && { problem: noRules }), version: s.version ? `v${s.version}` : "", features, missing: [...new Set(missing)] };
  }

  function save(id: number, { version, replaceByHand, replaceOther, ...content }: RulesChange): unknown {
    const s = scripts.get(id)!;
    const no = (status: number, code: string, text: string) => refused(status, { error: [{ code, text, values: { name: s.other ?? "" } }] });
    if (version !== page(id).version) {
      return no(409, "rulesChanged", "Someone else has changed the rules meanwhile. Load them again.");
    }
    if (s.byHand && !replaceByHand) {
      return no(409, "rulesByHand", "The rules were changed outside of Scrinium.");
    }
    if (s.other && content.include !== s.other && !replaceOther) {
      return no(409, "rulesOther", "Another program sorts the mail of this account.");
    }
    if (content.rules.some((r) => r.if.some((c) => c.text?.includes("refuse")))) {
      return no(400, "rulesRefused", "The mail server did not accept the rules.");
    }
    scripts.set(id, { ...content, version: s.version + 1, active: true });
    tell(id);
    changed();
    return page(id);
  }

  return {
    /** What is on the mail server now. */
    of: (id: number) => scripts.get(id)!,
    /** Another window changes something. */
    changeElsewhere(id: number, change: Partial<RulesContent>) {
      const s = scripts.get(id)!;
      scripts.set(id, { ...s, ...change, version: s.version + 1 });
      tell(id);
    },
    /** The answer of a route, in a box, or undefined if it is not one of these. */
    answer(method: string, path: string, body: unknown): { body: unknown } | undefined {
      const id = Number(/^\/accounts\/(\d+)\/rules$/.exec(path)?.[1]);
      if (!scripts.has(id)) {
        return undefined;
      }
      return { body: method === "PUT" ? save(id, body as RulesChange) : page(id) };
    },
  };
}
