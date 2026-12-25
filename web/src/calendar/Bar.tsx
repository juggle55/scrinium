import type { ReactNode } from "react";
import { MenuButton } from "../frame/MenuButton";
import { t } from "../i18n";
import { layoutOf } from "../place.ts";
import { openDrawer, useDrawer } from "../router";
import { useScreen } from "../screen";
import { Chip } from "../ui/Chip";
import { fieldClass } from "../ui/Field";
import { Icon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { isDay, weekNumber, type Day, type View } from "./dates.ts";
import { formatPeriod, formatYears } from "./format.ts";

const views: View[] = ["month", "week", "day", "list"];

type Props = {
  view: View;
  day: Day;
  days: Day[];
  /** Such as "Nothing planned". */
  note?: string;
  onStep: (direction: 1 | -1) => void;
  onToday: () => void;
  onView: (view: View) => void;
  onDay: (day: Day) => void;
  /** Missing if there is no calendar to write into. */
  onNew?: () => void;
};

/** On top of the calendar: which days show, and how to get to others. */
export function CalendarBar({ view, day, days, note, onStep, onToday, onView, onDay, onNew }: Props) {
  const screen = useScreen();
  const open = useDrawer();
  const phone = screen === "phone";
  const { column } = layoutOf(screen, "calendar");
  const period = view === "week" && phone ? "threeDays" : view;
  const week = (view === "week" || view === "day") && t.calendar.week({ n: String(weekNumber(days)) });
  const title = formatPeriod(view, day, days, phone);
  const line = (parts: (string | false | undefined)[]) => parts.filter(Boolean).join(" · ");

  const step = (direction: 1 | -1) => (
    <IconButton
      icon={direction === 1 ? "chevronRight" : "back"}
      iconSize={18}
      label={t.calendar[direction === 1 ? "next" : "previous"][period]}
      shortcut={direction === 1 ? "j" : "k"}
      onClick={() => onStep(direction)}
    />
  );
  const toToday = (
    // As large as the arrows around it, and looks like the chips.
    <button type="button" aria-keyshortcuts="t" onClick={onToday} className="group flex h-11 shrink-0 items-center rounded-control max-md:h-12">
      <span className="flex h-7.5 items-center rounded-full border border-line-strong px-3 text-13 font-semibold group-hover:bg-selected/50 max-md:h-8 max-md:px-3.5">{t.calendar.today}</span>
    </button>
  );
  const chips = views.map((v) => (
    <Chip key={v} pressed={v === view} aria-keyshortcuts={v[0]} onClick={() => onView(v)}>
      {t.calendar.views[v]}
    </Chip>
  ));
  /** Says where one is after moving: the heading alone would not be read out. */
  const announced = (
    <p role="status" className="sr-only">
      {line([formatPeriod(view, day, days, false), week, note])}
    </p>
  );

  if (phone) {
    return (
      <>
        <header data-bar className="box-content flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-3.5">
          <MenuButton />
          <div className="mr-2 ml-1 min-w-0 flex-1">
            <h1 className="truncate text-18 leading-[1.375rem] font-bold">{title}</h1>
            <p className="truncate text-12 text-muted">{line([week, view !== "month" && formatYears(days), note])}</p>
          </div>
          {toToday}
        </header>
        {announced}
        <div role="group" aria-label={t.calendar.view} className="flex shrink-0 gap-1.5 overflow-x-auto bg-surface-list px-3.5 py-2.5 [scrollbar-width:none]">
          {chips}
        </div>
        <div className="flex shrink-0 items-center gap-1 border-b border-line-soft bg-surface-list px-1.5 pb-2">
          {step(-1)}
          <input
            key={day}
            type="date"
            aria-label={t.calendar.goTo}
            defaultValue={day}
            // While typing, the browser reports years such as 0002.
            onChange={(e) => isDay(e.target.value) && onDay(e.target.value)}
            className={`${fieldClass} min-w-0 flex-1`}
          />
          {step(1)}
        </div>
      </>
    );
  }
  const heading: ReactNode = column ? (
    <span className="block truncate px-2">{title}</span>
  ) : (
    <button
      type="button"
      data-menu
      aria-haspopup="dialog"
      aria-expanded={open}
      title={t.calendar.calendars}
      onClick={openDrawer}
      className="flex h-11 max-w-full items-center gap-1.5 rounded-control px-2 hover:bg-selected/50"
    >
      <span className="truncate">{title}</span>
      <Icon name="chevronDown" size={16} />
    </button>
  );
  return (
    <header data-bar className="@container shrink-0 border-b border-line bg-surface-list">
      <div className="flex flex-wrap items-center px-4.5">
        <div className="flex h-15 min-w-0 flex-1 items-center gap-1 @max-[53rem]:basis-full">
          <div className="-ml-2.5 flex shrink-0 items-center gap-1">
            {step(-1)}
            {toToday}
            {step(1)}
          </div>
          <h1 className="min-w-0 truncate text-20 font-bold">{heading}</h1>
          {/* Gives way before the heading does. */}
          <span className="min-w-0 shrink-[999] truncate pt-1 text-13 text-muted">{line([week, note])}</span>
          {!column && onNew && <IconButton icon="add" label={t.form.create} shortcut="c" onClick={onNew} className="-mr-2 ml-auto @min-[53rem]:mr-1" />}
        </div>
        {/* Without the room, below the title, as the filters in the mail. */}
        <div role="group" aria-label={t.calendar.view} className="flex shrink-0 gap-1.5 @max-[53rem]:w-full @max-[53rem]:pb-3">
          {chips}
        </div>
      </div>
      {announced}
    </header>
  );
}
