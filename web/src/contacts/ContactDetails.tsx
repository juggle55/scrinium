import { useEffect, useRef, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { defaultSender } from "../accounts.ts";
import { notify, showDialog } from "../actions";
import { isNotFound, type AddressBook, type ContactDetails as Details, type ContactGroup, type ContactLabel } from "../api";
import { formatDay, longDay } from "../calendar/format.ts";
import { findLinks } from "../calendar/words.ts";
import { copy } from "../copy";
import { composeTo } from "../drafts";
import { Panel } from "../frame/Panel";
import { locale, t } from "../i18n";
import { Lock } from "../parts";
import { layoutOf } from "../place.ts";
import { accountsQuery, contactMessagesQuery, contactQuery, contactsQuery, groupsQuery } from "../queries";
import { navigate } from "../router";
import { useScreen } from "../screen";
import { queryClient } from "../session";
import { collectionLabel } from "../sharing";
import { Button, LinkButton } from "../ui/Button";
import { errorBox } from "../ui/classes";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { Tag } from "../ui/Tag";
import Avatar from "./Avatar";
import { chooseGroup, useBooks } from "./changeGroups";
import { canChange, groupKey, sortGroups } from "./groups.ts";
import { addressLines, mailAddresses, phoneLink, position, websiteLink } from "./contacts.ts";
import { removeContact } from "./edit.ts";
import LatestMessages from "./LatestMessages";
import { useBookOrigin } from "./origin";

type Props = { id: number; addressBooks: AddressBook[]; fromSearch?: boolean; onClose: () => void; onEdit: () => void };

const link = "text-accent underline";

/** Everything about a contact. Texts come from anywhere, so they are never HTML. */
export default function ContactDetails({ id, addressBooks, fromSearch, onClose, onEdit }: Props) {
  const contact = useQuery(contactQuery(id));
  useQuery(contactMessagesQuery(id)); // now, and not only when the contact is there
  const screen = useScreen();
  const phone = screen === "phone";
  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    panel.current?.focus({ preventScroll: true });
  }, []);
  const remove = useMutation({ mutationFn: removeContact, onSuccess: (gone) => gone && onClose() });
  const book = addressBooks.find((b) => b.id === contact.data?.addressBookId);
  const gone = isNotFound(contact.error);
  const c = gone ? undefined : contact.data;
  return (
    <Panel
      ref={panel}
      main
      label={t.contacts.label}
      back={fromSearch ? t.searching.back : t.contacts.back}
      // The list is next to it, and needs no way back.
      exit={fromSearch || !layoutOf(screen, "contacts").beside ? "arrow" : "none"}
      shortcut="Escape"
      onClose={onClose}
      heads={!c}
      actions={
        c &&
        book &&
        !book.readOnly && (
          <>
            <IconButton icon="drafts" label={t.contactForm.change} onClick={onEdit} />
            {phone ? (
              <Menu label={t.blocks.more} items={[{ label: t.form.remove, icon: "trash", tone: "danger", disabled: remove.isPending, onSelect: () => remove.mutate(c) }]}>
                {(trigger) => <IconButton icon="more" label={t.blocks.more} {...trigger} />}
              </Menu>
            ) : (
              <IconButton icon="trash" tone="danger" label={t.form.remove} disabled={remove.isPending} onClick={() => remove.mutate(c)} />
            )}
          </>
        )
      }
    >
      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5 md:px-6 md:py-7 wide:px-10">
        {c ? (
          <Content contact={c} />
        ) : (
          <>
            {!phone && <h1 className="sr-only">{t.contacts.label}</h1>}
            {gone ? (
              <p className="p-6 text-center text-muted">{t.contacts.gone}</p>
            ) : (
              contact.isError && (
                <p role="alert" className={errorBox}>
                  {contact.error.message}
                </p>
              )
            )}
          </>
        )}
      </div>
    </Panel>
  );
}

