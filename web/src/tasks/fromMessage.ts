import { notify } from "../actions";
import type { Message } from "../api";
import { t } from "../i18n";
import { accountsQuery, messageQuery } from "../queries";
import { queryClient } from "../session";
import { linkTo } from "./message.ts";
import { openNew } from "./useTasks.ts";

/** Opens the form for a task with the subject of a message, and a link that leads back to it. */
export async function taskFrom(m: Pick<Message, "id" | "accountId">) {
  try {
    const accounts = queryClient.getQueryData(accountsQuery.queryKey);
    // The mail of others is only found by them.
    const own = !!accounts?.some((a) => a.id === m.accountId);
    const { ref, subject } = await queryClient.fetchQuery(messageQuery(m.id));
    openNew("today", { title: subject, url: own ? linkTo(ref) : "" });
  } catch (err) {
    notify(t.tasks.notCreated({ reason: (err as Error).message }), true);
  }
}
