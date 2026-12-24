import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { api, type Contact, type ContactOrder } from "../api";
import { MenuButton } from "../Drawer";
import { locale, say, t } from "../i18n";
import { Marked } from "../parts";
import { addressBooksQuery, contactsQuery, davAccountQuery, preferencesQuery, updateNow } from "../queries";
import { navigate, usePageState } from "../router";
import { openSearch } from "../Search";
import { useShortcuts } from "../shortcuts";
import { errorBox, primaryButton, warningBox } from "../ui";
import Avatar from "./Avatar";
import ContactDetails from "./ContactDetails";
import ContactForm from "./ContactForm";
import { filterContacts, searchable, secondLine, sortContacts } from "./contacts.ts";
import { contactPath, openForm, type PageState } from "./edit.ts";

/** "/contacts", and with an open contact "/contacts/7". */
export default function ContactsPage({ path }: { path: string }) {
  const id = Number(/^\/contacts\/(\d+)\/?$/.exec(path)?.[1]) || undefined;
  const account = useQuery(davAccountQuery);
  const usable = account.data?.configured && account.data.username;
  if (account.isError || (account.data && !usable)) {
    return (
      <>
        <Header />
        <div className="space-y-4 p-6 text-center text-sm">
          {account.isError ? (
            <p className={errorBox}>{t.contacts.failed({ reason: account.error.message })}</p>
          ) : account.data?.configured ? (
            <>
              <p className="text-zinc-500">{t.contacts.logIn}</p>
              <button type="button" onClick={() => navigate("/settings")} className={primaryButton}>
                {t.openSettings}
              </button>
            </>
          ) : (
            <p className="text-zinc-500">
              <Marked text={t.davLogin.notSetUp} />
            </p>
          )}
        </div>
      </>
    );
  }
  return <Contacts id={id} ready={!!usable} />;
}

function Contacts({ id, ready }: { id?: number; ready: boolean }) {
  const books = useQuery({ ...addressBooksQuery, enabled: ready });
  const contacts = useQuery({ ...contactsQuery, enabled: ready });
  const order = useQuery(preferencesQuery).data?.contactOrder ?? "last";
  const [filter, setFilter] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const { form, back } = usePageState<PageState>() ?? {};

  const list = books.data?.addressBooks;
  const sorted = useMemo(() => {
    const shown = new Set(list?.filter((b) => !b.hidden).map((b) => b.id));
    return sortContacts(contacts.data?.filter((c) => shown.has(c.addressBookId)) ?? [], order, locale).map(searchable);
  }, [contacts.data, list, order, locale]);
  const found = useMemo(() => filterContacts(sorted, filter), [sorted, filter]);

  const canWrite = list?.some((b) => !b.readOnly);
  const open = id !== undefined || !!form;
  const close = () => (back ? window.history.back() : navigate("/contacts"));
  /** Another contact instead of the open one does not change where back leads. */
  const show = (next: number) => navigate(contactPath(next), { replace: id !== undefined, state: back ? { back } : null });
  const create = () => openForm({});
  const step = (direction: 1 | -1) => {
    const at = found.findIndex((c) => c.id === id);
    const next = found[at < 0 ? 0 : at + direction];
    if (next) {
      show(next.id);
    }
  };
  useShortcuts({
    "/": () => input.current?.select(),
    ...(!form && { j: () => step(1), k: () => step(-1) }),
    ...(canWrite && !form && { c: create }),
    ...(id !== undefined && !form && { Escape: close }),
  });

  const status = books.data?.status;
  const total = sorted.length;
  const loading = !contacts.data || status?.state === "syncing";
  const error = contacts.error ?? books.error;
  return (
    <>
      <Header
        detail={contacts.data ? (filter.trim() ? t.contacts.found({ n: String(found.length), total: String(total) }) : t.contacts.count({ n: total })) : error ? "" : t.loading}
      >
        <input
          ref={input}
          type="search"
          aria-label={t.contacts.filter}
          aria-keyshortcuts="/"
          placeholder={t.contacts.filter}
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
          className={`w-72 min-w-24 rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-base max-md:flex-1 md:text-sm dark:border-zinc-700 dark:bg-zinc-900 ${open ? "max-lg:hidden" : ""}`}
        />
        <Order order={order} hidden={open} />
        {canWrite && (
          <button
            type="button"
            aria-keyshortcuts="c"
            disabled={!!form && form.edit === undefined}
            onClick={create}
            className={`rounded-md bg-brand px-2.5 py-1.5 font-medium text-white disabled:opacity-60 ${open ? "max-lg:hidden" : ""}`}
          >
            {t.contactForm.create}
          </button>
        )}
      </Header>
      {error && (
        <p role="alert" className={`${errorBox} m-3`}>
          {t.contacts.failed({ reason: error.message })}
        </p>
      )}
      {status?.lastError && (
        <p role="status" className={`${warningBox} m-3 py-2`}>
          {say(status.lastError)} {t.contacts.outdated}{" "}
          {status.state === "stopped" && (
            <button type="button" onClick={() => navigate("/settings")} className="underline">
              {t.openSettings}
            </button>
          )}
        </p>
      )}
      {list && canWrite === false && status?.state === "idle" && <p className="m-3 text-sm text-zinc-500">{t.contacts.noAddressBook}</p>}
      <div className="flex min-h-0 flex-1">
        <div className={`min-h-0 w-full flex-col border-zinc-200 lg:flex lg:w-80 lg:shrink-0 lg:border-r xl:w-96 dark:border-zinc-800 ${open ? "hidden" : "flex"}`}>
          {filter.trim() && (
            <button
              type="button"
              onClick={() => openSearch("/contacts", undefined, filter.trim())}
              className="shrink-0 truncate border-b border-zinc-200 px-4 py-2 text-left text-sm text-brand hover:underline dark:border-zinc-800 dark:text-sky-300"
            >
              {t.searching.everywhereFor({ text: filter.trim() })}
            </button>
          )}
          {found.length > 0 ? (
            <List contacts={found} selected={id} onOpen={show} />
          ) : (
            !loading && !error && <p className="p-6 text-center text-sm text-zinc-500">{total > 0 ? t.contacts.noMatch : t.contacts.none}</p>
          )}
        </div>
        {form ? (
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
        ) : (
          <p className="hidden flex-1 items-center justify-center p-6 text-sm text-zinc-500 lg:flex">{total > 0 && t.contacts.pickOne}</p>
        )}
      </div>
    </>
  );
}

