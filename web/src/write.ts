import { useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender, isReadOnly } from "./accounts.ts";
import { notify } from "./actions";
import type { NewDraft, Template } from "./api";
import { compose, composeWith } from "./drafts";
import { t } from "./i18n";
import { mailAccountsQuery } from "./queries";
import { leave } from "./router";

/**
 * Starts a new message: from the account that is chosen, otherwise from the first one.
 * sender is missing if there is none to send from.
 */
export function useWrite(chosen: number) {
  const accounts = useQuery(mailAccountsQuery).data;
  const start = useMutation({ mutationFn: ({ template, ...what }: NewDraft & { template?: Template }) => (template ? composeWith(what, template) : compose(what)), onError: (err) => notify(err.message, true) });
  // What others share can be chosen, too, but nobody writes in their name.
  const own = !accounts || accounts.some((a) => a.id === chosen);
  const sender = chosen && own && !isReadOnly({ accountId: chosen }, accounts) ? chosen : defaultSender(accounts);
  function write(from: { accountId: number; senderId?: number } | undefined = sender === undefined ? undefined : { accountId: sender }, template?: Template) {
    if (!from && accounts?.length) {
      notify(t.actions.allReadOnly, true);
    }
    if (from && !start.isPending) {
      // What is being written is stored first.
      leave(() => start.mutate({ mode: "new", ...from, template }));
    }
  }
  return { sender, write, isPending: start.isPending, isError: start.isError };
}
