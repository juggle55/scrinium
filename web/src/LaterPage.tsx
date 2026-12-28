import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { letterOf } from "./accounts.ts";
import { applyPending, useActionState } from "./actions";
import type { Message } from "./api";
import { fullDateTime, shortDate } from "./format";
import { t } from "./i18n";
import { together } from "./later";
import { AwayButtons, awayText, WaitingButtons, waitingText } from "./LaterLines";
import type { OpenedFrom } from "./MessageList";
import { mailboxPath } from "./place.ts";
import { mailAccountsQuery, laterQuery, preferencesQuery } from "./queries";
import { navigate } from "./router";
import { errorBox } from "./ui/classes";
import { AccountMark } from "./ui/AccountMark";

/** What was put away, soonest first, then what waits for an answer, and then what has no time. */
export default function LaterPage() {
  const later = useQuery(laterQuery);
  const grouped = useQuery(preferencesQuery).data?.conversations ?? true;
  const { pending } = useActionState();
  if (later.isError) {
    return <p className={errorBox}>{t.putAway.failed({ reason: later.error.message })}</p>;
  }
  if (!later.data) {
    return null;
  }
  const entries = together(applyPending(later.data.away, pending), grouped);
  const waiting = applyPending(later.data.waiting, pending);
  const away = entries.filter((e) => e.dueAt);
  const noTime = entries.filter((e) => !e.dueAt);
  if (entries.length + waiting.length === 0) {
    return (
      <div className="space-y-2 text-14 text-muted">
        <p>{t.putAway.empty}</p>
        <p>{t.putAway.emptyHint}</p>
      </div>
    );
  }
  return (
    <div className="space-y-7">
      {away.length > 0 && (
        <Section title={t.putAway.headAway}>
          {away.map((e) => (
            <Row key={e.id} message={e} count={e.members.length} state={awayText(e)}>
              <AwayButtons entry={e} />
            </Row>
          ))}
        </Section>
      )}
      {waiting.length > 0 && (
        <Section title={t.awaiting.head}>
          {waiting.map((m) => (
            <Row key={m.id} message={m} state={waitingText(m)} urgent={m.reminded} sent>
              <WaitingButtons message={m} />
            </Row>
          ))}
        </Section>
      )}
      {noTime.length > 0 && (
        <Section title={t.putAway.headNoTime} note={t.putAway.headNoTimeNote}>
          {noTime.map((e) => (
            <Row key={e.id} message={e} count={e.members.length}>
              <AwayButtons entry={e} />
            </Row>
          ))}
        </Section>
      )}
    </div>
  );
}

function Section({ title, note, children }: { title: string; note?: string; children: ReactNode }) {
  return (
    <section>
      <h2 className="mb-2 text-15 font-semibold">{title}</h2>
      {note && <p className="mb-2 text-13 text-muted">{note}</p>}
      <ul className="space-y-2">{children}</ul>
    </section>
  );
}

type RowProps = {
  message: Message;
  /** How many messages of a conversation it stands for. */
  count?: number;
  /** When it comes back, or what it waits for. */
  state?: string;
  urgent?: boolean;
  /** By the user, so that it says nothing from whom. */
  sent?: boolean;
  children: ReactNode;
};

/** In its folder, with the way back to this page. */
const open = (m: Message) => navigate(`${mailboxPath(m.mailboxId)}/m/${m.id}`, { state: { openedFrom: "later" } satisfies OpenedFrom });

function Row({ message: m, count = 1, state, urgent = false, sent = false, children }: RowProps) {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const account = accounts.length > 1 ? accounts.find((a) => a.id === m.accountId) : undefined;
  return (
    <li data-later={m.id} className="rounded-control border border-line-strong bg-surface-raised p-3 text-14">
      <button type="button" onClick={() => open(m)} className="block min-h-11 w-full rounded-row text-left hover:underline max-md:min-h-12">
        <span className="flex items-baseline gap-2.5">
          <span className="min-w-0 truncate font-medium">{m.subject || t.noSubject}</span>
          {count > 1 && <span className="shrink-0 text-12 text-muted">{t.conversation.count({ n: count })}</span>}
          <time dateTime={m.receivedAt} title={fullDateTime(m.receivedAt)} className="ml-auto shrink-0 text-12 text-muted">
            {shortDate(m.receivedAt)}
          </time>
        </span>
        <span className="mt-0.5 flex items-center gap-2 text-muted">
          {account && <AccountMark name={account.name} initials={letterOf(account)} color={account.color} />}
          <span className="min-w-0 truncate">{sent ? m.snippet : m.fromName || m.fromAddr || t.list.noSender}</span>
        </span>
      </button>
      {state && <p className={`mt-1.5 ${urgent ? "font-medium text-warning" : ""}`}>{state}</p>}
      <div className="mt-2.5 flex flex-wrap gap-2">{children}</div>
    </li>
  );
}
