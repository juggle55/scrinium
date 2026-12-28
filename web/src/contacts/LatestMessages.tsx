import { useQuery } from "@tanstack/react-query";
import { letterOf } from "../accounts.ts";
import type { ContactDetails, ContactMessage } from "../api";
import { fullDateTime, shortDate } from "../format";
import { t } from "../i18n";
import type { OpenedFrom } from "../MessageList";
import { Failure } from "../parts";
import { mailboxPath } from "../place.ts";
import { mailAccountsQuery, contactMessagesQuery } from "../queries";
import { navigate } from "../router";
import { openSearch } from "../Search";
import { AccountMark } from "../ui/AccountMark";
import { Icon } from "../ui/Icon";
import { asWord, mailAddresses } from "./contacts.ts";
import { contactPath } from "./edit.ts";

/** The latest messages from a contact and to them. Missing if there are none. */
export default function LatestMessages({ contact }: { contact: ContactDetails }) {
  const messages = useQuery(contactMessagesQuery(contact.id));
  const accounts = useQuery(mailAccountsQuery).data;
  const [address] = mailAddresses(contact);
  if (!messages.data?.length && !messages.isError) {
    return null;
  }
  return (
    <section aria-labelledby="latest-messages">
      <h2 id="latest-messages" className="mb-1 text-13 font-semibold text-muted">
        {t.contacts.messages}
      </h2>
      {messages.data ? (
        <>
          <ul className="-mx-2.5">
            {messages.data.map((m) => (
              <li key={m.id}>
                <Row message={m} account={accounts?.find((a) => a.id === m.accountId)} />
              </li>
            ))}
          </ul>
          {address && (
            <button
              type="button"
              onClick={() => openSearch(contactPath(contact.id), undefined, asWord(address))}
              className="-mx-2.5 min-h-11 max-w-[calc(100%+1.25rem)] rounded-row px-2.5 text-left font-medium wrap-anywhere text-accent hover:underline max-md:min-h-12"
            >
              {t.contacts.allMessages({ address })}
            </button>
          )}
        </>
      ) : (
        <Failure>{t.list.failed({ reason: messages.error?.message ?? "" })}</Failure>
      )}
    </section>
  );
}

/** In its folder, with the way back to the contact. */
const open = (m: ContactMessage) => navigate(`${mailboxPath(m.mailboxId)}/m/${m.id}`, { state: { openedFrom: "contact" } satisfies OpenedFrom });

function Row({ message: m, account }: { message: ContactMessage; account?: { name: string; color: string } }) {
  return (
    <button type="button" data-latest={m.id} onClick={() => open(m)} className="flex min-h-11 w-full items-center gap-3.5 rounded-row px-2.5 text-left hover:bg-selected/40 max-md:min-h-12">
      <Icon name={m.sent ? "sent" : "inbox"} size={18} label={m.sent ? t.contacts.sent : t.contacts.received} className={`mx-px ${m.sent ? "text-folder-sent" : "text-folder-inbox"}`} />
      <span className="min-w-0 flex-1 truncate">{m.subject || t.noSubject}</span>
      {account && <AccountMark name={account.name} initials={letterOf(account)} color={account.color} />}
      <time dateTime={m.receivedAt} title={fullDateTime(m.receivedAt)} className="shrink-0 text-12 text-muted">
        {shortDate(m.receivedAt)}
      </time>
    </button>
  );
}
