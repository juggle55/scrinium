import { createContext } from "react";
import { t } from "./i18n";
import type { MenuItem } from "./ui/Menu";

type What = "reply" | "replyAll" | "forward" | "goOn" | "plain" | "print" | "original" | "remind" | "rule";

/** What can be done with one message besides what the list does: answering it, and looking at it in other ways. */
export type Commands = {
  /** To go on writing instead of answering. */
  draft: boolean;
  /** It has more people than the sender. */
  several: boolean;
  /** An answer is being created. */
  busy: boolean;
  /** Whether plain text is shown. Missing if there is nothing else. */
  plain?: boolean;
  /** Whether the user has sent it, and can wait for an answer. */
  canWait: boolean;
  /** Whether messages like this one can be sorted by a rule on the mail server. */
  canSort: boolean;
  run: (what: What) => void;
};

/** The bar above (or below) the message gets them from the message that is active. */
export const CommandsContext = createContext<(commands: Commands | undefined) => void>(() => {});

/** Answering, as a menu. The bars have buttons for that. */
export const answerItems = ({ draft, several, busy, run }: Commands): MenuItem[] =>
  draft
    ? [{ label: t.message.goOn, icon: "drafts", disabled: busy, onSelect: () => run("goOn") }]
    : [
        { label: t.message.reply, icon: "reply", disabled: busy, onSelect: () => run("reply") },
        ...(several ? [{ label: t.message.replyAll, icon: "replyAll", disabled: busy, onSelect: () => run("replyAll") } satisfies MenuItem] : []),
        { label: t.message.forward, icon: "forward", disabled: busy, onSelect: () => run("forward") },
      ];

export const viewItems = ({ plain, canWait, canSort, run }: Commands): MenuItem[] => [
  ...(canWait ? [{ label: t.awaiting.menu, icon: "bell", group: true, onSelect: () => run("remind") } satisfies MenuItem] : []),
  ...(plain === undefined ? [] : [{ label: plain ? t.message.formatted : t.message.plain, onSelect: () => run("plain"), group: true }]),
  { label: t.message.print, onSelect: () => run("print"), group: plain === undefined },
  { label: t.message.original, onSelect: () => run("original") },
  ...(canSort ? [{ label: t.rules.fromMessage, icon: "folder", group: true, onSelect: () => run("rule") } satisfies MenuItem] : []),
];
