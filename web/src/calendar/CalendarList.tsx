import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, type Calendar } from "../api";
import { useFold } from "../closedLists";
import CollectionList from "../CollectionList";
import { SharedCollections } from "../SharedCollections";
import { t } from "../i18n";
import { calendarsQuery, updateNow } from "../queries";
import { filled } from "../themes/data.ts";

/** The calendars, below the small month. */
export default function CalendarList() {
  const { data } = useQuery(calendarsQuery);
  const fold = useFold("calendar");
  if (!data) {
    return null;
  }
  /** Shows it at once, and what the server says later. */
  const hideNow = (id: number, hidden: boolean, save: () => Promise<unknown>) =>
    updateNow(calendarsQuery.queryKey, (old) => ({ ...old, calendars: old.calendars.map((c) => (c.id === id ? { ...c, hidden } : c)) }), save);
  const color = (c: Calendar) => filled(c.color).backgroundColor;
  return (
    <>
      {/* Without a login, there are none of one's own. */}
      {data.status && (
        <CollectionList
          title={t.calendar.calendars}
          texts={t.calendar}
          items={data.calendars.filter((c) => !c.owner)}
          color={color}
          onHide={({ id }, hidden) => hideNow(id, hidden, () => api.updateCalendar(id, { hidden }))}
          fold={fold()}
          onCreate={() => showDialog({ kind: "calendar" })}
          onChange={(calendar) => showDialog({ kind: "calendar", calendar })}
        />
      )}
      <SharedCollections kind="calendar" texts={t.calendar} items={data.calendars} color={color} hideNow={({ id }, hidden, save) => hideNow(id, hidden, save)} />
    </>
  );
}
