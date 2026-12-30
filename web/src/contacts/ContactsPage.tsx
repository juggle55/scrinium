import { useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { notify } from "../actions";
import { api, type Contact, type ContactGroup, type ContactOrder } from "../api";
import { draggable, holdable } from "../dragging";
import { useHoldable } from "../holding.ts";
import { insteadOfForm } from "../drafts";
import { locale, t } from "../i18n";
import { ListDivider, listColumn } from "../ListDivider";
import { ListHead } from "../ListHead";
import { besideForm, layoutOf } from "../place.ts";
import { DavTrouble, someSyncing } from "../davStatus";
import { accountsQuery, addressBooksQuery, contactsQuery, preferencesQuery, updateNow, receivedQuery } from "../queries";
import { useCollections } from "../useShares";
import { navigate, usePageState } from "../router";
import { pixels, useScreen } from "../screen";
import { areaPath } from "../settings/areas.ts";
import { openSearch } from "../Search";
import { useShortcuts } from "../shortcuts";
import { Button } from "../ui/Button";
import { Chip } from "../ui/Chip";
import { errorBox } from "../ui/classes";
import { FloatingButton } from "../ui/FloatingButton";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { PersonRow, personRowHeight } from "../ui/PersonRow";
import { SearchField } from "../ui/SearchField";
import { useRowFocus } from "../useRowFocus";
import Avatar from "./Avatar";
import ContactDetails from "./ContactDetails";
import ContactForm from "./ContactForm";
import { chooseAll, useChosenBook, useChosenGroup, useWriteToGroup } from "./changeGroups";
import { useBookOrigin, type BookOrigin } from "./origin";
import { useGroupItems } from "./GroupList";
import { filterContacts, searchable, secondLine, sortContacts } from "./contacts.ts";
import Duplicates from "./Duplicates";
import { contactPath, openForm, type PageState } from "./edit.ts";
import { useNewContact } from "./NewContactButton";

type Props = { id?: number; /** Those that look the same are open, in the place of a contact. */ duplicates?: boolean; /** The form for a message, in the place of the contact. */ writing?: ReactNode };

/** All contacts, and the open one with this id. */
export default function ContactsPage({ id, duplicates, writing }: Props) {
  const accounts = useQuery(accountsQuery);
  const usable = useCollections("addressbook");
  const shares = useQuery(receivedQuery);
  // Not before it is known that nobody shares an address book either.
  if (!usable && (accounts.isError || (accounts.data && !shares.isPending))) {
    return writing || (
      <Alone>
        {accounts.isError ? (
          <p className={errorBox}>{t.contacts.failed({ reason: accounts.error.message })}</p>
        ) : (
          <>
            <p className="text-muted">{t.contacts.noDavAccount}</p>
            <Button kind="main" onClick={() => navigate(areaPath("accounts"))}>
              {t.openSettings}
            </Button>
          </>
        )}
      </Alone>
    );
  }
  return <Contacts id={id} duplicates={duplicates} writing={writing} ready={usable} />;
}

/** The page without contacts. */
const Alone = ({ children }: { children: ReactNode }) => (
  <main className="flex min-w-0 flex-1 flex-col bg-surface-list">
    <ListHead title={t.contacts.title} opens={t.addressBook.addressBooks} />
    <div className="space-y-4 p-6 text-center text-14">{children}</div>
  </main>
);

function Contacts({ id, duplicates = false, writing, ready }: Props & { ready: boolean }) {
  const screen = useScreen();
  const phone = screen === "phone";
  const { beside } = layoutOf(screen, "contacts");
  const books = useQuery({ ...addressBooksQuery, enabled: ready });
  const contacts = useQuery({ ...contactsQuery, enabled: ready });
  const order = useQuery(preferencesQuery).data?.contactOrder ?? "last";
  const [filter, setFilter] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const { form, back } = usePageState<PageState>() ?? {};

  const list = books.data?.addressBooks;
  const group = useChosenGroup();
  const book = useChosenBook();
  const members = group?.members;
  const sorted = useMemo(() => {
    const shown = new Set(list?.filter((b) => !b.hidden).map((b) => b.id));
    const inGroup = members && new Set(members); // also those in address books that are hidden
    // One that is chosen shows also if it is hidden among all of them.
    return sortContacts(contacts.data?.filter((c) => (inGroup ? inGroup.has(c.id) : book ? c.addressBookId === book.id : shown.has(c.addressBookId))) ?? [], order, locale).map(searchable);
  }, [contacts.data, list, order, locale, members, book?.id]);
  const found = useMemo(() => filterContacts(sorted, filter), [sorted, filter]);
  // Whose contact it is only says something where there are those of several.
  const originOf = useBookOrigin();
  const several = useMemo(() => new Set(sorted.map((c) => originOf(c.contact.addressBookId)?.key)).size > 1, [sorted, originOf]);

  const create = useNewContact();
  const open = id !== undefined || duplicates || !!form || !!writing;
  const close = () => (back ? window.history.back() : navigate("/contacts"));
  /** Another contact instead of the open one does not change where back leads. */
  const show = (next: number) =>
    navigate(contactPath(next), { ...(writing ? insteadOfForm() : { replace: id !== undefined }), state: back ? { back } : null });
  const step = (direction: 1 | -1) => {
    const at = found.findIndex((c) => c.id === id);
    const next = found[at < 0 ? 0 : at + direction];
    if (next) {
      show(next.id);
    }
  };
  useShortcuts({
    "/": () => input.current?.select(),
    ...(!form && !writing && { j: () => step(1), k: () => step(-1) }),
    ...(create && !form && !writing && { c: create }),
    ...(id !== undefined && !form && !writing && { Escape: close }),
  });

  const statuses = books.data?.statuses;
  const total = sorted.length;
  const loading = !contacts.data || someSyncing(statuses);
  const error = contacts.error ?? books.error;
  const everywhere = filter.trim();
  const count = contacts.data ? (everywhere ? t.contacts.found({ n: String(found.length), total: String(total) }) : t.contacts.count({ n: total })) : error ? "" : t.loading;
  const alone = !open && !beside;
  return (
    <>
      <div
        data-list
        tabIndex={-1}
        role={alone ? "main" : "region"}
        aria-label={t.contacts.title}
        className={`relative min-h-0 w-full min-w-0 flex-col bg-surface-list outline-none ${listColumn.large} ${open && !beside ? "hidden" : "flex"}`}
      >
        <ListHead
          title={group?.name ?? book?.name ?? t.contacts.title}
          detail={count}
          below={open}
          opens={t.addressBook.addressBooks}
          actions={
            <>
              {group && <GroupMenu group={group} />}
              {(group || book) && <IconButton icon="close" label={t.groups.close} onClick={chooseAll} />}
            </>
          }
        />
        <p role="status" className="sr-only">
          {count}
        </p>
        <SearchField
          ref={input}
          label={t.contacts.filter}
          placeholder={t.contacts.filterShort} // in a narrow list, the other one is cut
          autoComplete="off"
          spellCheck={false}
          maxLength={200}
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              e.preventDefault();
              setFilter("");
              e.currentTarget.blur();
            } else if (e.key === "Enter" && found.length > 0 && !e.nativeEvent.isComposing) {
              e.currentTarget.blur(); // now the shortcuts work
              show(found[0].id);
            }
          }}
          className="mx-4.5 shrink-0 max-md:mx-3.5 max-md:mt-2.5"
        />
        <Order order={order} />
        {group && <GroupLine group={group} />}
        {error && (
          <p role="alert" className={`${errorBox} mx-4.5 mb-3 max-md:mx-3.5`}>
            {t.contacts.failed({ reason: error.message })}
          </p>
        )}
        <DavTrouble statuses={books.data?.statuses} outdated={t.contacts.outdated} className="mx-4.5 mb-3 max-md:mx-3.5" />
        {list && !create && !!statuses?.length && !someSyncing(statuses) && <p className="mx-4.5 mb-3 text-14 text-muted max-md:mx-3.5">{t.contacts.noAddressBook}</p>}
        {everywhere && (
          <button
            type="button"
            onClick={() => openSearch(besideForm(window.location.pathname), undefined, everywhere)}
            className="flex min-h-11 shrink-0 items-center gap-2.5 px-5.5 text-left text-14 font-medium text-accent hover:bg-selected/40 focus-visible:-outline-offset-2 max-md:min-h-12 max-md:text-15"
          >
            <Icon name="search" size={18} />
            <span className="min-w-0 truncate">{t.searching.everywhereFor({ text: everywhere })}</span>
          </button>
        )}
        {found.length > 0 ? (
          <Rows contacts={found} selected={id} isOpen={open} writing={!!writing} hidden={open && !beside} floating={phone && !!create} edited={form?.edit} originOf={several ? originOf : undefined} onOpen={show} />
        ) : (
          !loading && !error && <p className="p-6 text-center text-14 text-muted">{total > 0 ? t.contacts.noMatch : group ? t.groups.empty : t.contacts.none}</p>
        )}
        {phone && create && !open && (
          <FloatingButton icon="add" data-floating aria-keyshortcuts="c" onClick={create}>
            {t.contactForm.create}
          </FloatingButton>
        )}
      </div>
      {beside && <ListDivider />}
      {writing ? (
        writing
      ) : form ? (
        <ContactForm
          key={JSON.stringify(form)}
          form={form}
          addressBooks={list ?? []}
          onDone={(contact) => {
            // Moving it to another address book gives it another address.
            if (contact && contact.id !== form.edit) {
              navigate(contactPath(contact.id), { replace: true });
            } else {
              window.history.back();
            }
          }}
          onRestore={(restore) => openForm({ ...form, restore })}
        />
      ) : id !== undefined ? (
        <ContactDetails key={id} id={id} addressBooks={list ?? []} fromSearch={back} onClose={close} onEdit={() => openForm({ edit: id })} />
      ) : duplicates ? (
        <Duplicates addressBooks={list ?? []} onClose={close} />
      ) : (
        beside && <main className="flex min-w-0 flex-1 items-center justify-center bg-surface-read p-6 text-center text-14 text-muted">{total > 0 && t.contacts.pickOne}</main>
      )}
    </>
  );
}

