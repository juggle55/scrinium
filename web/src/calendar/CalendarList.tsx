import { useQuery } from "@tanstack/react-query";
import { showDialog } from "../actions";
import { api, type Calendar } from "../api";
import { useFold } from "../closedLists";
import CollectionList from "../CollectionList";
import { SharedCollections } from "../SharedCollections";
import { useCollectionLabel } from "../davStatus";
import { fullDateTime } from "../format";
import { t } from "../i18n";
import { calendarsQuery, updateNow } from "../queries";
import { navigate } from "../router";
import { areaPath } from "../settings/areas.ts";
import { filled } from "../themes/data.ts";
import { useCanCreate } from "../useShares";

/** The calendars, below the small month. */
export default function CalendarList() {
  const { data } = useQuery(calendarsQuery);
  const fold = useFold("calendar");
  const canCreate = useCanCreate();
  const label = useCollectionLabel();
  if (!data) {
    return null;
  }
  const own = data.calendars.filter((c) => !c.owner);
  /** Shows it at once, and what the server says later. */
  const hideNow = (id: number, hidden: boolean, save: () => Promise<unknown>) =>
    updateNow(calendarsQuery.queryKey, (old) => ({ ...old, calendars: old.calendars.map((c) => (c.id === id ? { ...c, hidden } : c)) }), save);
  const color = (c: Calendar) => filled(c.color).backgroundColor;
  return (
    <>
      {/* Without an account, only those that need no server. */}
      {(canCreate || own.length > 0) && (
        <CollectionList
          title={t.calendar.calendars}
          texts={t.calendar}
          items={own}
          label={label}
          color={color}
          onHide={({ id, birthdays }, hidden) => hideNow(id, hidden, () => (birthdays ? api.updateBirthdays({ hidden }) : api.updateCalendar(id, { hidden })))}
          fold={fold()}
          onCreate={() => showDialog({ kind: canCreate ? "calendar" : "subscription" })}
          onChange={(calendar) => {
            if (calendar.birthdays) {
              navigate(areaPath("calendar"));
            } else {
              showDialog({ kind: calendar.subscription ? "subscription" : "calendar", calendar });
            }
          }}
          trouble={({ subscription }) => (subscription?.lastError ? t.subscription.outdated({ time: fullDateTime(subscription.lastSuccess) }) : undefined)}
        />
      )}
      <SharedCollections kind="calendar" texts={t.calendar} items={data.calendars} color={color} hideNow={({ id }, hidden, save) => hideNow(id, hidden, save)} />
    </>
  );
}
