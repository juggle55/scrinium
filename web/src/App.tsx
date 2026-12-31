import { useEffect, useLayoutEffect, useRef, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { showDialog } from "./actions";
import { ApiError, type User } from "./api";
import type { PageState as CalendarState } from "./calendar/events";
import { forgetToday } from "./calendar/todayHidden";
import { forgetClosedLists } from "./closedLists";
import { forgetOpenAccounts } from "./frame/openAccounts";
import type { PageState as ContactState } from "./contacts/edit";
import { storing, type PageState as WritingState } from "./drafts";
import fontUrl from "./fonts/InterVariable.woff2";
import Frame from "./frame/Frame";
import { MenuButton } from "./frame/MenuButton";
import { language, pickLanguage, setLanguage, t } from "./i18n";
import { saveOfflinePage } from "./install";
import Invite from "./Invite";
import Later from "./LaterPage";
import { useLiveUpdates } from "./live";
import { loadedLater, loadWhenIdle } from "./loadedLater";
import Login from "./Login";
import { lookOf } from "./look.ts";
import MailPage from "./MailPage";
import { useFailedButton, useRenewDevice, useUnreadBadge } from "./notifications";
import { Drafts, Outbox } from "./Outbox";
import Overlays from "./Overlays";
import { besideForm, chosenAccount, readPlace, type Open } from "./place.ts";
import { localeQuery, localesQuery, mailboxesQuery, preferencesQuery } from "./queries";
import { moveOn, usePageState, usePath } from "./router";
import Search, { openSearch, searchedFrom } from "./Search";
import { meQuery, needsSetup } from "./session";
import { areasOf } from "./settings/areas.ts";
import Setup from "./Setup";
import { useShortcuts } from "./shortcuts";
import { FindMessage } from "./tasks/FindMessage";
import { refOf } from "./tasks/message.ts";
import { readTasks } from "./tasks/tasks.ts";
import type { PageState as TaskState } from "./tasks/useTasks.ts";
import { colorsOf, useShown } from "./themes";
import { errorBox } from "./ui/classes";
import { useChosenShare } from "./useShares";
import { useWrite } from "./write";

// What the inbox does not need. The order is that in which they are loaded once it is there.
const Compose = loadedLater(() => import("./Compose"));
const CalendarPage = loadedLater(() => import("./calendar/CalendarPage"));
const ContactsPage = loadedLater(() => import("./contacts/ContactsPage"));
const TasksPage = loadedLater(() => import("./tasks/TasksPage"));
const SettingsPage = loadedLater(() => import("./settings/SettingsPage"));

export default function App() {
  const me = useQuery(meQuery);
  const invited = /^\/invite\/?$/.test(usePath());
  const preferences = useQuery({ ...preferencesQuery, enabled: !!me.data });
  const locales = useQuery(localesQuery);
  const setup = needsSetup.use();
  const loading = me.isPending || (!!me.data && preferences.isPending);
  const wanted = pickLanguage(preferences.data?.language ?? "", navigator.languages, locales.data ?? []);
  const texts = useQuery({ ...localeQuery(wanted), enabled: !loading && locales.isSuccess });
  // Without the server, there is English.
  const ready = locales.isError || texts.isSuccess || texts.isError;
  const started = useRef(false);
  if (ready) {
    // Everything below is rendered again with this component, in the new
    // language: nothing in between uses memo.
    setLanguage(wanted, navigator.languages);
  }
  // The choice on the server counts, whatever this device remembers.
  const look = lookOf(me.data, preferences.data);
  useLayoutEffect(() => {
    if (look !== undefined) {
      window.scriniumLook?.(look);
    }
  }, [look === undefined, look?.theme, look?.mode]);
  // The device remembers nothing of someone who has logged out.
  useEffect(() => {
    if (me.data === null) {
      forgetToday();
      forgetClosedLists();
      forgetOpenAccounts();
      storing.clearShelf();
      moveOn();
    }
  }, [me.data === null]);
  const { theme } = useShown();
  useLayoutEffect(() => {
    document.documentElement.lang = language;
    // Not while loading, when neither the language nor the look is known.
    if (started.current) {
      void saveOfflinePage({ mode: look?.mode ?? "system", light: colorsOf({ theme, mode: "light" }), dark: colorsOf({ theme, mode: "dark" }), font: fontUrl });
    }
  });

  // Another language is loaded while the page stays in the one before.
  if (loading || !(ready || started.current)) {
    return null; // answers within milliseconds, so no loading screen
  }
  started.current = true;
  if (me.data === undefined) {
    return (
      <main className="flex h-full items-center justify-center p-6">
        <p className={errorBox}>
          {t.noServer} {me.error instanceof ApiError && me.error.message}
        </p>
      </main>
    );
  }
  if (invited) {
    return <Invite user={me.data} />;
  }
  return me.data === null ? setup ? <Setup /> : <Login /> : <Shell user={me.data} />;
}

function Shell({ user }: { user: User }) {
  useLiveUpdates();
  useRenewDevice();
  useUnreadBadge();
  useFailedButton();
  // What was written before the session ended, or before a reload, also if its form is not open any more.
  useEffect(() => storing.resume(), []);
  useEffect(() => loadWhenIdle([Compose, CalendarPage, ContactsPage, TasksPage, SettingsPage]), []);
  const path = usePath();
  const place = readPlace(path, areasOf(user));
  const searching = /^\/search\/?$/.test(place.path);
  // The folders stay as they were while searching.
  const state = usePageState<unknown>();
  const from = searching ? readPlace(searchedFrom(state)) : place;
  const context = from.part === place.part ? from : place;
  const chosen = chosenAccount(context.list, useQuery(mailboxesQuery).data);
  const share = useChosenShare(context.list);
  const { write } = useWrite(chosen);
  const { list, part } = place;
  const inCalendar = part === "calendar" ? (state as CalendarState | null) : null;
  const inTasks = part === "tasks" ? (state as TaskState | null) : null;
  const inContacts = part === "contacts" ? (state as ContactState | null) : null;
  const opened: Open | undefined =
    place.draft || inCalendar?.form || inTasks?.form || inContacts?.form ? "form" : inCalendar?.event ? "event" : place.task !== undefined ? "task" : place.contact !== undefined || place.duplicates ? "contact" : place.area ? "area" : place.message !== undefined ? "message" : undefined;
  useShortcuts({
    "?": () => showDialog({ kind: "shortcuts" }),
    ...(!searching && part !== "contacts" && { "/": () => openSearch(list ? place.path : besideForm(path), list && "mailbox" in list ? list.mailbox : undefined) }),
    // There it is a new event, task or contact.
    ...(part !== "calendar" && part !== "tasks" && part !== "contacts" && { c: () => write() }),
  });

  const pages: Record<string, { title: string; page: ReactNode }> = {
    "/drafts": { title: t.pages.drafts, page: <Drafts /> },
    "/later": { title: t.pages.later, page: <Later /> },
    "/outbox": { title: t.pages.outbox, page: <Outbox /> },
  };
  const page = pages[place.path];
  const ref = refOf(path);
  // The form takes the place of what is open, next to the same list. That is what was open before.
  const form = place.draft && <Compose key={place.draft} id={place.draft} aside={part === "calendar" || part === "tasks"} alone={!!page || part === "settings"} />;
  const behind = place.draft ? readPlace((state as WritingState | null)?.writing?.path ?? "/").message : undefined;
  return (
    <>
      <Frame user={user} place={place} opened={opened} context={context} chosen={chosen} share={share}>
        {part === "calendar" ? (
          <Main>
            <CalendarPage writing={form} />
          </Main>
        ) : part === "tasks" ? (
          <TasksPage view={readTasks(place.path).view} id={place.task} writing={form} />
        ) : ref !== undefined ? (
          <FindMessage messageRef={ref} />
        ) : part === "contacts" ? (
          <ContactsPage id={place.contact} duplicates={place.duplicates} writing={form} />
        ) : form && (part === "settings" || page) ? (
          form
        ) : part === "settings" ? (
          <SettingsPage user={user} place={place} />
        ) : searching ? (
          <Search selected={place.message ?? behind} writing={form} />
        ) : page ? (
          <Main>
            <header data-bar className="box-content flex h-15 shrink-0 items-center gap-2 border-b border-line bg-surface-side px-3.5 md:px-6">
              <MenuButton />
              <h1 className="truncate text-18 font-bold">{page.title}</h1>
            </header>
            <section className="flex-1 overflow-y-auto bg-surface-read p-4 md:p-6">
              <div className="mx-auto max-w-2xl">{page.page}</div>
            </section>
          </Main>
        ) : (
          <MailPage key={place.path} place={place} list={list ?? { view: "inbox", account: 0 }} selected={place.message ?? behind} writing={form} />
        )}
      </Frame>
      <Overlays />
    </>
  );
}

const Main = ({ children }: { children: ReactNode }) => <main className="flex min-w-0 flex-1 flex-col">{children}</main>;
