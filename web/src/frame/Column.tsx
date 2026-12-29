import { useQuery } from "@tanstack/react-query";
import type { User } from "../api";
import { JumpMonth } from "../calendar/CalendarColumn";
import CalendarList from "../calendar/CalendarList";
import AddressBookList from "../contacts/AddressBookList";
import { DuplicatesRow } from "../contacts/Duplicates";
import GroupList from "../contacts/GroupList";
import { useEdgeScroll } from "../dragging";
import { t } from "../i18n";
import type { Place } from "../place.ts";
import { mailAccountsQuery } from "../queries";
import { useScreen } from "../screen";
import { AreaColumn } from "../settings/AreaList";
import type { MailShare } from "../shared.ts";
import { TaskColumn } from "../tasks/TaskColumn";
import { useShares } from "../useShares";
import { Folders } from "./Folders";

type Props = { user: User; place: Place; /** The account whose folder is open, or 0. */ chosen: number; share?: MailShare };

/** What the column is about, as the title of the drawer and for screen readers. */
export const columnTitle = ({ part }: Place) => (part === "mail" ? t.frame.mail : t.pages[part]);
export const columnLabel = ({ part }: Place) => (part === "calendar" ? t.calendar.calendars : part === "tasks" ? t.taskList.lists : part === "contacts" ? t.addressBook.addressBooks : part === "settings" ? t.pages.settings : t.frame.folders);

/** The folders, or what the other parts have in their place. */
export function ColumnContent({ user, place, chosen, share }: Props) {
  const accounts = useQuery(mailAccountsQuery).data;
  const shares = useShares();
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
        <AddressBookList elsewhere={place.duplicates}>
          <GroupList elsewhere={place.duplicates} />
        </AddressBookList>
        <DuplicatesRow current={!!place.duplicates} />
      </>
    );
  }
  if (place.part === "settings") {
    return <AreaColumn user={user} place={place} />;
  }
  // Whoever has no account of their own can still have shares.
  if (accounts?.length === 0 && shares.length === 0) {
    return <p className="px-2.5 py-2 text-14 text-muted">{t.pages.noAccounts}</p>;
  }
  return <Folders place={place} chosen={chosen} share={share} />;
}

/** Beside the rail, where there is room. */
export function Column({ place, chosen, share, user }: Props) {
  const scroll = useEdgeScroll();
  return (
    <nav aria-label={columnLabel(place)} className="flex w-68 shrink-0 flex-col border-r border-line bg-surface-side">
      <div {...scroll} data-column className="min-h-0 flex-1 overflow-y-auto px-3 py-3">
        <ColumnContent user={user} place={place} chosen={chosen} share={share} />
      </div>
    </nav>
  );
}
