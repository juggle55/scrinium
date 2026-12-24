import { api, type Calendar } from "../api";
import CollectionDialog from "../CollectionDialog";
import { t } from "../i18n";
import { colors as presets } from "../presets";
import { reloadCalendar } from "../queries";
import { colors } from "./words.ts";

/** Creates a calendar, or changes and deletes one. */
export default function CalendarDialog({ calendar }: { calendar?: Calendar }) {
  const before = { name: calendar?.name ?? "", color: calendar ? colors(calendar.color).backgroundColor : presets[0] };
  return (
    <CollectionDialog
      texts={t.calendar}
      before={before}
      onSave={({ name, color = before.color }) =>
        calendar
          ? api.updateCalendar(calendar.id, { ...(name !== before.name && { name }), ...(color !== before.color && { color }) })
          : api.createCalendar({ name, color })
      }
      onRemove={calendar && ((name) => api.deleteCalendar(calendar.id, { name }))}
      exportUrl={calendar && api.exportCalendarUrl(calendar.id)}
      onChanged={reloadCalendar}
    />
  );
}