function GroupMenu({ group }: { group: ContactGroup }) {
  const items = useGroupItems()(group);
  return items.length > 0 ? (
    <Menu items={items} label={t.groups.menu({ name: group.name })}>
      {(trigger) => <IconButton icon="more" label={t.groups.menu({ name: group.name })} {...trigger} />}
    </Menu>
  ) : null;
}

/** What the list says about a group, and its most important button. */
function GroupLine({ group }: { group: ContactGroup }) {
  const write = useWriteToGroup();
  return (
    <div className="shrink-0 space-y-2 px-4.5 pb-3 text-13 text-muted max-md:px-3.5">
      {group.members.length + group.addresses.length > 0 && (
        <Button icon="compose" disabled={write.isPending} onClick={() => write.mutate(group)}>
          {t.groups.write}
        </Button>
      )}
      {group.addresses.length > 0 && <p className="[overflow-wrap:anywhere]">{group.addresses.join(", ")}</p>}
      {group.unknown > 0 && <p>{t.groups.unknown({ n: group.unknown })}</p>}
      {!group.id && <p>{t.groups.ofContacts}</p>}
    </div>
  );
}

/** By first or last name. */
function Order({ order }: { order: ContactOrder }) {
  const save = useMutation({
    mutationFn: (contactOrder: ContactOrder) =>
      updateNow(
        preferencesQuery.queryKey,
        (old) => ({ ...old, contactOrder }),
        () => api.updatePreferences({ contactOrder }),
      ),
    onError: (err) => notify(t.notSaved({ reason: err.message }), true),
  });
  return (
    <div role="group" aria-label={t.contacts.order} className="flex shrink-0 items-center gap-1.5 overflow-x-auto px-4.5 py-3 [scrollbar-width:none] max-md:px-3.5 max-md:py-2.5">
      <span aria-hidden className="mr-1 shrink-0 text-13 text-muted">
        {t.contacts.order}
      </span>
      {(["last", "first"] as const).map((o) => (
        <Chip key={o} pressed={o === order} onClick={() => o !== order && save.mutate(o)}>
          {t.contacts.orders[o]}
        </Chip>
      ))}
    </div>
  );
}

