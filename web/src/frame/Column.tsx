import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { possibleSenders, senderLabel } from "../accounts.ts";
import { showDialog } from "../actions";
import type { User } from "../api";
import { JumpMonth, NewEventButton } from "../calendar/CalendarColumn";
import CalendarList from "../calendar/CalendarList";
import AddressBookList from "../contacts/AddressBookList";
import { DuplicatesRow } from "../contacts/Duplicates";
import GroupList from "../contacts/GroupList";
import { NewContactButton } from "../contacts/NewContactButton";
import { t } from "../i18n";
import { useLogout } from "../logout";
import type { Place } from "../place.ts";
import { mailAccountsQuery, templatesQuery } from "../queries";
import { navigate } from "../router";
import { useScreen } from "../screen";
import { AreaColumn } from "../settings/AreaList";
import type { MailShare } from "../shared.ts";
import { NewTaskButton, TaskColumn } from "../tasks/TaskColumn";
import { Dot } from "../ui/Dot";
import { IconButton } from "../ui/IconButton";
import { Menu } from "../ui/Menu";
import { SplitButton } from "../ui/SplitButton";
import { useWrite } from "../write";
import { AccountFolders, AllFolders, SharedFolders } from "./Folders";

type Props = { user: User; place: Place; /** The account chosen in the rail, or 0. */ chosen: number; share?: MailShare };

/** What the column is about, as its title and for screen readers. */
export const columnTitle = ({ part }: Place) => (part === "mail" ? "Scrinium" : t.pages[part]);
export const columnLabel = ({ part }: Place) => (part === "calendar" ? t.calendar.calendars : part === "tasks" ? t.taskList.lists : part === "contacts" ? t.addressBook.addressBooks : part === "settings" ? t.pages.settings : t.frame.folders);

/** The folders, or what the other parts have in their place. */
export function ColumnContent({ user, place, chosen, share }: Props) {
  const accounts = useQuery(mailAccountsQuery).data;
  const phone = useScreen() === "phone";
  if (place.part === "calendar") {
    return (
      <>
        {/* Phones have a field for the date instead. */}
        {!phone && <JumpMonth />}
        <CalendarList />
      </>
    );
  }
  if (place.part === "tasks") {
    return <TaskColumn />;
  }
  if (place.part === "contacts") {
    return (
      <>
        <AddressBookList />
        <GroupList elsewhere={place.duplicates} />
        <DuplicatesRow current={!!place.duplicates} />
      </>
    );
  }
  if (place.part === "settings") {
    return <AreaColumn user={user} place={place} />;
  }
  if (share) {
    return <SharedFolders share={share} place={place} />;
  }
  if (accounts?.length === 0) {
    return <p className="px-2.5 py-2 text-14 text-muted">{t.pages.noAccounts}</p>;
  }
  const account = accounts?.find((a) => a.id === chosen);
  return account ? <AccountFolders account={account} place={place} /> : <AllFolders place={place} />;
}

/** Beside the rail, where there is room. */
export function Column({ place, chosen, share, user }: Props) {
  return (
    <nav aria-label={columnLabel(place)} className="flex w-68 shrink-0 flex-col border-r border-line bg-surface-side">
      <div className="flex shrink-0 items-center px-3 pt-3 pb-1.5">
        <span className="min-w-0 flex-1 truncate pl-2 text-center text-16 font-bold">{columnTitle(place)}</span>
        <AppMenu user={user} />
      </div>
      <CreateButton place={place} chosen={chosen} className="mx-3 mb-3.5 shrink-0" />
      <div className="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        <ColumnContent user={user} place={place} chosen={chosen} share={share} />
      </div>
    </nav>
  );
}

/** What the part is for: a new message, event, task or contact. */
export function CreateButton({ place, chosen, className }: Omit<Props, "user" | "share"> & { className?: string }): ReactNode {
  switch (place.part) {
    case "mail":
      return <WriteButton chosen={chosen} className={className} />;
    case "calendar":
      return <NewEventButton className={className} />;
    case "tasks":
      return <NewTaskButton className={className} />;
    case "contacts":
      return <NewContactButton className={className} />;
    case "settings":
      return null;
  }
}

/** A new message, from the usual address or another one. Missing if there is nothing to send from. */
function WriteButton({ chosen, className }: { chosen: number; className?: string }): ReactNode {
  const accounts = useQuery(mailAccountsQuery).data;
  const { sender, write, isPending, isError } = useWrite(chosen);
  const hasTemplates = (useQuery(templatesQuery).data?.length ?? 0) > 0;
  if (sender === undefined) {
    return null;
  }
  const senders = possibleSenders(accounts, 0);
  return (
    <SplitButton
      icon="compose"
      shortcut="c"
      disabled={isPending}
      onClick={() => write()}
      items={[
        ...(senders.length > 1
          ? senders.map((s) => ({
              label: senderLabel(s),
              mark: <Dot color={accounts?.find((a) => a.id === s.accountId)?.color ?? ""} />,
              onSelect: () => write({ accountId: s.accountId, senderId: s.id }),
            }))
          : []),
        ...(hasTemplates ? [{ label: t.templates.start, icon: "template" as const, group: true, onSelect: () => showDialog({ kind: "pickTemplate", onPick: (template) => write(undefined, template) }) }] : []),
      ]}
      menuLabel={t.frame.writeFrom}
      className={className}
    >
      {isError ? t.pages.newMessageFailed : t.pages.newMessage}
    </SplitButton>
  );
}

function AppMenu({ user }: { user: User }) {
  const logout = useLogout();
  return (
    <Menu
      label={t.menu}
      items={[
        { label: t.shortcuts.title, shortcut: "?", onSelect: () => showDialog({ kind: "shortcuts" }) },
        { label: t.pages.settings, icon: "settings", onSelect: () => navigate("/settings") },
        { label: logout.isError ? t.login.logOutFailed : t.frame.logOut({ name: user.name }), disabled: logout.isPending, onSelect: logout.logOut, group: true },
      ]}
    >
      {(trigger) => <IconButton icon="menu" label={t.menu} {...trigger} />}
    </Menu>
  );
}
