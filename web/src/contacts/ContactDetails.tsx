import { useEffect, useRef, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender } from "../accounts.ts";
import { notify } from "../actions";
import { isNotFound, type AddressBook, type ContactDetails as Details, type ContactLabel } from "../api";
import { formatDay, longDay } from "../calendar/format.ts";
import { findLinks } from "../calendar/words.ts";
import { composeTo } from "../drafts";
import { t } from "../i18n";
import { accountsQuery, contactQuery } from "../queries";
import { errorBox, secondaryButton } from "../ui/classes";
import Avatar from "./Avatar";
import { addressLines, phoneLink, position, websiteLink } from "./contacts.ts";
import { removeContact } from "./edit.ts";

type Props = { id: number; addressBooks: AddressBook[]; fromSearch?: boolean; onClose: () => void; onEdit: () => void };

const link = "text-accent underline";

/** Everything about a contact. Texts come from anywhere, so they are never HTML. */
export default function ContactDetails({ id, addressBooks, fromSearch, onClose, onEdit }: Props) {
  const contact = useQuery(contactQuery(id));
  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    panel.current?.focus({ preventScroll: true });
  }, []);
  const remove = useMutation({ mutationFn: removeContact, onSuccess: (gone) => gone && onClose() });
  const book = addressBooks.find((b) => b.id === contact.data?.addressBookId);
  const gone = isNotFound(contact.error);
  return (
    <article ref={panel} tabIndex={-1} aria-label={t.contacts.label} className="min-h-0 min-w-0 flex-1 overflow-y-auto bg-surface-read p-4 text-14 outline-none md:p-6">
      <div className="mx-auto max-w-2xl">
        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" onClick={onClose} className={`${secondaryButton} mr-auto ${fromSearch ? "" : "lg:hidden"}`}>
            {fromSearch ? t.searching.back : t.contacts.back}
          </button>
          {contact.data && book && !book.readOnly && !gone && (
            <>
              <button type="button" disabled={remove.isPending} onClick={() => remove.mutate(contact.data)} className={secondaryButton}>
                {t.form.remove}
              </button>
              <button type="button" onClick={onEdit} className={secondaryButton}>
                {t.form.edit}
              </button>
            </>
          )}
        </div>
        {gone ? (
          <p className="p-6 text-center text-muted">{t.contacts.gone}</p>
        ) : contact.data ? (
          <Content contact={contact.data} addressBook={book} />
        ) : contact.isError ? (
          <p role="alert" className={`${errorBox} mt-4`}>
            {contact.error.message}
          </p>
        ) : null}
      </div>
    </article>
  );
}

function Content({ contact: c, addressBook }: { contact: Details; addressBook?: AddressBook }) {
  const accounts = useQuery(accountsQuery);
  const sender = defaultSender(accounts.data);
  const write = useMutation({
    mutationFn: (addr: string) => {
      if (sender === undefined) {
        throw new Error(t.contacts.noAccount);
      }
      return composeTo(sender, { name: c.name === addr ? "" : c.name, addr });
    },
    onError: (err) => notify(t.contacts.writeFailed({ reason: err.message }), true),
  });
  const subtitle = position(c);
  return (
    <div className="space-y-5">
      <div className="flex items-center gap-4 max-md:mt-4">
        <Avatar contact={c} size="h-20 w-20 text-22" version={c.etag} label={t.contacts.photoOf({ name: c.name })} />
        <div className="min-w-0">
          <h2 className="text-18 font-semibold break-words">{c.name || t.contacts.noName}</h2>
          {subtitle && subtitle !== c.name && <p className="break-words">{subtitle}</p>}
        </div>
      </div>
      <dl className="grid grid-cols-[minmax(6rem,auto)_1fr] gap-x-4 gap-y-2">
        {c.emails.map((e) => (
          <Row key={e.id} label={kindOf(e, t.contactForm.email)}>
            <button type="button" disabled={write.isPending} title={t.contacts.writeTo({ address: e.value })} onClick={() => write.mutate(e.value)} className={`${link} text-left break-all`}>
              {e.value}
            </button>
          </Row>
        ))}
        {c.phones.map((p) => {
          const href = phoneLink(p.value);
          return (
            <Row key={p.id} label={kindOf(p, t.contactForm.phone)}>
              {href ? (
                <a href={href} className={link}>
                  {p.value}
                </a>
              ) : (
                p.value
              )}
            </Row>
          );
        })}
        {c.addresses.map((a) => (
          <Row key={a.id} label={kindOf(a, t.contactForm.address)}>
            <span className="whitespace-pre-wrap">{addressLines(a)}</span>
          </Row>
        ))}
        {c.websites.map((w) => {
          const href = websiteLink(w.value);
          return (
            <Row key={w.id} label={kindOf(w, t.contactForm.website)}>
              {href ? <Outside href={href} text={w.value} /> : w.value}
            </Row>
          );
        })}
        {c.nickname && c.nickname !== c.name && <Row label={t.contactForm.nickname}>{c.nickname}</Row>}
        {c.birthday && <Row label={t.contactForm.birthday}>{birthday(c.birthday)}</Row>}
        {c.note && (
          <Row label={t.contactForm.note}>
            <span className="whitespace-pre-wrap">
              {findLinks(c.note).map((part, i) => (part.href ? <Outside key={i} href={part.href} text={part.text} /> : part.text))}
            </span>
          </Row>
        )}
        {addressBook && <Row label={t.contactForm.addressBook}>{addressBook.name}</Row>}
      </dl>
    </div>
  );
}

const Outside = ({ href, text }: { href: string; text: string }) => (
  <a href={href} target="_blank" rel="noopener noreferrer" className={`${link} break-all`}>
    {text}
  </a>
);

const kindOf = (l: ContactLabel, otherwise: string) => l.label || (l.kind && t.contactForm.kinds[l.kind]) || otherwise;

export function birthday(day: string): string {
  const { weekday: _, ...date } = longDay;
  // 2000 is a leap year.
  return day.startsWith("--") ? formatDay(`2000-${day.slice(2)}`, { day: "numeric", month: "long" }) : formatDay(day, date);
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="contents">
      <dt className="max-w-40 break-words text-muted">{label}</dt>
      <dd className="min-w-0 break-words">{children}</dd>
    </div>
  );
}