function Header({ detail, children }: { detail?: string; children?: ReactNode }) {
  return (
    <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-zinc-200 px-4 py-2 text-sm md:px-6 dark:border-zinc-800">
      <div className="flex min-w-fit flex-1 items-center gap-2 max-md:basis-full">
        <MenuButton />
        <h1 className="font-semibold">{t.contacts.title}</h1>
        <span role="status" className="text-xs text-zinc-500">
          {detail}
        </span>
      </div>
      {children}
    </header>
  );
}

function Order({ order, hidden }: { order: ContactOrder; hidden: boolean }) {
  const save = useMutation({
    mutationFn: (contactOrder: ContactOrder) =>
      updateNow(
        preferencesQuery.queryKey,
        (old) => ({ ...old, contactOrder }),
        () => api.updatePreferences({ contactOrder }),
      ),
  });
  return (
    <select
      aria-label={t.contacts.order}
      title={save.isError ? t.notSaved({ reason: save.error.message }) : t.contacts.order}
      value={order}
      onChange={(e) => save.mutate(e.target.value as ContactOrder)}
      className={`rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-base md:text-sm dark:border-zinc-700 dark:bg-zinc-900 ${hidden ? "max-lg:hidden" : ""}`}
    >
      {(["last", "first"] as const).map((o) => (
        <option key={o} value={o}>
          {t.contacts.orders[o]}
        </option>
      ))}
    </select>
  );
}

const rowHeight = 56;

/** Draws only the rows on screen. */
function List({ contacts, selected, onOpen }: { contacts: Contact[]; selected?: number; onOpen: (id: number) => void }) {
  const scroller = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: contacts.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => rowHeight,
    getItemKey: (index) => contacts[index].id,
    overscan: 8,
  });
  const at = contacts.findIndex((c) => c.id === selected);
  useEffect(() => {
    if (at >= 0) {
      virtualizer.scrollToIndex(at);
    }
  }, [selected, at >= 0]);
  return (
    <div ref={scroller} tabIndex={0} role="region" aria-label={t.contacts.title} className="min-h-0 flex-1 overflow-y-auto">
      <ul className="relative" style={{ height: virtualizer.getTotalSize() }}>
        {virtualizer.getVirtualItems().map((row) => {
          const c = contacts[row.index];
          return (
            <li
              key={row.key}
              aria-posinset={row.index + 1}
              aria-setsize={contacts.length}
              className="absolute inset-x-0 top-0"
              style={{ height: rowHeight, transform: `translateY(${row.start}px)` }}
            >
              <button
                type="button"
                aria-current={c.id === selected ? "true" : undefined}
                onClick={() => onOpen(c.id)}
                className={`flex h-full w-full items-center gap-3 px-4 text-left text-sm ${
                  c.id === selected ? "bg-brand/10 dark:bg-brand/30" : "hover:bg-zinc-100 dark:hover:bg-zinc-900"
                }`}
              >
                <Avatar contact={c} size="h-9 w-9 text-xs" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{c.name || t.contacts.noName}</span>
                  <span className="block truncate text-xs text-zinc-500">{secondLine(c)}</span>
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
