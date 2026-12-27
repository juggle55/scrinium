// The part of the made-up API that has what was put away and what waits for an answer, see fakeApi.ts.

import type { ActionResults, AwaitRequest, LaterList, LaterRequest, Mailbox, Message } from "../apiTypes.ts";

type Surroundings<M extends Message> = {
  messages: M[];
  mailboxes: Mailbox[];
  /** The id of the conversation that a message is in. */
  conversation: (id: number) => number;
  /** Tells every page, as the server does. */
  changed: (mailboxes: number[]) => void;
  refused: (status: number, body: unknown) => unknown;
};

export function fakeLater<M extends Message>({ messages, mailboxes, conversation, changed, refused }: Surroundings<M>) {
  const away = new Map<number, { dueAt: string; homeId: number }>();
  const waiting = new Map<number, { dueAt: string; reminded: boolean }>();
  const isLater = (m: Message) => mailboxes.find((b) => b.id === m.mailboxId)?.role === "later";

  /** Created when it is needed first. */
  function folderOf(accountId: number): number {
    const there = mailboxes.find((b) => b.accountId === accountId && b.role === "later");
    if (!there) {
      mailboxes.push({ id: accountId * 100 + 70, accountId, name: "Later", delimiter: "/", role: "later", unread: 0 });
    }
    return there?.id ?? accountId * 100 + 70;
  }

  function putAway({ ids, at }: LaterRequest): ActionResults {
    const touched = new Set<number>();
    const results = ids.map((id) => {
      const m = messages.find((x) => x.id === id);
      if (!m) {
        return { id, ok: false };
      }
      const from = m.mailboxId;
      const stays = isLater(m);
      away.set(id, { dueAt: at, homeId: stays ? (away.get(id)?.homeId ?? 0) : from });
      m.mailboxId = folderOf(m.accountId);
      [from, m.mailboxId].forEach((b) => touched.add(b));
      return { id, ok: true, ...(!stays && { movedFrom: from }) };
    });
    changed([...touched]);
    return { results };
  }

  function list(): LaterList {
    const there = messages.filter(isLater).map((m) => {
      const { dueAt, homeId } = away.get(m.id) ?? {};
      return { ...m, conversationId: conversation(m.id), ...(dueAt && { dueAt }), ...(homeId && { homeId }) };
    });
    return {
      away: there.sort((a, b) => (a.dueAt ?? "9").localeCompare(b.dueAt ?? "9") || b.receivedAt.localeCompare(a.receivedAt)),
      waiting: [...waiting].flatMap(([id, w]) => messages.filter((m) => m.id === id).map((m) => ({ ...m, ...w }))).sort((a, b) => a.dueAt.localeCompare(b.dueAt)),
    };
  }

  return {
    putAway,
    folderOf,
    /** What waits already. */
    wait: (id: number, dueAt: string, reminded = false) => waiting.set(id, { dueAt, reminded }),
    /** The answer of a route, in a box, or undefined if it is not one of these. */
    answer(method: string, path: string, body: unknown): { body: unknown } | undefined {
      const id = Number(/^\/messages\/(\d+)\/await$/.exec(path)?.[1]);
      if (path === "/later") {
        return { body: method === "POST" ? putAway(body as LaterRequest) : list() };
      }
      if (!id) {
        return undefined;
      }
      if (conversation(id) > 0) { // the only one with several messages
        return { body: refused(409, { error: [{ code: "alreadyAnswered", text: "Someone has answered already." }] }) };
      }
      if (method === "PUT") {
        waiting.set(id, { dueAt: (body as AwaitRequest).at, reminded: false });
      } else {
        waiting.delete(id);
      }
      changed([]);
      return { body: null };
    },
  };
}
