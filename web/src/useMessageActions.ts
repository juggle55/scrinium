import { useQuery } from "@tanstack/react-query";
import { canPutAway, obstacle } from "./accounts.ts";
import { act, isAway, notify, putAway, remove, showDialog, type Target } from "./actions";
import { t } from "./i18n";
import { mailAccountsQuery, mailboxesQuery } from "./queries";
import { sameAccount, type MessageActions, type Offered } from "./SelectionBar";

type Options = {
  /** Called with those that go away from the list, before they do. */
  leave: (gone: Target[]) => void;
  /** Called instead if they stay, but are done with. */
  endSelection: () => void;
};

/** What can be done with messages of a list. */
export function useMessageActions({ leave, endSelection }: Options) {
  const accounts = useQuery(mailAccountsQuery).data;
  const mailboxes = useQuery(mailboxesQuery).data;
  const roleOf = (m: Target) => mailboxes?.find((b) => b.id === m.mailboxId)?.role;
  const inJunk = (list: Target[]) => list.length > 0 && list.every((m) => roleOf(m) === "junk");
  const does: MessageActions = {
    archive: (list) => {
      if (list.some((m) => roleOf(m) !== "archive")) {
        leave(list);
        void act(list, "archive");
      }
    },
    junk: (list) => {
      if (list.length > 0) {
        leave(list);
        void act(list, inJunk(list) ? "notJunk" : "junk");
      }
    },
    remove: (list) => remove(list, () => leave(list)),
    move: (list) => {
      if (list.length > 0 && !sameAccount(list)) {
        notify(t.actions.severalAccounts, true);
      } else if (list.length > 0) {
        showDialog({ kind: "move", messages: list, onDone: () => leave(list) });
      }
    },
    tag: (list) => {
      if (list.length > 0) {
        showDialog({ kind: "tags", messages: list });
      }
    },
    putAway: (list) => {
      if (list.length > 0) {
        showDialog({
          kind: "putAway",
          onPick: (at) => {
            if (list.every(isAway)) {
              endSelection(); // they stay where they are
            } else {
              leave(list);
            }
            void putAway(list, at);
          },
        });
      }
    },
    toggleSeen: (list) => void act(list, list.some((m) => !m.seen) ? "seen" : "unseen"),
    toggleFlag: (list) => void act(list, list.some((m) => !m.flagged) ? "flag" : "unflag"),
  };

  /** For a shortcut, which has no button that could be missing. */
  function ifPossible(list: Target[], run: (list: Target[]) => void, toggleSeen = false) {
    const reason = obstacle(list, accounts, toggleSeen, mailboxes);
    if (reason) {
      notify(t.actions[reason], true);
    } else {
      run(list);
    }
  }
  const offered = (list: Target[]): Offered => {
    const changeable = !obstacle(list, accounts, false, mailboxes);
    return { changeable, seenChangeable: !obstacle(list, accounts, true, mailboxes), isJunk: inJunk(list), canPutAway: changeable && canPutAway(list, accounts, mailboxes) };
  };
  return { does, ifPossible, offered };
}