type RowsProps = { contacts: Contact[]; selected?: number; isOpen: boolean; /** The form for a message is open. */ writing: boolean; /** What is open takes its place. */ hidden: boolean; /** A button floats above their end. */ floating: boolean; /** The one in the form. It stays where it is until that is closed. */ edited?: number; /** Whose they are, if that says something. */ originOf?: (book: number) => BookOrigin | undefined; onOpen: (id: number) => void };

/** Draws only the rows on screen. */
function Rows({ contacts, selected, isOpen, writing, hidden, floating, edited, originOf, onOpen }: RowsProps) {
  const phone = useScreen() === "phone";
  const height = useMemo(() => pixels(phone ? personRowHeight.phone : personRowHeight.computer), [phone]);
  const scroller = useRef<HTMLDivElement>(null);
  useHoldable(scroller);
  const virtualizer = useVirtualizer({
    count: contacts.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => height,
    getItemKey: (index) => contacts[index].id,
    overscan: 8,
  });
  useLayoutEffect(() => virtualizer.measure(), [virtualizer, height]);
  const ids = useMemo(() => contacts.map((c) => c.id), [contacts]);
  const at = selected === undefined ? -1 : ids.indexOf(selected);
  // What is open is in sight, and so is what was open while there was no room for the list.
  // The virtualizer cannot do that: it learns only later how high the list is.
  const last = useRef<{ id?: number; hidden: boolean }>({ hidden });
  useLayoutEffect(() => {
    const index = at >= 0 ? at : last.current.hidden && !hidden ? ids.indexOf(last.current.id ?? -1) : -1;
    const box = scroller.current;
    if (box && !hidden && index >= 0) {
      const top = index * height;
      box.scrollTop = Math.min(top, Math.max(box.scrollTop, top + height - box.clientHeight));
    }
    last.current = { id: selected ?? last.current.id, hidden };
  }, [selected, at >= 0, hidden]);
  const { tabStop, onKeyDown, onFocus } = useRowFocus({ virtualizer, scroller, kind: "contact", ids, open: at >= 0 ? selected : undefined, isOpen, writing, hidden });
  return (
    <div ref={scroller} className={`min-h-0 flex-1 overflow-y-auto ${floating ? "pb-20" : ""}`}>
      <ul aria-label={t.contacts.title} onKeyDown={onKeyDown} className="relative md:mx-2" style={{ height: virtualizer.getTotalSize() }}>
        {virtualizer.getVirtualItems().map((row) => {
          const c = contacts[row.index];
          return (
            <li
              key={row.key}
              data-contact={c.id}
              {...(c.id !== edited && draggable(() => ({ what: { contact: c }, label: c.name || t.contacts.noName }), () => onOpen(c.id)))}
              aria-posinset={row.index + 1}
              aria-setsize={contacts.length}
              onFocus={() => onFocus(c.id)}
              className={`absolute inset-x-0 top-0 ${holdable}`}
              style={{ height, transform: `translateY(${row.start}px)` }}
            >
              <PersonRow name={c.name || t.contacts.noName} detail={secondLine(c)} current={c.id === selected} tabStop={row.index === tabStop} origin={originOf?.(c.addressBookId)} onOpen={() => onOpen(c.id)}>
                <Avatar contact={c} address={c.emails[0]} size={40} />
              </PersonRow>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
