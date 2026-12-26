import { showDialog } from "../actions";
import { api, type Calendar } from "../api";
import CollectionDialog from "../CollectionDialog";
import { t } from "../i18n";
import { reloadCalendar } from "../queries";
import { filled, palette } from "../themes/data.ts";

/** Creates a calendar, or changes and deletes one. */
export default function CalendarDialog({ calendar }: { calendar?: Calendar }) {
  const before = { name: calendar?.name ?? "", color: calendar ? filled(calendar.color).backgroundColor : palette[0], readOnly: !!calendar?.readOnly };
  return (
    <CollectionDialog
      texts={t.calendar}
      before={before}
      serverReadOnly={calendar?.serverReadOnly}
      readOnlyEnds={calendar?.invitations ? t.calendar.invitationsEnd : undefined}
      onSave={({ name, color = before.color, readOnly }) =>
        calendar
          ? api.updateCalendar(calendar.id, { ...(name !== before.name && { name }), ...(color !== before.color && { color }), ...(readOnly !== before.readOnly && { readOnly }) })
          : api.createCalendar({ name, color })
      }
      onRemove={calendar && ((name) => api.deleteCalendar(calendar.id, { name }))}
      share={calendar && { kind: "calendar", id: calendar.id, name: calendar.name }}
      exportUrl={calendar && api.exportCalendarUrl(calendar.id)}
      onChanged={reloadCalendar}
      instead={calendar ? undefined : { label: t.subscription.instead, run: () => showDialog({ kind: "subscription" }) }}
    />
  );
}
