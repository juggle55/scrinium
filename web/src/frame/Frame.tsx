import { useEffect, type ReactNode } from "react";
import { TodayColumn } from "../calendar/TodayColumn";
import type { User } from "../api";
import { t } from "../i18n";
import { NewVersion } from "../NewVersion";
import { layoutOf, type Open, type Place } from "../place.ts";
import { closeDrawer, navigate, useDrawer } from "../router";
import { useScreen } from "../screen";
import type { MailShare } from "../shared.ts";
import { BottomBar } from "../ui/BottomBar";
import { Drawer, DrawerContent } from "../ui/Drawer";
import { FolderRow } from "../ui/FolderRow";
import { Column, ColumnContent, columnLabel, columnTitle, CreateButton } from "./Column";
import { useHasTasks } from "../tasks/useTasks.ts";
import { Accounts, Rail, useUnread } from "./Rail";

type Props = {
  user: User;
  /** What the page shows. */
  place: Place;
  /** What is open there and needs all of a phone. */
  opened?: Open;
  /** Where in the mail the user is, also while searching or writing. */
  context: Place;
  /** The account that is chosen there, or 0 for all. */
  chosen: number;
  /** What is chosen there of the things that others share. */
  share?: MailShare;
  children: ReactNode;
};

/** What is around every page: the rail, the folders, on very wide screens today's events, and on phones the drawer and the parts at the bottom. */
export default function Frame({ user, place, opened, context, chosen, share, children }: Props) {
  const screen = useScreen();
  const { rail, column, drawer, today, bottom } = layoutOf(screen, place.part, opened);
  const open = useDrawer();
  useEffect(() => {
    if (open && !drawer) {
      closeDrawer(); // the window has become wider
    }
  }, [open, drawer]);
  return (
    <div data-page={screen === "phone" && (bottom || opened === "message" || place.draft) ? "bar" : ""} className={`flex h-full flex-col ${screen === "phone" ? "bg-surface-side" : ""}`}>
      <NewVersion />
      <div className="flex min-h-0 flex-1">
        {rail && <Rail part={place.part} chosen={place.part === "mail" ? chosen : undefined} share={place.part === "mail" ? share : undefined} />}
        {column && <Column place={context} chosen={chosen} share={share} user={user} />}
        {children}
        {today && <TodayColumn />}
      </div>
      {bottom && <Parts place={place} />}
      {open && drawer && <FrameDrawer user={user} place={place} context={context} chosen={chosen} share={share} phone={screen === "phone"} />}
    </div>
  );
}

/** At the bottom of phones. */
function Parts({ place }: { place: Place }) {
  const unread = useUnread();
  const hasTasks = useHasTasks();
  return (
    <BottomBar
      label={t.frame.parts}
      parts={[
        { part: "mail", icon: "inbox", label: t.frame.mail, current: place.part === "mail", count: unread, countLabel: t.pages.unread({ n: unread }), onSelect: () => navigate("/") },
        { part: "calendar", icon: "calendar", label: t.pages.calendar, current: place.part === "calendar", onSelect: () => navigate("/calendar") },
        ...(hasTasks || place.part === "tasks" ? [{ part: "tasks" as const, icon: "tasks" as const, label: t.pages.tasks, current: place.part === "tasks", onSelect: () => navigate("/tasks/today") }] : []),
        { part: "contacts", icon: "contacts", label: t.pages.contacts, current: place.part === "contacts", onSelect: () => navigate("/contacts") },
      ]}
    />
  );
}

/** The folders where they have no column of their own. On phones, it also has what is in the rail otherwise. */
function FrameDrawer({ user, place, context, chosen, share, phone }: Omit<Props, "opened" | "children"> & { phone: boolean }) {
  useEffect(
    () => () => {
      // The button that had the focus is gone if another page was opened. The dialog
      // gives it back only after it was closed.
      queueMicrotask(() => {
        if (!document.activeElement || document.activeElement === document.body) {
          document.querySelector<HTMLElement>("[data-menu]")?.focus();
        }
      });
    },
    [],
  );
  // The page of the settings has the areas itself, so the drawer leads back to the mail.
  const settings = place.part === "settings";
  const shown: Place = settings ? { part: "mail", path: place.path } : context;
  const mail = place.part === "mail" || settings;
  return (
    <Drawer label={t.menu} onClose={closeDrawer} className={phone ? undefined : "ml-16 w-76"}>
      {/* What is open already closes the drawer, too. */}
      <div className="contents" onClick={(e) => (e.target as HTMLElement).closest("[aria-current=page]") && closeDrawer()}>
        <DrawerContent
          title={columnTitle(shown)}
          label={columnLabel(shown)}
          onClose={closeDrawer}
          accounts={phone && mail ? <Accounts inRow chosen={place.part === "mail" ? chosen : undefined} share={place.part === "mail" ? share : undefined} /> : undefined}
          foot={phone ? <FolderRow name={t.pages.settings} icon="settings" tone="plain" current={settings} onSelect={() => navigate("/settings")} /> : undefined}
        >
          {!phone && <CreateButton place={shown} chosen={chosen} className="mb-3 w-full" />}
          <ColumnContent user={user} place={shown} chosen={chosen} share={share} />
        </DrawerContent>
      </div>
    </Drawer>
  );
}
