import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api } from "../api";
import CollectionList from "../CollectionList";
import { t } from "../i18n";
import { calendarsQuery, updateNow } from "../queries";
import { filled } from "../themes/data.ts";

/** The calendars, below the small month. */
export default function CalendarList() {
  const { data } = useQuery(calendarsQuery);
  if (!data?.status) {
    return null; // no login
  }
  return (
    <CollectionList
      title={t.calendar.calendars}
      texts={t.calendar}
      items={data.calendars}
      color={(c) => filled(c.color).backgroundColor}
      onHide={({ id }, hidden) =>
        updateNow(
          calendarsQuery.queryKey,
          (old) => ({ ...old, calendars: old.calendars.map((c) => (c.id === id ? { ...c, hidden } : c)) }),
          () => api.updateCalendar(id, { hidden }),
        )
      }
      onCreate={() => showDialog({ kind: "calendar" })}
      onChange={(calendar) => showDialog({ kind: "calendar", calendar })}
    />
  );
}