function Content({ contact: c }: { contact: Details }) {
  const origin = useBookOrigin()(c.addressBookId);
  const phone = useScreen() === "phone";
  useQuery(accountsQuery); // so that they are there when someone writes
  const write = useMutation({
    mutationFn: async (addr: string) => {
      const sender = defaultSender(await queryClient.ensureQueryData(accountsQuery));
      if (sender === undefined) {
        throw new Error(t.contacts.noAccount);
      }
      return composeTo(sender, [{ name: c.name === addr ? "" : c.name, addr }]);
    },
    onError: (err) => notify(t.contacts.writeFailed({ reason: err.message }), true),
  });
  const subtitle = position(c);
  const [address] = mailAddresses(c);
  const number = c.phones.map((p) => phoneLink(p.value)).find(Boolean);
  return (
    <div className="max-w-2xl space-y-6">
      <div className="flex items-center gap-4 md:gap-5">
        <Avatar contact={c} address={address} size={phone ? 64 : 80} version={c.etag} label={t.contacts.photoOf({ name: c.name })} />
        <div className="min-w-0">
          <h1 className="text-22 font-bold break-words wide:text-26">{c.name || t.contacts.noName}</h1>
          {subtitle && subtitle !== c.name && <p className="break-words text-muted">{subtitle}</p>}
          {origin && (
            <p className="mt-1.5 flex items-center gap-2">
              <Tag color={origin.color} shared={!!origin.book.owner} title={origin.book.owner && collectionLabel(origin.book)} className="!max-w-full">
                {`${origin.name} · ${origin.book.name}`}
              </Tag>
              {origin.book.readOnly && <Lock label={t.collections.readOnly} />}
            </p>
          )}
        </div>
      </div>
      {phone && (address || number) && (
        <div className="flex gap-2.5">
          {address && (
            <Button kind="main" icon="compose" disabled={write.isPending} onClick={() => write.mutate(address)} className="flex-1">
              {t.contacts.write}
            </Button>
          )}
          {number && (
            <LinkButton icon="phone" href={number} className="flex-1">
              {t.contacts.call}
            </LinkButton>
          )}
        </div>
      )}
      {c.emails.length + c.phones.length > 0 && (
        <ul aria-label={t.contacts.reach} className="-mx-2.5">
          {c.emails.map((e) => (
            <Way key={e.id} icon="envelope" kind={kindOf(e, t.contactForm.email)} value={e.value}>
              {(look, content) => (
                <button type="button" disabled={write.isPending} title={t.contacts.writeTo({ address: e.value })} onClick={() => write.mutate(e.value)} className={look}>
                  {content}
                </button>
              )}
            </Way>
          ))}
          {c.phones.map((p) => {
            const href = phoneLink(p.value);
            return (
              <Way key={p.id} icon="phone" kind={kindOf(p, t.contactForm.phone)} value={p.value} plain={!href}>
                {(look, content) =>
                  href ? (
                    <a href={href} title={t.contacts.callNumber({ number: p.value })} className={look}>
                      {content}
                    </a>
                  ) : (
                    <span className={look}>{content}</span>
                  )
                }
              </Way>
            );
          })}
        </ul>
      )}
      <LatestMessages contact={c} />
      <dl className="space-y-3">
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
        <Groups contact={c} />
      </dl>
    </div>
  );
}

/** The groups that a contact is in. Each leads to its list. */
function Groups({ contact }: { contact: Details }) {
  const groups = useQuery(groupsQuery).data ?? [];
  const entry = useQuery(contactsQuery).data?.find((c) => c.id === contact.id);
  const books = useBooks();
  const own = sortGroups(groups.filter((g) => g.members.includes(contact.id)), locale);
  const show = (g: ContactGroup) => {
    chooseGroup(g);
    navigate("/contacts");
  };
  const editable = !!entry && groups.some((g) => canChange(g, entry, books));
  return (
    (own.length > 0 || editable) && (
      <Row label={t.groups.of}>
        <span className="flex flex-wrap items-center gap-x-3">
          {own.map((g) => (
            <button key={groupKey(g)} type="button" onClick={() => show(g)} className={`min-h-11 max-w-full text-left wrap-anywhere max-md:min-h-12 ${link}`}>
              {g.name}
            </button>
          ))}
          {editable && <IconButton icon="drafts" iconSize={16} tone="plain" label={t.groups.change} onClick={() => showDialog({ kind: "groupsOf", contact: entry })}/>}
        </span>
      </Row>
    )
  );
}

type WayProps = {
  icon: "envelope" | "phone";
  kind: string;
  value: string;
  /** A number that nobody can call. */
  plain?: boolean;
  /** The link or button that writes or calls. */
  children: (look: string, content: ReactNode) => ReactNode;
};

/** A mail address or a phone number, with a button to copy it. */
const Way = ({ icon, kind, value, plain, children }: WayProps) => (
  <li className="flex items-center gap-1">
    {children(
      `flex min-h-13 min-w-0 flex-1 items-center gap-3.5 rounded-row px-2.5 py-1.5 text-left max-md:min-h-14 ${plain ? "" : "hover:bg-selected/40"}`,
      <>
        <Icon name={icon} className="text-icon" />
        <span className="min-w-0 flex-1">
          <span className={`block wrap-anywhere ${plain ? "" : link}`}>{value}</span>
          <span className="block text-13 break-words text-muted">{kind}</span>
        </span>
      </>,
    )}
    <IconButton icon="copy" iconSize={18} tone="plain" label={t.copy({ text: value })} onClick={() => void copy(value)} />
  </li>
);

const Outside = ({ href, text }: { href: string; text: string }) => (
  <a href={href} target="_blank" rel="noopener noreferrer" className={`${link} wrap-anywhere`}>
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
    <div>
      <dt className="text-12 font-medium break-words text-muted">{label}</dt>
      <dd className="break-words">{children}</dd>
    </div>
  );
}
